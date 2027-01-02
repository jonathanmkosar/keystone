// Package keeper runs a Waymarks for each person who chose one (P12-06,
// decisions 1107 and 1131): it makes the instance's data folder, starts the
// program, keeps it running, connects the person's Keystone to it once, and
// stops it when the server stops.
//
// The admin offers it, with the install's knowledge.waymarks_for_everyone,
// which is off as it ships and is read at every look. Each person decides.
//
// Who gets one. A person who asked for it (Use), or whose knowledge store is
// Waymarks and who gave no address of their own. Everyone else is left as
// they are. One who goes back to another store has theirs stopped, with
// nothing in it deleted, and finds it as it was when they choose it again.
//
// Where it is. data/waymarks/<tenant id>/ is Waymarks' own data folder, and
// <tenant id>.json beside it says the address it was last given and whether
// Keystone is connected. The address is 127.0.0.1 and a port the system
// picked, kept from one start to the next when it is still free.
//
// The owner's token, which Waymarks prints once when the folder is made, goes
// to the person's vault under OwnerSecret and nowhere else.
// docs/architecture/knowledge-waymarks.md.
package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// Folder is the folder of the instances, in the data folder.
const Folder = tenant.WaymarksFolder

// OwnerSecret is the person's secret that holds their instance's owner token.
const OwnerSecret = "knowledge.waymarks.owner"

// The install's settings this package reads.
const (
	SettingOn      = "knowledge.waymarks_for_everyone"
	SettingProgram = "knowledge.waymarks_program"
	SettingEvery   = "knowledge.waymarks_check_every"
	SettingWait    = "knowledge.waymarks_start_wait"
)

// Config is the install's settings for the keeper.
type Config struct {
	// On says whether the admin offers it. It is read anew each time, so a
	// change holds without a restart.
	On func() bool
	// Program is the Waymarks program. Empty is a program named waymarks
	// beside Keystone's own.
	Program string
	// Every is how often each instance is looked at.
	Every time.Duration
	// Wait is how long a start may take to answer.
	Wait time.Duration
}

// ReadConfig builds the configuration. get returns the value for a setting's key.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	var c Config
	var err error
	read := func(key string, parse func(string) error) {
		v, ok := get(key)
		switch {
		case err != nil:
		case !ok:
			err = fmt.Errorf("the %s setting is missing", key)
		default:
			if perr := parse(v); perr != nil {
				err = fmt.Errorf("%s: %w", key, perr)
			}
		}
	}
	span := func(into *time.Duration) func(string) error {
		return func(v string) error {
			d, err := time.ParseDuration(v)
			if err == nil && d <= 0 {
				err = errors.New("it must be more than 0")
			}
			*into = d
			return err
		}
	}
	c.On = offered
	read(SettingProgram, func(v string) error { c.Program = strings.TrimSpace(v); return nil })
	read(SettingEvery, span(&c.Every))
	read(SettingWait, span(&c.Wait))
	return c, err
}

// offered reads the admin's switch as it stands now.
func offered() bool {
	reg, err := settings.Registry()
	if err != nil {
		return false
	}
	s, _ := settings.Lookup(reg, SettingOn)
	return settings.DefaultFor(s) == "true"
}

// Options is what a keeper is made with.
type Options struct {
	Install *tenant.Install
	Config  Config
	// Connect connects the person's Keystone to the instance at an address
	// with its owner's token, and sets their knowledge store to Waymarks:
	// wikijobs.Runner.Connect.
	Connect func(ctx context.Context, s *tenant.Store, address, token string) error
	Logf    func(format string, args ...any)
}

// stopGrace is how long an instance has to end after it is asked to. The
// release script gives the whole server ten seconds.
const stopGrace = 3 * time.Second

// maxBackoff is the longest a person's instance that keeps failing waits
// before it is tried again.
const maxBackoff = 10 * time.Minute

// Keeper keeps the instances.
type Keeper struct {
	o Options

	mu     sync.Mutex
	people map[string]*person
	// ended is closed when the server stops: nothing is started after.
	ended chan struct{}
	// noProgram says the missing program was logged.
	noProgram bool
}

// person is what the keeper holds of one instance.
type person struct {
	// work is held while the instance is made, started, connected or
	// stopped: the keeper's loop and the person's own asking are two.
	work sync.Mutex

	run     *running
	problem string
	fails   int
	retry   time.Time
}

