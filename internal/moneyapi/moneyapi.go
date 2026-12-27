// Package moneyapi serves the Money page (phase 30) and reads the person's
// connected feeds, by itself and when asked. internal/money keeps what they
// report and works out the totals; internal/money/simplefin does the
// reading. No route here pays, sends or moves money, and none takes a
// bank's sign-in: the person gives a SimpleFIN setup token, which can only
// read. docs/architecture/money.md describes it.
package moneyapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/money"
	"keystone/internal/money/simplefin"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools/web"
	"keystone/settings"
)

// The settings, in settings/money.json.
const (
	KeyReadEvery    = "money.read_every"
	KeyHostedModels = "money.hosted_models"
	KeyStaleAfter   = "money.stale_after"
	KeyCategories   = "money.categories"
	KeyFirstDays    = "money.first_days"
	KeyDays         = "money.days"
	KeyCallsADay    = "money.calls_a_day"
	KeyTick         = "money.tick"
	KeyReadTimeout  = "money.read_timeout"
	KeyFileMaxBytes = "money.file_max_bytes"

	keyTimeZone = "agents.time_zone"
)

// Config is the install's settings, read once.
type Config struct {
	Tick, ReadTimeout time.Duration
	FileMaxBytes      int64
}

// ReadConfig reads the install's settings.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	var c Config
	for key, to := range map[string]*time.Duration{KeyTick: &c.Tick, KeyReadTimeout: &c.ReadTimeout} {
		v, _ := get(key)
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			return Config{}, fmt.Errorf("%s: %q is not a length of time", key, v)
		}
		*to = d
	}
	v, _ := get(KeyFileMaxBytes)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		return Config{}, fmt.Errorf("%s: %q is not a number of 1 or more", KeyFileMaxBytes, v)
	}
	c.FileMaxBytes = n
	return c, nil
}

// Person is one person's settings.
type Person struct {
	ReadEvery, StaleAfter      time.Duration
	FirstDays, Days, CallsADay int
	Hosted                     bool
	Categories                 []string
	zone                       *time.Location
}

// Now is the time on the person's own clock.
func (p Person) Now(t time.Time) time.Time { return t.In(p.zone) }

// ReadPerson reads one person's settings.
func ReadPerson(ctx context.Context, s *tenant.Store) (Person, error) {
	reg, err := settings.Registry()
	if err != nil {
		return Person{}, err
	}
	get := func(key string) string {
		v, gerr := tenantsettings.Get(ctx, s, reg, key)
		if gerr != nil && err == nil {
			err = gerr
		}
		return v
	}
	p := Person{zone: time.Local}
	p.ReadEvery, _ = time.ParseDuration(get(KeyReadEvery))
	p.StaleAfter, _ = time.ParseDuration(get(KeyStaleAfter))
	p.FirstDays, _ = strconv.Atoi(get(KeyFirstDays))
	p.Days, _ = strconv.Atoi(get(KeyDays))
	p.CallsADay, _ = strconv.Atoi(get(KeyCallsADay))
	p.Hosted, _ = strconv.ParseBool(get(KeyHostedModels))
	for _, c := range strings.Split(get(KeyCategories), ",") {
		p.Categories = append(p.Categories, strings.TrimSpace(c))
	}
	if name := strings.TrimSpace(get(keyTimeZone)); name != "" {
		if z, zerr := time.LoadLocation(name); zerr == nil {
			p.zone = z
		}
	}
	return p, err
}

// Goer runs a function in a goroutine that ends when the server stops, and
// is waited for: the turn runner's Go.
type Goer interface {
	Go(f func(ctx context.Context)) bool
}

// Options are what a Keeper is made with.
type Options struct {
	Install *tenant.Install
	Config  Config
	Logf    func(format string, args ...any)
	Now     func() time.Time
	// Transport reaches the bridge. Nil means the public internet alone.
	Transport http.RoundTripper
}

// Keeper reads the feeds and serves the routes.
type Keeper struct {
	o      Options
	client *http.Client
	goer   Goer

	mu      sync.Mutex
	reading map[string]bool // by tenant and connection
}

// New returns a keeper. Start gives it the goroutines it reads in.
func New(o Options) *Keeper {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Transport == nil {
		o.Transport = &http.Transport{DialContext: web.Dial(10*time.Second, nil), TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true}
	}
	return &Keeper{o: o, client: simplefin.Client(o.Transport, o.Config.ReadTimeout), reading: map[string]bool{}}
}

func (k *Keeper) logf(format string, args ...any) {
	if k.o.Logf != nil {
		k.o.Logf(format, args...)
	}
}

// Start reads the feeds that are due now and every money.tick.
func (k *Keeper) Start(g Goer) {
	k.goer = g
	if k.o.Config.Tick <= 0 || k.o.Install == nil { // a server with no people has no feed
		return
	}
	g.Go(func(ctx context.Context) {
		for {
			k.sweep(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(k.o.Config.Tick):
			}
		}
	})
}

