package facts

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/unattended"
	"keystone/settings"
)

// The settings, in settings/knowledge.json.
const (
	KeyOn          = "knowledge.facts_replace"
	KeyPrompt      = "knowledge.facts_prompt"
	KeyTick        = "knowledge.facts_tick"
	KeyCompareMost = "knowledge.facts_compare_most"
	KeyReplaceMost = "knowledge.facts_replace_most"
)

const (
	// aSweep is the most facts of one person compared in one round, so
	// nobody waits long behind somebody else's.
	aSweep = 10
	// answerTokens is room for two short lists of numbers.
	answerTokens = 300
	tries        = 3
)

// Config is the install's settings.
type Config struct {
	Tick                     time.Duration
	Prompt                   string
	CompareMost, ReplaceMost int
}

// ReadConfig reads the install's settings.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	var c Config
	v, _ := get(KeyTick)
	var err error
	if c.Tick, err = time.ParseDuration(v); err != nil || c.Tick < 0 {
		return c, fmt.Errorf("%s: %q is not a length of time", KeyTick, v)
	}
	c.Prompt, _ = get(KeyPrompt)
	for _, n := range []struct {
		key         string
		least, most int
		into        *int
	}{{KeyCompareMost, 1, 200, &c.CompareMost}, {KeyReplaceMost, 1, 20, &c.ReplaceMost}} {
		v, _ := get(n.key)
		if *n.into, err = strconv.Atoi(v); err != nil || *n.into < n.least || *n.into > n.most {
			return c, fmt.Errorf("%s: %q is not a number from %d to %d", n.key, v, n.least, n.most)
		}
	}
	return c, nil
}

// Goer runs a function in a goroutine that ends when the server stops.
type Goer interface {
	Go(f func(ctx context.Context)) bool
}

// Asker makes one model call for a person with no chat behind it. It goes
// only to a model that is local or trusted.
type Asker func(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Response, error)

// Keeper compares new facts with the ones known before them.
type Keeper struct {
	Install *tenant.Install
	Config  Config
	Logf    func(format string, args ...any)
	Ask     Asker
	// Busy says somebody's own reply is being written: the comparing waits.
	Busy func() bool
}

// Start compares what is new, now and every knowledge.facts_tick.
func (k *Keeper) Start(g Goer) {
	if k.Config.Tick <= 0 || k.Install == nil || k.Ask == nil || strings.TrimSpace(k.Config.Prompt) == "" {
		return
	}
	g.Go(func(ctx context.Context) {
		for {
			k.Sweep(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(k.Config.Tick):
			}
		}
	})
}

// Sweep does a round for each person. A model that is off is no failure:
// the facts wait for the next round, and nothing is closed meanwhile.
func (k *Keeper) Sweep(ctx context.Context) {
	k.Install.Each(ctx, tenant.Walk{What: "facts", Held: unattended.Paused, Logf: k.Logf}, func(ctx context.Context, _ tenant.Tenant, s *tenant.Store) error {
		reg, err := settings.Registry()
		if err != nil {
			return err
		}
		on, err := tenantsettings.Get(ctx, s, reg, KeyOn)
		if err != nil || on != "true" {
			return err
		}
		adapter, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter)
		if err != nil {
			return err
		}
		if err := BringOver(ctx, s, adapter); err != nil {
			return err
		}
		return k.Round(ctx, s)
	})
}

// Round compares one person's new facts.
func (k *Keeper) Round(ctx context.Context, s *tenant.Store) error {
	list, err := Unsettled(ctx, s, aSweep)
	if err != nil {
		return err
	}
	for _, f := range list {
		if k.Busy != nil && k.Busy() {
			return nil
		}
		known, err := Near(ctx, s, f, k.Config.CompareMost)
		if err != nil {
			return err
		}
		var v Verdict
		if len(known) > 0 {
			ok := false
			for range tries {
				resp, err := k.Ask(ctx, s, Request(k.Config.Prompt, answerTokens, f, known))
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil {
					return nil // no model answers now: the fact waits
				}
				if v, err = Parse(seam.Text(resp.Message), known, k.Config.ReplaceMost); err == nil {
					ok = true
					break
				} else if !errors.Is(err, ErrUnreadable) {
					return err
				}
			}
			if !ok {
				v = Verdict{} // it does not read: nothing is closed on it
			}
		}
		if err := Settle(ctx, s, f, v); err != nil {
			return err
		}
	}
	return nil
}