// running is one started instance.
type running struct {
	cmd     *exec.Cmd
	address string
	said    *tail
	done    chan struct{}
	pidFile string
}

func (r *running) alive() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// kept is <tenant id>.json.
type kept struct {
	Address   string `json:"address"`
	Connected bool   `json:"connected"`
}

// New makes a keeper. Run runs it.
func New(o Options) *Keeper {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return &Keeper{o: o, people: map[string]*person{}, ended: make(chan struct{})}
}

// Offered says whether a person may choose one: the admin offers it, and the
// program is here.
func (k *Keeper) Offered() bool {
	if !k.o.Config.On() {
		return false
	}
	_, err := k.program()
	return err == nil
}

// ErrNotOffered is Use where the admin does not offer it.
var ErrNotOffered = errors.New("Waymarks is not offered here")

// Use gives a person their Waymarks now: made or started again, running and
// connected, with their knowledge store set to it. Until it answers, the
// store they had stays.
func (k *Keeper) Use(ctx context.Context, id string) error {
	if !k.o.Config.On() {
		return ErrNotOffered
	}
	program, err := k.program()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-k.ended:
			cancel()
		case <-ctx.Done():
		}
	}()
	p := k.person(id)
	p.work.Lock()
	defer p.work.Unlock()
	select {
	case <-k.ended:
		return context.Canceled
	default:
	}
	if err := k.look(ctx, program, id, p, true); err != nil {
		k.o.Logf("the Waymarks tenant %s asked for: %v", id, err)
		return err
	}
	p.problem, p.fails, p.retry = "", 0, time.Time{}
	return nil
}

// Run looks at every person now and every Config.Every, until ctx ends. Then
// it stops the instances it started and returns when they have ended.
func (k *Keeper) Run(ctx context.Context) {
	if k.o.Install == nil {
		return
	}
	defer k.stopAll()
	defer close(k.ended)
	for ctx.Err() == nil {
		k.Tick(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(k.o.Config.Every):
		}
	}
}

// Tick looks once at every person. While the admin does not offer it, none runs.
func (k *Keeper) Tick(ctx context.Context) {
	if !k.o.Config.On() {
		k.stopAll()
		return
	}
	program, err := k.program()
	k.mu.Lock()
	first := err != nil && !k.noProgram
	k.noProgram = err != nil
	k.mu.Unlock()
	if err != nil {
		if first {
			k.o.Logf("waymarks for everyone: %v", err)
		}
		return
	}
	here := map[string]bool{}
	for _, t := range k.o.Install.Tenants() {
		if ctx.Err() != nil {
			return
		}
		here[t.ID] = true
		k.tend(ctx, program, t.ID, k.person(t.ID))
	}
	// A person removed while the server runs has no instance to keep.
	for id, p := range k.all() {
		if !here[id] {
			k.end(p)
			k.mu.Lock()
			delete(k.people, id)
			k.mu.Unlock()
		}
	}
}

// tend is one look of the loop at one person: what fails is said once, and
// tried again later.
func (k *Keeper) tend(ctx context.Context, program, id string, p *person) {
	p.work.Lock()
	defer p.work.Unlock()
	if time.Now().Before(p.retry) {
		return
	}
	err := k.look(ctx, program, id, p, false)
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		p.problem, p.fails, p.retry = "", 0, time.Time{}
		return
	}
	p.fails++
	p.retry = time.Now().Add(min(maxBackoff, k.o.Config.Every<<min(p.fails-1, 10)))
	if said := err.Error(); said != p.problem {
		p.problem = said
		k.o.Logf("the Waymarks of tenant %s: %s", id, said)
	}
}

func (k *Keeper) person(id string) *person {
	k.mu.Lock()
	defer k.mu.Unlock()
	p := k.people[id]
	if p == nil {
		p = &person{}
		k.people[id] = p
	}
	return p
}

// setRun changes which instance is a person's. Who calls it holds p.work, so
// they read p.run without the lock.
func (k *Keeper) setRun(p *person, run *running) {
	k.mu.Lock()
	defer k.mu.Unlock()
	p.run = run
}

// Address is where the person's instance answers, or "" when none runs.
func (k *Keeper) Address(id string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if p := k.people[id]; p != nil && p.run != nil && p.run.alive() {
		return p.run.address
	}
	return ""
}

// Any is where any instance answers, or "" when none runs. Their pages'
// files are all of the one program.
func (k *Keeper) Any() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, p := range k.people {
		if p.run != nil && p.run.alive() {
			return p.run.address
		}
	}
	return ""
}

