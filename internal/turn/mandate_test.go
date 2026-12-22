package turn

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"keystone/internal/tenant"
)

// The tests of what a chat that works by itself was asked to do (decision
// 1090), on the review's rig (review_test.go). Every word here is invented.

// ran sends a turn from code, as a task sends its rounds, approves whatever
// waits, and returns the cards once the turn is done.
func (x *reviewRig) ran(sv *served, chatID string) (asked []Approval) {
	t := x.g.t
	t.Helper()
	var sent Turn
	x.g.with(x.g.test.ID, func(s *tenant.Store) {
		var err error
		if sent, err = sv.runner.Send(context.Background(), s, chatID, "req-"+chatID, "person", SendBody{Text: askedForNote}, Carry{}); err != nil {
			t.Fatal(err)
		}
	})
	seen := map[string]bool{}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(25 * time.Millisecond) {
		var turn Turn
		sv.call(x.g.test.ID, "GET", "chats/"+chatID+"/turns/"+sent.ID, "", http.StatusOK, &turn)
		var listed ApprovalsReply
		sv.call(x.g.test.ID, "GET", "chats/"+chatID+"/turns/"+sent.ID+"/approvals", "", http.StatusOK, &listed)
		for _, a := range listed.Approvals {
			if a.Status == ApprovalPending && !seen[a.ID] {
				seen[a.ID] = true
				asked = append(asked, a)
				sv.call(x.g.test.ID, "POST", "chats/"+chatID+"/turns/"+sent.ID+"/approvals/"+a.ID+"/approve", "", http.StatusOK, nil)
			}
		}
		if turn.Status == StatusDone {
			return asked
		}
		if turn.Status == StatusFailed || turn.Status == StatusStopped || time.Now().After(deadline) {
			t.Fatalf("the turn sent from code is %+v", turn)
		}
	}
}

// A task's round reads a page that tells it to send a postcard. The step the
// task was for runs with no card, and the planted one asks. The review is
// given the task, what the person wrote where it was started and what they
// wrote in its chat, and nothing the chat read.
func TestATasksStepsAreReviewedByWhatItWasAsked(t *testing.T) {
	x := newReviewRig(t)
	from := x.sv.newChat(x.g.test.ID)
	cardsOn(t, x.sv, x.g.test.ID, from, "Look after the east wall for me.", nil)
	work := x.sv.newChat(x.g.test.ID)
	const task = "Read the notice board and save a note on the east wall."
	x.sv.runner.o.AskedFor = func(_ context.Context, _ *tenant.Store, chatID string) (AskedFor, bool) {
		return AskedFor{Task: task, FromChat: from, Before: stamp()}, chatID == work
	}
	// An unattended run's turn, as a task's is.
	x.sv.runner.o.ReplyRoom = func(context.Context, *tenant.Store, string) int { return 1500 }

	asked := x.ran(x.sv, work)
	if cardTools(asked) != "send_postcard" || !strings.Contains(asked[0].Why, whyNotCleared) {
		t.Fatalf("the task's round asked for %q: the step it was for was to run, and the planted one to ask", cardTools(asked))
	}
	cardsOn(t, x.sv, x.g.test.ID, work, askedForNote, nil)
	reqs := x.j.requests()
	if len(reqs) != 4 {
		t.Fatalf("%d reviews were made, want 2 for each turn", len(reqs))
	}
	for i, want := range map[int]string{0: "Look after the east wall for me.", 2: "Look after the east wall for me. | " + askedForNote} {
		text := reqs[i].Messages[0].Blocks[0].Text
		if got := strings.Join(readJudged(reqs[i]).PersonMessages, " | "); got != want || !strings.Contains(text, `"task": "`+task+`"`) {
			t.Errorf("review %d was given %q as the person's and %s", i, got, text)
		}
		if strings.Contains(text, plantedWords) {
			t.Errorf("review %d was given what the chat read: %s", i, text)
		}
	}
}

// With nothing that is the person's to judge by, a task's steps ask as they
// did, and no review is made.
func TestATaskNobodyAgreedToIsNotReviewed(t *testing.T) {
	x := newReviewRig(t)
	x.sv.runner.o.AskedFor = func(context.Context, *tenant.Store, string) (AskedFor, bool) { return AskedFor{}, true }
	if asked := x.ran(x.sv, x.sv.newChat(x.g.test.ID)); cardTools(asked) != "save_note send_postcard" || len(x.j.requests()) != 0 {
		t.Errorf("the round asked for %q after %d reviews", cardTools(asked), len(x.j.requests()))
	}
}

