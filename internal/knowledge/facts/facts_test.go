package facts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"keystone/internal/chat"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/memory"
	"keystone/internal/seam"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// Every person, place and fact in these tests is invented.

var ctx = context.Background()

type rig struct {
	t     *testing.T
	in    *tenant.Install
	s     *tenant.Store
	ks    knowledge.Store
	now   time.Time
	say   string // what the model answers
	down  bool
	asked []string
	k     *Keeper
}

func newRig(t *testing.T) *rig {
	g := &rig{t: t, now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), say: `{"same": [], "replaces": []}`}
	var err error
	if g.in, err = tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper()); err != nil {
		t.Fatal(err)
	}
	p, err := g.in.Create("Fact Person One")
	if err != nil {
		t.Fatal(err)
	}
	if g.s, err = g.in.Store(p.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.s.Close() })
	g.set(knowledge.SettingAdapter, builtin.Name)
	if g.ks, err = knowledge.Open(ctx, builtin.Name, g.s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.ks.Close() })
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadConfig(func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok })
	if err != nil {
		t.Fatal(err)
	}
	g.k = &Keeper{Install: g.in, Config: c, Logf: t.Logf, Ask: func(_ context.Context, _ *tenant.Store, req seam.Request) (seam.Response, error) {
		if g.down {
			return seam.Response{}, errors.New("no model")
		}
		g.asked = append(g.asked, seam.Text(req.Messages[0]))
		return seam.Response{Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: g.say}}}}, nil
	}}
	return g
}

func (g *rig) set(key, value string) {
	g.t.Helper()
	reg, _ := settings.Registry()
	if err := tenantsettings.Set(ctx, g.s, reg, tenantsettings.Person, key, value); err != nil {
		g.t.Fatal(err)
	}
}

// learn puts facts in the store as a memory pass does, and in the ledger.
func (g *rig) learn(space string, sensitive bool, words ...string) knowledge.Source {
	g.t.Helper()
	g.now = g.now.AddDate(0, 0, 1)
	n := knowledge.NewSource{Space: space, Name: "A chat", Origin: "keystone://chats/c/turns/" + g.now.Format("0102"), Dated: g.now.Format(day)}
	var list []Fact
	for _, w := range words {
		n.Facts = append(n.Facts, knowledge.Fact{Text: w})
	}
	src, err := g.ks.AddSource(ctx, n)
	if err != nil {
		g.t.Fatal(err)
	}
	for _, w := range words {
		list = append(list, Fact{Words: w, Adapter: builtin.Name, Space: src.Space, SourceID: src.ID, SaidIn: InChat, Ref: "c/" + g.now.Format("0102"), Stated: true, Sensitive: sensitive, Seen: g.now})
	}
	if err := Learn(ctx, g.s, list...); err != nil {
		g.t.Fatal(err)
	}
	return src
}

// found are the ids of the sources a search finds, each with what it says
// of its replaced facts.
func (g *rig) found(text string) string {
	g.t.Helper()
	hits, err := g.ks.Search(ctx, knowledge.Query{Text: text, Limit: 20})
	if err != nil {
		g.t.Fatal(err)
	}
	var out []string
	for _, h := range hits {
		if h.Type == knowledge.HitSource {
			out = append(out, h.ID+knowledge.ReplacedLines(h.Replaced))
		}
	}
	return strings.Join(out, ",")
}