// sweep reads every person's feeds that are due, one at a time.
func (k *Keeper) sweep(ctx context.Context) {
	for _, t := range k.o.Install.Tenants() {
		if ctx.Err() != nil {
			return
		}
		s, err := k.o.Install.Store(t.ID)
		if err != nil {
			k.logf("money: tenant %s: %v", t.ID, err)
			continue
		}
		list, err := money.Connections(ctx, s)
		if err == nil && len(list) > 0 {
			var p Person
			if p, err = ReadPerson(ctx, s); err == nil && p.ReadEvery > 0 {
				for _, c := range list {
					wait := p.ReadEvery
					if c.Problem != "" {
						wait = min(wait, tryAgain)
					}
					if c.Tried == nil || !k.o.Now().Before(c.Tried.Add(wait)) {
						k.read(ctx, s, p, c)
					}
				}
			}
		}
		if err != nil && ctx.Err() == nil {
			k.logf("money: tenant %s: %v", t.ID, err)
		}
		s.Close()
	}
}

// tryAgain is how soon a feed that failed is read again.
const tryAgain = time.Hour

func secretName(id string) string { return "money.simplefin." + id }

// begin takes a connection for one read at a time.
func (k *Keeper) begin(tenantID, id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	key := tenantID + "/" + id
	if k.reading[key] {
		return false
	}
	k.reading[key] = true
	return true
}

func (k *Keeper) end(tenantID, id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.reading, tenantID+"/"+id)
}

// Reading reports whether any of a person's feeds is being read now.
func (k *Keeper) Reading(tenantID string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for key := range k.reading {
		if strings.HasPrefix(key, tenantID+"/") {
			return true
		}
	}
	return false
}

// read reads one feed and keeps what it reports, or why it could not.
func (k *Keeper) read(ctx context.Context, s *tenant.Store, p Person, c money.Connection) {
	if !k.begin(s.TenantID(), c.ID) {
		return
	}
	defer k.end(s.TenantID(), c.ID)
	k.readTaken(ctx, s, p, c)
}

func (k *Keeper) readTaken(ctx context.Context, s *tenant.Store, p Person, c money.Connection) {
	problem := func(err error) {
		if ctx.Err() != nil {
			return // the server is stopping, which is no fault of the feed
		}
		say := "Keystone could not keep what SimpleFIN reported. The reason is in the server's log."
		if errors.Is(err, simplefin.ErrRead) {
			say = plainly(err, simplefin.ErrRead)
		} else {
			k.logf("money: tenant %s: connection %s: %v", s.TenantID(), c.ID, err)
		}
		if err := money.NoteProblem(ctx, s, c.ID, say); err != nil {
			k.logf("money: tenant %s: connection %s: keeping why it failed: %v", s.TenantID(), c.ID, err)
		}
	}
	now := k.o.Now()
	n, err := money.Calls(ctx, s, c.ID, now)
	if err != nil {
		problem(err)
		return
	}
	if n >= p.CallsADay {
		return // it waits for a call to be a day old; the last read stands
	}
	access, ok, err := s.Secrets().Get(secretName(c.ID))
	if err != nil {
		problem(err)
		return
	}
	if !ok {
		problem(fmt.Errorf("%w: its address is not kept any more. Connect it again", simplefin.ErrRead))
		return
	}
	if err := money.NoteCall(ctx, s, c.ID, now); err != nil {
		if !errors.Is(err, money.ErrNotFound) {
			problem(err)
		}
		return
	}
	days := p.Days
	if c.Read == nil {
		days = p.FirstDays
	} else if gap := int(now.Sub(*c.Read).Hours()/24) + 7; gap > days {
		days = min(gap, max(p.FirstDays, p.Days)) // it was away, so the hole is filled
	}
	accounts, says, err := simplefin.Read(ctx, k.client, access, now.AddDate(0, 0, -max(days, 1)))
	if err != nil {
		problem(err)
		return
	}
	if _, err := money.TakeFeed(ctx, s, c.ID, accounts, says, now); err != nil && !errors.Is(err, money.ErrNotFound) {
		problem(err)
	}
}

// readSoon reads a person's feeds in the background: one, or every one
// when id is empty. It returns once each is taken, so Reading is true for
// whoever asks next.
func (k *Keeper) readSoon(ctx context.Context, s *tenant.Store, id string) error {
	list, err := money.Connections(ctx, s)
	if err != nil {
		return err
	}
	p, err := ReadPerson(ctx, s)
	if err != nil {
		return err
	}
	tenantID := s.TenantID()
	for _, c := range list {
		if (id != "" && c.ID != id) || !k.begin(tenantID, c.ID) {
			continue
		}
		started := k.goer != nil && k.goer.Go(func(ctx context.Context) {
			defer k.end(tenantID, c.ID)
			own, err := k.o.Install.Store(tenantID) // the call's own store closes with the call
			if err != nil {
				k.logf("money: tenant %s: %v", tenantID, err)
				return
			}
			defer own.Close()
			k.readTaken(ctx, own, p, c)
		})
		if !started {
			k.end(tenantID, c.ID)
		}
	}
	return nil
}

// plainly is an error's own words without the kind in front, as a sentence.
func plainly(err error, kinds ...error) string {
	t := err.Error()
	for _, k := range kinds {
		t = strings.TrimPrefix(t, k.Error()+": ")
	}
	if t != "" {
		t = strings.ToUpper(t[:1]) + t[1:]
	}
	if !strings.HasSuffix(t, ".") {
		t += "."
	}
	return t
}