func (k *Keeper) all() map[string]*person {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make(map[string]*person, len(k.people))
	for id, p := range k.people {
		out[id] = p
	}
	return out
}

func (k *Keeper) stopAll() {
	var wg sync.WaitGroup
	for _, p := range k.all() {
		wg.Go(func() { k.end(p) })
	}
	wg.Wait()
}

// end stops a person's instance, if one runs.
func (k *Keeper) end(p *person) {
	p.work.Lock()
	defer p.work.Unlock()
	k.halt(p)
}

// halt is end for who holds p.work.
func (k *Keeper) halt(p *person) {
	if p.run == nil {
		return
	}
	stop(p.run)
	k.setRun(p, nil)
}

// program is the Waymarks program to run.
func (k *Keeper) program() (string, error) {
	at := k.o.Config.Program
	if at == "" {
		self, err := os.Executable()
		if err != nil {
			return "", err
		}
		at = filepath.Join(filepath.Dir(self), "waymarks")
		if runtime.GOOS == "windows" {
			at += ".exe"
		}
	}
	if st, err := os.Stat(at); err != nil || st.IsDir() {
		return "", fmt.Errorf("there is no Waymarks program at %s, so nobody is given one", at)
	}
	return filepath.Abs(at)
}

// look puts one person's instance in step with what they chose: made,
// running and connected, or stopped. asked says the person asks for it now,
// whatever they are on.
func (k *Keeper) look(ctx context.Context, program, id string, p *person, asked bool) error {
	s, err := k.o.Install.Store(id)
	if err != nil {
		return err
	}
	defer s.Close()
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	address, err := tenantsettings.Get(ctx, s, reg, waymarks.SettingAddress)
	if err != nil {
		return err
	}
	adapter, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter)
	if err != nil {
		return err
	}
	address = strings.TrimSpace(address)
	// The instance starts in a folder of its own, where a relative data
	// folder, as the server's "data" is, would be another place.
	data, err := filepath.Abs(filepath.Join(k.o.Install.Dir(), Folder, id))
	if err != nil {
		return err
	}
	was, err := readKept(data + ".json")
	if err != nil {
		return err
	}
	_, err = os.Stat(data)
	made := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// They chose it when Waymarks is their store and it is not one at an
	// address of their own, given before or since.
	chose := adapter == waymarks.Name && (address == "" || address == was.Address)
	if !chose && !asked {
		k.halt(p)
		return nil
	}
	if !made {
		if err := k.create(ctx, program, data, s); err != nil {
			return err
		}
	}
	if p.run == nil || !p.run.alive() {
		run, err := k.start(ctx, program, data, was.Address)
		if err != nil {
			return err
		}
		k.setRun(p, run)
	}
	if chose && was.Connected && was.Address == p.run.address {
		return nil
	}
	if chose && was.Connected && address != "" {
		// The port it had was taken: the same instance is at a new address,
		// and knows the tokens it issued.
		if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, waymarks.SettingAddress, p.run.address); err != nil {
			return err
		}
		return writeKept(data+".json", kept{Address: p.run.address, Connected: true})
	}
	token, _, err := s.Secrets().Get(OwnerSecret)
	if err != nil {
		return err
	}
	if token == "" {
		return errors.New("its owner's token is not in the person's vault, so Keystone cannot connect to it")
	}
	// The address is written first: connecting sets it as the person's, and
	// a look after a connect that failed must know it as Keystone's own.
	if err := writeKept(data+".json", kept{Address: p.run.address}); err != nil {
		return err
	}
	if err := k.o.Connect(ctx, s, p.run.address, token); err != nil {
		return fmt.Errorf("connecting to it: %w", err)
	}
	k.o.Logf("the Waymarks of tenant %s is made, running and connected", id)
	return writeKept(data+".json", kept{Address: p.run.address, Connected: true})
}