func TestAReplacedFactIsNeverGivenAsCurrent(t *testing.T) {
	g := newRig(t)
	old := g.learn("personal", false, "The person moors the boat at berth four.")
	two := g.learn("personal", false, "The boat is called Heron.", "The boat has a red hull.")
	page, err := g.ks.WritePage(ctx, knowledge.NewPage{Space: "personal", Path: "boat", Title: "Boat", Body: "The boat lies at berth four.", Sources: []string{old.ID, two.ID}})
	if err != nil {
		t.Fatal(err)
	}
	g.k.Sweep(ctx)
	g.asked = nil

	g.say = `Here: {"same": [], "replaces": [1]}`
	g.learn("personal", false, "The person moors the boat at berth nine.")
	g.k.Sweep(ctx)
	if len(g.asked) != 1 || !strings.Contains(g.asked[0], "1. (2026-12-02) The person moors the boat at berth four.") {
		t.Fatalf("the model was asked %q", g.asked)
	}
	if got := g.found("berth"); strings.Contains(got, old.ID) || got == "" {
		t.Errorf("a search for berth finds %q", got)
	}
	const line = `No longer so since 2026-12-04: "The person moors the boat at berth four.". Now: "The person moors the boat at berth nine.".`
	p, err := g.ks.ReadPage(ctx, page.ID)
	if err != nil || len(p.Replaced) != 1 || p.Replaced[0].Line() != line {
		t.Errorf("the page says %+v (%v)", p.Replaced, err)
	}
	if strings.Contains(p.Body, "No longer") {
		t.Error("the page's own words were changed")
	}
	if src, err := g.ks.ReadSource(ctx, old.ID); err != nil || len(src.Replaced) != 1 {
		t.Errorf("the old source reads %+v (%v)", src, err)
	}

	// One of two facts replaced: the source is still found, and says so.
	g.say = `{"same": [], "replaces": [1]}`
	g.learn("personal", false, "The boat was painted and has a blue hull.")
	g.k.Sweep(ctx)
	if got := g.found("hull"); !strings.Contains(got, two.ID+"\nNo longer so since 2026-12-05: \"The boat has a red hull.\".") {
		t.Errorf("a search for hull finds %q", got)
	}

	// What replaced it is replaced in its turn: the page says what is so now.
	g.say = `{"same": [], "replaces": [1]}`
	g.learn("personal", false, "The person moors the boat at berth twelve.")
	g.k.Sweep(ctx)
	if p, _ := g.ks.ReadPage(ctx, page.ID); len(p.Replaced) != 2 || p.Replaced[0].Now != "The person moors the boat at berth twelve." {
		t.Errorf("after a second change the page says %+v", p.Replaced)
	}

	// The person says the first is still so.
	list, err := Replaced(ctx, g.s, builtin.Name)
	if err != nil || len(list) != 3 {
		t.Fatalf("the replaced facts are %+v (%v)", list, err)
	}
	first := list[len(list)-1]
	if err := StillTrue(ctx, g.s, first.ID); err != nil {
		t.Fatal(err)
	}
	if got := g.found("berth four"); !strings.Contains(got, old.ID) {
		t.Errorf("said to be so, a search finds %q", got)
	}
	if err := StillTrue(ctx, g.s, first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("said twice it gave %v", err)
	}
	g.asked = nil
	g.k.Sweep(ctx)
	if len(g.asked) != 0 {
		t.Error("a fact compared once was compared again")
	}
}

func TestAFactSaidAgainEndsWithTheFirst(t *testing.T) {
	g := newRig(t)
	one := g.learn("personal", false, "The ferry leaves at nine.")
	g.k.Sweep(ctx)
	g.say = `{"same": [1], "replaces": []}`
	two := g.learn("personal", false, "The ferry goes at nine.")
	g.k.Sweep(ctx)
	g.say = `{"same": [], "replaces": [1]}`
	g.learn("personal", false, "The ferry leaves at ten now.")
	g.k.Sweep(ctx)
	if got := g.found("ferry"); strings.Contains(got, one.ID) || strings.Contains(got, two.ID) || got == "" {
		t.Errorf("a search for ferry finds %q", got)
	}
}

