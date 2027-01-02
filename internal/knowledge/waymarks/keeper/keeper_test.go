package keeper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// The test's own binary stands in for the Waymarks program: started as
// "init" or "serve" it does what the keeper relies on and nothing more.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && (os.Args[1] == "init" || os.Args[1] == "serve") {
		os.Exit(standIn(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func standIn(args []string) int {
	data := args[2]
	if args[0] == "init" {
		if err := os.Mkdir(data, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("invented-owner-token")
		return 0
	}
	if _, err := os.Stat(filepath.Join(data, "broken")); err == nil {
		fmt.Fprintln(os.Stderr, "the invented instance is broken")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	l, err := net.Listen("tcp", args[4])
	if err != nil {
		return 1
	}
	go http.Serve(l, http.NotFoundHandler())
	<-ctx.Done()
	if err := os.WriteFile(filepath.Join(data, "ended"), nil, 0o600); err != nil {
		return 1
	}
	return 0
}

type rig struct {
	t        *testing.T
	in       *tenant.Install
	id       string
	k        *Keeper
	connects []string // address and token of each connect
	refuse   error
	off      bool // the admin does not offer it
	logs     []string
}

func newRig(t *testing.T) *rig { t.Helper(); return newRigAt(t, t.TempDir()) }

func newRigAt(t *testing.T, dir string) *rig {
	t.Helper()
	in, err := tenant.OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Test Person")
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{t: t, in: in, id: p.ID}
	g.fresh()
	return g
}

// fresh is the server started again.
func (g *rig) fresh() {
	self, err := os.Executable()
	if err != nil {
		g.t.Fatal(err)
	}
	k := New(Options{Install: g.in, Config: Config{On: func() bool { return !g.off }, Program: self, Every: time.Millisecond, Wait: 20 * time.Second},
		Logf: func(f string, a ...any) { g.logs = append(g.logs, fmt.Sprintf(f, a...)) },
		Connect: func(ctx context.Context, s *tenant.Store, address, token string) error {
			g.connects = append(g.connects, address+" "+token)
			if g.refuse != nil {
				return g.refuse
			}
			g.set(waymarks.SettingAddress, address)
			g.set(knowledge.SettingAdapter, waymarks.Name)
			return nil
		}})
	g.k = k
	g.t.Cleanup(k.stopAll)
}

func (g *rig) store(f func(*tenant.Store, []settings.Setting)) {
	g.t.Helper()
	s, err := g.in.Store(g.id)
	if err != nil {
		g.t.Fatal(err)
	}
	defer s.Close()
	reg, err := settings.Registry()
	if err != nil {
		g.t.Fatal(err)
	}
	f(s, reg)
}

func (g *rig) set(key, value string) {
	g.t.Helper()
	g.store(func(s *tenant.Store, reg []settings.Setting) {
		if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, value); err != nil {
			g.t.Fatal(err)
		}
	})
}

func (g *rig) get(key string) (out string) {
	g.t.Helper()
	g.store(func(s *tenant.Store, reg []settings.Setting) {
		var err error
		if out, err = tenantsettings.Get(context.Background(), s, reg, key); err != nil {
			g.t.Fatal(err)
		}
	})
	return out
}

func (g *rig) tick()        { g.t.Helper(); time.Sleep(2 * time.Millisecond); g.k.Tick(context.Background()) }
func (g *rig) data() string { return filepath.Join(g.in.Dir(), Folder, g.id) }
func (g *rig) run() *running {
	return g.k.person(g.id).run
}

func answers(address string) bool {
	c := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := c.Get(address + "/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

// choose is the person choosing Waymarks as their knowledge store in Settings.
func (g *rig) choose() { g.t.Helper(); g.set(knowledge.SettingAdapter, waymarks.Name) }

func TestAPersonWhoChoosesItHasAWaymarks(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.tick()
	run := g.run()
	if run == nil || !answers(run.address) || !strings.HasPrefix(run.address, "http://127.0.0.1:") {
		t.Fatalf("no instance runs on this computer alone: %+v, %v", run, g.logs)
	}
	if want := run.address + " invented-owner-token"; len(g.connects) != 1 || g.connects[0] != want {
		t.Fatalf("connected with %q, want %q", g.connects, want)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(g.data()); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("its folder is open to others: %v %v", st.Mode(), err)
		}
	}
	for _, said := range g.logs {
		if strings.Contains(said, "invented-owner-token") {
			t.Errorf("the token is in the log: %s", said)
		}
	}
	g.tick()
	if g.run() != run || len(g.connects) != 1 {
		t.Error("a second look did something")
	}

	// It ended: it is started again at the address it had.
	if err := run.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-run.done
	g.tick()
	if again := g.run(); again == run || again.address != run.address || !answers(again.address) || len(g.connects) != 1 {
		t.Errorf("after it ended: %+v, connects %d", again, len(g.connects))
	}
	// Another store is the person's to choose: theirs stops, and is kept.
	g.set(knowledge.SettingAdapter, "built-in")
	g.tick()
	if g.get(knowledge.SettingAdapter) != "built-in" || g.k.Address(g.id) != "" || answers(run.address) {
		t.Error("it runs on for a person who chose another store")
	}
	if _, err := os.Stat(g.data()); err != nil {
		t.Errorf("its pages were deleted: %v", err)
	}
	g.choose()
	g.tick()
	if g.k.Address(g.id) != run.address || len(g.connects) != 1 {
		t.Errorf("chosen again, it is at %q, connects %d", g.k.Address(g.id), len(g.connects))
	}
}

// A server started in its checkout has its data folder as "data", and a
// program named in the settings may be a relative path too. An instance is
// started in a folder of its own, where neither means the same.
func TestARelativeDataFolderAndProgramAreTheServersOwn(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	here, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	g := newRigAt(t, "data")
	if rel, err := filepath.Rel(here, self); err == nil {
		g.k.o.Config.Program = rel
	}
	if err := g.k.Use(context.Background(), g.id); err != nil {
		t.Fatal(err)
	}
	if at := g.k.Address(g.id); at == "" || !answers(at) {
		t.Errorf("it does not run: %q", at)
	}
	if st, err := os.Stat(filepath.Join(here, "data", Folder, g.id)); err != nil || !st.IsDir() {
		t.Errorf("its folder is not in the data folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(here, "data", Folder, "data")); err == nil {
		t.Error("a data folder was made inside the data folder")
	}
}

func TestAPersonIsGivenOneWhenTheyAsk(t *testing.T) {
	for name, before := range map[string][2]string{
		"no memory":             {knowledge.SettingAdapter, knowledge.None},
		"built-in store":        {knowledge.SettingAdapter, "built-in"},
		"an address left there": {waymarks.SettingAddress, "http://127.0.0.1:7"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t)
			g.set(before[0], before[1])
			g.tick()
			if g.run() != nil {
				t.Fatal("one runs for a person who did not choose it")
			}
			if !g.k.Offered() {
				t.Fatal("it is not offered")
			}
			if err := g.k.Use(context.Background(), g.id); err != nil {
				t.Fatal(err)
			}
			run := g.run()
			if run == nil || !answers(run.address) || g.get(knowledge.SettingAdapter) != waymarks.Name || g.get(waymarks.SettingAddress) != run.address {
				t.Fatalf("asked for, it is %+v: %v", run, g.logs)
			}
			g.tick()
			if err := g.k.Use(context.Background(), g.id); err != nil || g.run() != run || len(g.connects) != 1 {
				t.Errorf("asked again: %v, connects %d", err, len(g.connects))
			}
		})
	}
	t.Run("one that cannot be connected", func(t *testing.T) {
		g := newRig(t)
		g.set(knowledge.SettingAdapter, "built-in")
		g.refuse = errors.New("the invented store did not answer")
		if err := g.k.Use(context.Background(), g.id); err == nil || g.get(knowledge.SettingAdapter) != "built-in" {
			t.Errorf("%v, and the store is %q", err, g.get(knowledge.SettingAdapter))
		}
		g.tick()
		if g.run() != nil {
			t.Error("it runs on for a person who is not on it")
		}
	})
	t.Run("as the server stops", func(t *testing.T) {
		g := newRig(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		g.k.Run(ctx)
		if err := g.k.Use(context.Background(), g.id); err == nil || g.run() != nil {
			t.Errorf("one was started after the server stopped: %v", err)
		}
	})
}

func TestTheAdminTurnsItOnAndOffWithNoRestart(t *testing.T) {
	g := newRig(t)
	g.off = true
	g.choose()
	g.tick()
	if err := g.k.Use(context.Background(), g.id); !errors.Is(err, ErrNotOffered) || g.k.Offered() || g.run() != nil {
		t.Fatalf("not offered, and: %v", err)
	}
	g.off = false
	g.tick()
	run := g.run()
	if run == nil {
		t.Fatalf("offered, and none runs: %v", g.logs)
	}
	g.off = true
	g.tick()
	if g.run() != nil || answers(run.address) {
		t.Error("it runs on after the admin turned it off")
	}
	if _, err := os.Stat(g.data()); err != nil {
		t.Errorf("its pages were deleted: %v", err)
	}
	g.off = false
	g.tick()
	if g.k.Address(g.id) != run.address || len(g.connects) != 1 {
		t.Errorf("turned on again, it is at %q, connects %d", g.k.Address(g.id), len(g.connects))
	}
}

func TestAnInstanceWhosePortIsTakenMovesAndIsNotConnectedAgain(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.tick()
	before := g.run().address
	g.k.stopAll()
	l, err := net.Listen("tcp", strings.TrimPrefix(before, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	g.fresh()
	g.tick()
	now := g.run()
	if now == nil || now.address == before || g.get(waymarks.SettingAddress) != now.address || len(g.connects) != 1 {
		t.Fatalf("it is at %+v, the setting says %q, connects %d: %v", now, g.get(waymarks.SettingAddress), len(g.connects), g.logs)
	}
}

func TestAPersonWithAMemoryOfTheirOwnIsLeftAsTheyAre(t *testing.T) {
	for name, set := range map[string][2]string{
		"no memory":               {knowledge.SettingAdapter, knowledge.None},
		"built-in store":          {knowledge.SettingAdapter, "built-in"},
		"a Waymarks of their own": {waymarks.SettingAddress, "http://127.0.0.1:7"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t)
			g.set(set[0], set[1])
			g.tick()
			if _, err := os.Stat(g.data()); err == nil || g.run() != nil || len(g.connects) != 0 || g.get(set[0]) != set[1] {
				t.Errorf("something was made or changed: %v %v", g.connects, g.logs)
			}
		})
	}
	t.Run("one given later", func(t *testing.T) {
		g := newRig(t)
		g.choose()
		g.tick()
		run := g.run()
		g.set(waymarks.SettingAddress, "http://127.0.0.1:7")
		g.tick()
		if run.alive() || g.run() != nil || g.get(waymarks.SettingAddress) != "http://127.0.0.1:7" {
			t.Error("Keystone's own still runs, or the person's address was changed")
		}
		if _, err := os.Stat(g.data()); err != nil {
			t.Errorf("its pages were deleted: %v", err)
		}
	})
}

func TestAConnectThatFailedIsTriedAgainWithTheSameInstance(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.refuse = errors.New("the invented store did not answer")
	g.tick()
	run := g.run()
	time.Sleep(5 * time.Millisecond)
	g.refuse = nil
	g.tick()
	if len(g.connects) != 2 || g.connects[0] != g.connects[1] || g.run() != run || g.get(knowledge.SettingAdapter) != waymarks.Name {
		t.Errorf("connects %q, store %q: %v", g.connects, g.get(knowledge.SettingAdapter), g.logs)
	}
}

func TestAnInstanceThatKeepsFailingIsTriedLessOftenAndSaidOnce(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.tick()
	g.k.stopAll()
	if err := os.WriteFile(filepath.Join(g.data(), "broken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g.fresh()
	g.logs = nil
	for range 3 {
		g.k.person(g.id).retry = time.Time{}
		g.tick()
	}
	p := g.k.person(g.id)
	if p.fails != 3 || time.Until(p.retry) <= 0 || len(g.logs) != 1 || !strings.Contains(g.logs[0], "the invented instance is broken") {
		t.Errorf("fails %d, next in %s, said %q", p.fails, time.Until(p.retry), g.logs)
	}
	if _, err := os.Stat(g.data() + ".pid"); err == nil {
		t.Error("a pid file is left for a program that ended")
	}
}

func TestTheInstancesStopWithTheServerAndOneLeftBehindIsEndedFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no interrupt for a program with no console")
	}
	g := newRig(t)
	g.choose()
	g.k.o.Config.Every = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { g.k.Run(ctx); close(ended) }()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if kept, _ := readKept(g.data() + ".json"); kept.Connected {
			break
		}
		if time.Now().After(end) {
			t.Fatal("no instance was connected")
		}
	}
	cancel()
	<-ended
	if _, err := os.Stat(filepath.Join(g.data(), "ended")); err != nil {
		t.Errorf("it was not asked to end: %v", err)
	}

	// The server is killed: its instance runs on, and a new server's keeper
	// ends it before it starts one on the same folder.
	g.fresh()
	g.tick()
	left := g.run()
	g.fresh()
	g.tick()
	select {
	case <-left.done:
	case <-time.After(5 * time.Second):
		t.Fatal("two instances run on one folder")
	}
	if g.run() == nil || !g.run().alive() {
		t.Errorf("no instance runs after: %v", g.logs)
	}
	// A pid that is another program's now is let be.
	pid := g.data() + ".other.pid"
	if err := os.WriteFile(pid, fmt.Append(nil, os.Getpid()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := endLeftover(pid, g.data()); err != nil {
		t.Errorf("another program's pid: %v", err)
	}
}

func TestWithNoProgramNothingIsMadeOrOffered(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.k.o.Config.Program = filepath.Join(t.TempDir(), "none")
	g.tick()
	g.tick()
	if len(g.logs) != 1 || !strings.Contains(g.logs[0], "no Waymarks program") {
		t.Errorf("said %q", g.logs)
	}
	if g.k.Offered() || g.k.Use(context.Background(), g.id) == nil {
		t.Error("it is offered with no program to run")
	}
	if _, err := os.Stat(filepath.Join(g.in.Dir(), Folder)); err == nil {
		t.Error("a folder was made")
	}
}

func TestRemovingAPersonDeletesTheirWaymarks(t *testing.T) {
	g := newRig(t)
	g.choose()
	g.tick()
	g.k.stopAll()
	if res, err := g.in.Remove(g.id); err != nil || res.Leftover != "" {
		t.Fatalf("%+v %v", res, err)
	}
	left, err := os.ReadDir(filepath.Join(g.in.Dir(), Folder))
	if err != nil || len(left) != 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}
