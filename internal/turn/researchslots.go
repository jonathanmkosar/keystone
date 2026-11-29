package turn

import (
	"context"
	"sync"

	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Research and the local machine (P8-10). Research may use at most
// research.local_slots calls to local models at once, for each person, so
// live chat on the local model is never stuck behind it. What is here:
//
//   - A research turn is a turn of a chat Options.ResearchChat names: a
//     research task's own chat (its plan and its report) or one of its
//     parts'. Only one on Auto is counted, since only the router can send it
//     elsewhere. A live chat's turn is never counted and reads nothing here.
//   - The count is kept here, in memory, for each person (tenant), across
//     every research task they have (decision 0840). A restart forgets it,
//     which is right: a restart ends every turn that held a slot.
//   - Before the router is asked, a research turn takes a free slot. With
//     none free it is routed with router.Facts.LocalBusy: its local steps are
//     skipped as a down machine's are, with the notice local_busy, and it
//     never waits (decision 0841).
//   - A slot is held for the turn, not for each call, since the turn holds
//     its step for every tool step. It is given back as soon as the router
//     chooses a step that is not local, or the message is routed again
//     because the local machine did not answer, and otherwise when the turn
//     ends, however it ends.
//
// docs/architecture/research-mode.md, "The local machine", describes it.

// KeyResearchLocalSlots is the install's setting for how many research
// calls to local models one person may have at once.
const KeyResearchLocalSlots = "research.local_slots"

// CodeLocalBusy: a research turn found every one of the person's research
// slots on the local machine taken, and no other step may take it. It may
// be tried again.
const CodeLocalBusy = router.CodeLocalBusy

// NoticeLocalBusy is the notice a research reply carries when its local
// steps were passed over because the person's research slots were taken.
const NoticeLocalBusy = router.NoticeLocalBusy

// researchSlots keeps, for each tenant, the research turns that hold one of
// its local slots.
type researchSlots struct {
	mu   sync.Mutex
	held map[string]map[string]bool // tenant: turn IDs
}

// take gives turnID one of the tenant's limit slots and says whether it
// did. A turn that holds one already keeps it.
func (sl *researchSlots) take(tenantID, turnID string, limit int) bool {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.held == nil {
		sl.held = map[string]map[string]bool{}
	}
	turns := sl.held[tenantID]
	if turns[turnID] {
		return true
	}
	if len(turns) >= limit {
		return false
	}
	if turns == nil {
		turns = map[string]bool{}
		sl.held[tenantID] = turns
	}
	turns[turnID] = true
	return true
}

// give gives back turnID's slot, if it holds one.
func (sl *researchSlots) give(tenantID, turnID string) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if turns := sl.held[tenantID]; turns[turnID] {
		delete(turns, turnID)
		if len(turns) == 0 {
			delete(sl.held, tenantID)
		}
	}
}

// count is how many of the tenant's slots are held.
func (sl *researchSlots) count(tenantID string) int {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return len(sl.held[tenantID])
}

// researchTurn says a turn is research's.
func (r *Runner) researchTurn(ctx context.Context, s *tenant.Store, t row) bool {
	return r.o.ResearchChat != nil && r.o.ResearchChat(ctx, s, t.ChatID)
}

// takeResearchSlot is called before a turn on Auto is routed. A research
// turn takes one of the person's slots, or, with none free, is routed with
// its local steps skipped. Any other turn is routed as it is.
func (r *Runner) takeResearchSlot(ctx context.Context, s *tenant.Store, t row, in router.Input) router.Input {
	if !r.researchTurn(ctx, s, t) {
		return in
	}
	limit := r.number(ctx, s, KeyResearchLocalSlots)
	if !r.slots.take(s.TenantID(), t.ID, limit) {
		in.Facts.LocalBusy = true
	}
	return in
}

// keepResearchSlot is called after the router answered: the slot is kept
// only while the turn runs on a local step.
func (r *Runner) keepResearchSlot(s *tenant.Store, t row, res router.Result, err error) {
	if err != nil || res.Model.Class != models.ClassLocal {
		r.slots.give(s.TenantID(), t.ID)
	}
}

// giveResearchSlot gives back a turn's slot when the turn ends.
func (r *Runner) giveResearchSlot(s *tenant.Store, turnID string) {
	r.slots.give(s.TenantID(), turnID)
}