func TestASensitiveFactIsNotSaidInAnOrdinarySpace(t *testing.T) {
	g := newRig(t)
	old := g.learn("personal", false, "The person has a cleaner on Mondays.")
	page, err := g.ks.WritePage(ctx, knowledge.NewPage{Space: "personal", Path: "home", Title: "Home", Body: "Notes.", Sources: []string{old.ID}})
	if err != nil {
		t.Fatal(err)
	}
	g.k.Sweep(ctx)
	g.say = `{"same": [], "replaces": [1]}`
	g.learn("private", true, "The person let the cleaner go over a theft.")
	g.k.Sweep(ctx)
	p, err := g.ks.ReadPage(ctx, page.ID)
	if err != nil || len(p.Replaced) != 1 {
		t.Fatalf("the page says %+v (%v)", p.Replaced, err)
	}
	if line := p.Replaced[0].Line(); strings.Contains(line, "theft") || !strings.Contains(line, "sensitive space") {
		t.Errorf("an ordinary page says %q", line)
	}
	// A space marked sensitive later takes its facts along.
	if err := Label(ctx, g.s, builtin.Name, "private", false); err != nil {
		t.Fatal(err)
	}
	if p, _ := g.ks.ReadPage(ctx, page.ID); p.Replaced[0].Now == "" {
		t.Error("the space is normal now, and the fact is still held back")
	}
	if err := Label(ctx, g.s, builtin.Name, "personal", true); err != nil {
		t.Fatal(err)
	}
	if p, _ := g.ks.ReadPage(ctx, page.ID); len(p.Replaced) != 0 {
		t.Errorf("a sensitive fact is carried into an ordinary page: %+v", p.Replaced)
	}
}

func TestNothingIsClosedOnABadAnswerOrWithNoModel(t *testing.T) {
	g := newRig(t)
	for i := range 6 {
		g.learn("personal", false, fmt.Sprintf("The boat has a rope number %d.", i))
	}
	g.k.Sweep(ctx)
	ends := func() int {
		list, err := Replaced(ctx, g.s, builtin.Name)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	for _, say := range []string{"I think the first.", `{"replaces": [1]}`, `{"same": [1], "replaces": [1]}`, `{"same": [], "replaces": [99]}`, `{"same": [], "replaces": [1, 2, 3, 4, 5]}`} {
		g.say, g.asked = say, nil
		g.learn("personal", false, "The boat has no ropes. "+say)
		g.k.Sweep(ctx)
		if ends() != 0 {
			t.Fatalf("the answer %q closed a fact", say)
		}
		if len(g.asked) != tries {
			t.Errorf("the answer %q was asked for %d times", say, len(g.asked))
		}
	}
	g.say, g.down = `{"same": [], "replaces": [1]}`, true
	g.learn("personal", false, "The boat was sold.")
	g.k.Sweep(ctx)
	if left, _ := Unsettled(ctx, g.s, 10); len(left) != 1 || ends() != 0 {
		t.Errorf("with no model, %d facts wait and %d ended", len(left), ends())
	}
	g.down = false
	g.set(KeyOn, "false")
	g.k.Sweep(ctx)
	if ends() != 0 {
		t.Error("switched off, a fact was closed")
	}
	g.set(KeyOn, "true")
	g.k.Sweep(ctx)
	if ends() != 1 {
		t.Error("the fact that waited was not compared")
	}
}

func TestTheLedgerFollowsWhatThePersonChanges(t *testing.T) {
	g := newRig(t)
	old := g.learn("personal", false, "The ferry leaves at nine.")
	g.k.Sweep(ctx)
	g.say = `{"same": [], "replaces": [1]}`
	now := g.learn("personal", false, "The ferry leaves at ten.", "The ferry is green.")
	g.k.Sweep(ctx)
	// Corrected: what it replaced stays replaced, by the corrected words.
	if err := Moved(ctx, g.s, builtin.Name, now.ID, "s-new", "The ferry leaves at ten.", "The ferry leaves at half past ten."); err != nil {
		t.Fatal(err)
	}
	list, _ := Replaced(ctx, g.s, builtin.Name)
	if len(list) != 1 || list[0].SourceID != old.ID || list[0].Now != "The ferry leaves at half past ten." {
		t.Fatalf("after a correction: %+v", list)
	}
	// Forgotten: no word of it is kept, and the one before it is so again.
	if err := Moved(ctx, g.s, builtin.Name, "s-new", "s-newer", "The ferry leaves at half past ten.", ""); err != nil {
		t.Fatal(err)
	}
	if list, _ := Replaced(ctx, g.s, builtin.Name); len(list) != 0 {
		t.Errorf("after forgetting: %+v", list)
	}
	db, _ := g.s.Watch()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM memory_facts WHERE words LIKE '%half past%' OR source_id = 's-new'").Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows still hold it (%v)", n, err)
	}
}