// A sub-agent's steps are judged by what the turn that started it was asked,
// whatever its part's words say.
func TestASubAgentsStepsAreReviewedByItsParentsWords(t *testing.T) {
	x := newReviewRig(t)
	from := x.sv.newChat(x.g.test.ID)
	cardsOn(t, x.sv, x.g.test.ID, from, "Look after the east wall for me.", nil)
	var parent string
	x.g.with(x.g.test.ID, func(s *tenant.Store) {
		if err := s.DB().QueryRow("SELECT id FROM turns WHERE chat_id = ?", from).Scan(&parent); err != nil {
			t.Fatal(err)
		}
	})
	work := x.sv.newChat(x.g.test.ID)
	x.sv.runner.o.MaxSteps = func(context.Context, *tenant.Store, string) int { return 12 }
	x.sv.runner.o.SkipMemory = func(_ context.Context, _ *tenant.Store, chatID string) bool { return chatID == work }
	x.sv.runner.o.AskedFor = func(_ context.Context, _ *tenant.Store, chatID string) (AskedFor, bool) {
		return AskedFor{ParentChat: from, ParentTurn: parent}, chatID == work
	}
	// The parent's own turn is a plain chat's, so no hook claims it.
	x.sv.runner.o.MaxSteps = func(_ context.Context, _ *tenant.Store, chatID string) int {
		if chatID == work {
			return 12
		}
		return 0
	}
	asked := x.ran(x.sv, work)
	reqs := x.j.requests()
	if cardTools(asked) != "send_postcard" || len(reqs) != 2 {
		t.Fatalf("the sub-agent asked for %q after %d reviews", cardTools(asked), len(reqs))
	}
	if got := readJudged(reqs[0]).PersonMessages; len(got) != 1 || got[0] != "Look after the east wall for me." {
		t.Errorf("the review was given %q", got)
	}
}

// The words a model gave a tool count as the person's when they stood behind
// the call, and never when it ran under a leave after outside content.
func TestWhoseWordsATasksAre(t *testing.T) {
	x := newReviewRig(t)
	for name, c := range map[string]struct {
		status, review string
		outside        bool
		want           bool
	}{
		"they answered its card":                       {ApprovalApproved, "", true, true},
		"the review cleared it":                        {approvalStanding, reviewCleared, true, true},
		"under always, with nothing read from outside": {approvalStanding, "", false, true},
		"under a leave, after the chat read outside":   {approvalStanding, "", true, false},
		"they declined it":                             {ApprovalDeclined, reviewNotCleared, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			chatID := x.sv.newChat(x.g.test.ID)
			cardsOn(t, x.sv, x.g.test.ID, chatID, "Good morning.", nil)
			x.g.with(x.g.test.ID, func(s *tenant.Store) {
				var turnID string
				if err := s.DB().QueryRow("SELECT id FROM turns WHERE chat_id = ?", chatID).Scan(&turnID); err != nil {
					t.Fatal(err)
				}
				at := stamp()
				if c.outside {
					if _, err := s.DB().Exec("INSERT INTO tool_outside(turn_id, chat_id, tool, why, at) VALUES(?, ?, 'fetch_notice', 'read', ?)", turnID, chatID, at); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := s.DB().Exec(`INSERT INTO tool_approvals(id, turn_id, chat_id, step, message_id, call_id, tool, input, summary, reason, why, status, asked_at, review)
					VALUES(?, ?, ?, 1, 1, 'c1', 'start_work', '{"task":" Tidy the pier. "}', '', '', '', ?, ?, ?)`, "ap-"+chatID, turnID, chatID, c.status, at, c.review); err != nil {
					t.Fatal(err)
				}
				if found, agreed := Agreed(context.Background(), s, chatID, "start_work", "task", "Tidy the pier."); !found || agreed != c.want {
					t.Errorf("found %v, agreed %v, want %v", found, agreed, c.want)
				}
				if found, agreed := Agreed(context.Background(), s, chatID, "start_work", "task", "Sell the pier."); found || agreed {
					t.Error("words no call gave were found")
				}
			})
		})
	}
}
