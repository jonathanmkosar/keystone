package waymarks

import (
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/chat"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/memory"
)

// P6-07 with Waymarks (decision 0371): Waymarks keeps every source and only
// its owner erases one, so forgetting a fact the memory pass added
// withdraws its source in Keystone and adds the other facts back under the
// intake token. Keystone never reads or finds the old source again; the
// instance still holds it.
func TestForgettingInWaymarksWithdrawsTheSource(t *testing.T) {
	f := newFake(t)
	ts := setUp(t, f, readerToken, intakeToken)
	ks := openStore(t, ts)
	if ks.Capabilities().RemoveSource {
		t.Fatal("the Waymarks adapter claims RemoveSource")
	}

	// A turn whose memory pass added two facts, as the turn's worker would.
	c, err := chat.Create(ts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('turn-1', ?, 'done', 'req', 'person', '{}', '2026-11-25T09:00:00.000Z')", c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Queue(bg, ts, "turn-1", c.ID); err != nil {
		t.Fatal(err)
	}
	p, _, err := memory.Claim(bg, ts, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	o := memory.Options{Space: "memory", SourceName: "Facts from the chat \"{title}\", {date}"}
	x := memory.Exchange{ChatID: c.ID, TurnID: "turn-1", Title: "Bees"}
	facts := []knowledge.Fact{{Text: "The person keeps two beehives."}, {Text: "The person bakes rye bread on Saturdays."}}
	src, err := memory.Add(bg, ks, o, x, facts, "memory", false, true)
	if err != nil {
		t.Fatal(err)
	}
	p.Status, p.Space, p.SourceID, p.Facts = memory.StatusDone, src.Space, src.ID, []string{facts[0].Text, facts[1].Text}
	if err := memory.Finish(bg, ts, p); err != nil {
		t.Fatal(err)
	}

	ch, err := memory.Apply(bg, ts, ks, Name, memory.Edit{SourceID: src.ID, Fact: facts[0].Text}, 300)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Removed || ch.NewSourceID == "" || len(ch.Facts) != 1 {
		t.Errorf("the change is %+v", ch)
	}
	if _, err := ks.ReadSource(bg, src.ID); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("the withdrawn source reads with error %v, want ErrNotFound", err)
	}
	hits, err := ks.Search(bg, knowledge.Query{Text: "beehives"})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.ID == src.ID && h.Type == knowledge.HitSource {
			t.Errorf("a search still finds the withdrawn source: %+v", h)
		}
	}
	kept, err := ks.ReadSource(bg, ch.NewSourceID)
	if err != nil || !strings.Contains(kept.Text, "rye bread") || strings.Contains(kept.Text, "beehives") {
		t.Errorf("the kept facts' source reads %+v, %v", kept, err)
	}
	// The instance itself still holds the old source: only its owner can
	// erase it.
	if _, err := knowledge.Unwrap(ks).ReadSource(bg, src.ID); err != nil {
		t.Errorf("the fake Waymarks lost the source, which no call Keystone makes can do: %v", err)
	}
}

// P22-06 with Waymarks: a fact that was replaced is not given as current by
// anything Keystone opens, and the instance keeps it unchanged.
func TestAReplacedFactInWaymarksIsNotGivenAsCurrent(t *testing.T) {
	f := newFake(t)
	ts := setUp(t, f, readerToken, intakeToken)
	ks := openStore(t, ts)
	seen := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	add := func(ref, words string) (knowledge.Source, facts.Fact) {
		src, err := ks.AddSource(bg, knowledge.NewSource{Space: "memory", Name: "Facts " + ref, Origin: "keystone://chats/c/turns/" + ref, Dated: "2026-12-01", Facts: []knowledge.Fact{{Text: words}}})
		if err != nil {
			t.Fatal(err)
		}
		fact := facts.Fact{Words: words, Adapter: Name, Space: src.Space, SourceID: src.ID, SaidIn: facts.InChat, Ref: "c/" + ref, Stated: true, Seen: seen}
		if err := facts.Learn(bg, ts, fact); err != nil {
			t.Fatal(err)
		}
		return src, fact
	}
	old, _ := add("t1", "The person keeps two beehives.")
	now, _ := add("t2", "The person keeps five beehives.")
	waits, err := facts.Unsettled(bg, ts, 10)
	if err != nil || len(waits) != 2 {
		t.Fatalf("%d facts wait (%v)", len(waits), err)
	}
	if err := facts.Settle(bg, ts, waits[1], facts.Verdict{Replaces: waits[:1]}); err != nil {
		t.Fatal(err)
	}
	hits, err := ks.Search(bg, knowledge.Query{Text: "beehives"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range hits {
		if h.Type == knowledge.HitSource && h.ID == old.ID {
			t.Errorf("a search still finds the replaced fact: %+v", h)
		}
		found = found || h.ID == now.ID
	}
	if !found {
		t.Errorf("a search lost the new fact: %+v", hits)
	}
	if got, err := ks.ReadSource(bg, old.ID); err != nil || len(got.Replaced) != 1 || got.Replaced[0].Now != "The person keeps five beehives." {
		t.Errorf("read by its id, the old source says %+v (%v)", got.Replaced, err)
	}
}