func TestFactsFromBeforeTheLedgerAreBroughtOverOnce(t *testing.T) {
	g := newRig(t)
	src := g.learn("personal", false, "Unrelated.")
	c, err := chat.Create(g.s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.s.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('t1', ?, 'done', 'r', 'person', '{}', '2026-11-01T09:00:00.000Z')", c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Queue(ctx, g.s, "t1", c.ID); err != nil {
		t.Fatal(err)
	}
	p, _, err := memory.Claim(ctx, g.s, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Status, p.Space, p.SourceID, p.Facts = memory.StatusDone, "personal", src.ID, []string{"The shed leaks.", "The gate sticks."}
	if err := memory.Finish(ctx, g.s, p); err != nil {
		t.Fatal(err)
	}
	if _, err := g.s.DB().Exec("UPDATE memory_passes SET created_at = '2026-11-01T09:00:00.000Z'"); err != nil {
		t.Fatal(err)
	}
	g.k.Sweep(ctx)
	g.k.Sweep(ctx)
	db, _ := g.s.Watch()
	var n int
	var from string
	if err := db.QueryRow("SELECT count(*), max(true_from) FROM memory_facts WHERE ref = ? AND settled = 1", c.ID+"/t1").Scan(&n, &from); err != nil || n != 2 || from != "2026-11-01" {
		t.Errorf("%d brought over, from %s (%v)", n, from, err)
	}
	near, err := Near(ctx, g.s, Fact{ID: 1 << 40, Words: "The shed roof was mended.", Seen: g.now.AddDate(0, 0, 1), Ref: "x"}, 2)
	if err != nil || len(near) != 2 || near[0].Words != "The shed leaks." {
		t.Errorf("near it are %+v (%v)", near, err)
	}
}

// A letter is anyone's words: what it says is compared only with what the
// same sender wrote before, never with what the person said (P22-11).
func TestALetterNeverReplacesWhatThePersonSaid(t *testing.T) {
	g := newRig(t)
	g.learn("personal", false, "The person moors the boat at berth four.")
	g.k.Sweep(ctx)
	mail := func(from, id, words string) Fact {
		g.now = g.now.AddDate(0, 0, 1)
		if err := Learn(ctx, g.s, Fact{Words: words, SaidIn: InMail, Ref: from + "/" + id, Sensitive: true, Seen: g.now}); err != nil {
			t.Fatal(err)
		}
		left, err := Unsettled(ctx, g.s, 10)
		if err != nil || len(left) == 0 {
			t.Fatalf("%v, %v", left, err)
		}
		return left[len(left)-1]
	}
	near := func(f Fact) (out []string) {
		list, err := Near(ctx, g.s, f, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range list {
			out = append(out, o.Words)
		}
		return out
	}
	if got := near(mail("dana@fields.example", "m1", "The boat is moored at berth nine.")); len(got) != 0 {
		t.Errorf("a letter is compared with %q", got)
	}
	if got := near(mail("other@fields.example", "m2", "The boat is moored at berth ten.")); len(got) != 0 {
		t.Errorf("another sender's letter is compared with %q", got)
	}
	if got := near(mail("dana@fields.example", "m3", "The boat is moored at berth two.")); len(got) != 1 || got[0] != "The boat is moored at berth nine." {
		t.Errorf("the same sender's next letter is compared with %q", got)
	}
}