// create makes an instance's data folder. It is made under another name and
// renamed once its owner's token is kept, so a folder under its own name
// always has a token.
func (k *Keeper) create(ctx context.Context, program, data string, s *tenant.Store) error {
	if err := os.MkdirAll(filepath.Dir(data), 0o700); err != nil {
		return err
	}
	fresh := data + ".new"
	if err := os.RemoveAll(fresh); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, k.o.Config.Wait)
	defer cancel()
	var out bytes.Buffer
	said := &tail{}
	cmd := exec.CommandContext(ctx, program, "init", "--data", fresh, "--owner", "owner")
	cmd.Env, cmd.Dir = environment(), filepath.Dir(data)
	cmd.Stdout, cmd.Stderr = &out, said
	apart(cmd)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("making its folder: %w%s", err, said.words())
	}
	token := strings.TrimSpace(out.String())
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return errors.New("making its folder: Waymarks printed no owner's token")
	}
	if err := os.Chmod(fresh, 0o700); err != nil {
		return err
	}
	if err := s.Secrets().Set(OwnerSecret, token); err != nil {
		return errors.New("its owner's token could not be kept in the person's vault")
	}
	return os.Rename(fresh, data)
}

// start starts an instance and waits until it answers.
func (k *Keeper) start(ctx context.Context, program, data, before string) (*running, error) {
	pidFile := data + ".pid"
	// A server that was ended with no time to stop leaves its instances
	// running. Two on one folder would write over each other.
	if err := endLeftover(pidFile, data); err != nil {
		return nil, err
	}
	listen, err := freeAddress(strings.TrimPrefix(before, "http://"))
	if err != nil {
		return nil, err
	}
	run := &running{address: "http://" + listen, said: &tail{}, done: make(chan struct{}), pidFile: pidFile}
	run.cmd = exec.Command(program, "serve", "--data", data, "--listen", listen)
	run.cmd.Env, run.cmd.Dir = environment(), filepath.Dir(data)
	run.cmd.Stdout, run.cmd.Stderr = io.Discard, run.said
	apart(run.cmd)
	if err := run.cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting it: %w", err)
	}
	go func() {
		_ = run.cmd.Wait()
		close(run.done)
	}()
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(run.cmd.Process.Pid)), 0o600); err != nil {
		stop(run)
		return nil, err
	}
	if err := run.answers(ctx, k.o.Config.Wait); err != nil {
		stop(run)
		return nil, err
	}
	return run, nil
}

// answers waits until the instance answers anything at all: its health
// route wants a token.
func (r *running) answers(ctx context.Context, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.address+"/", nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			return nil
		}
		select {
		case <-r.done:
			return fmt.Errorf("it stopped as it started%s", r.said.words())
		case <-ctx.Done():
			return fmt.Errorf("it did not answer within %s%s", wait, r.said.words())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// stop asks an instance to end, waits, and ends it when it does not.
func stop(r *running) {
	if r == nil {
		return
	}
	if r.alive() {
		if err := interrupt(r.cmd.Process); err != nil {
			_ = r.cmd.Process.Kill()
		}
		select {
		case <-r.done:
		case <-time.After(stopGrace):
			_ = r.cmd.Process.Kill()
			<-r.done
		}
	}
	_ = os.Remove(r.pidFile)
}

// freeAddress is the address an instance had, when its port is still free,
// or one the system picks.
func freeAddress(before string) (string, error) {
	for _, at := range []string{before, "127.0.0.1:0"} {
		if at == "" {
			continue
		}
		if l, err := net.Listen("tcp", at); err == nil {
			defer l.Close()
			return l.Addr().String(), nil
		} else if at != before {
			return "", err
		}
	}
	return "", errors.New("no port is free")
}

// environment is what an instance is given of Keystone's own: where programs
// are, as its mirror runs git, and the person's home and temporary folders.
func environment() []string {
	var out []string
	for _, name := range []string{"PATH", "HOME", "TMPDIR", "LANG", "SYSTEMROOT", "USERPROFILE", "TEMP", "TMP"} {
		if v, ok := os.LookupEnv(name); ok {
			out = append(out, name+"="+v)
		}
	}
	return out
}

func readKept(file string) (kept, error) {
	var out kept
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return kept{}, fmt.Errorf("%s does not read: %w", filepath.Base(file), err)
	}
	return out, nil
}

func writeKept(file string, v kept) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// tail keeps the last of what an instance says on its error output, for the
// log when it fails.
type tail struct {
	mu  sync.Mutex
	end []byte
}

const tailBytes = 400

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.end = append(t.end, p...)
	if over := len(t.end) - tailBytes; over > 0 {
		t.end = append([]byte(nil), t.end[over:]...)
	}
	return len(p), nil
}

func (t *tail) words() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	said := strings.Join(strings.Fields(string(t.end)), " ")
	if said == "" {
		return ""
	}
	return ": " + said
}
