package turn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/chat"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
)

// Steering (phase 24, decision 1095): a message the person sends while a
// turn is working. It joins the turn at its next step, waits for the turn
// to end, or stops the turn and is answered next. The message is a row of
// turn_steers until then, so a restart loses none.
//
// A message that joins is the person's own, in the chat record, under the
// last thing the turn wrote. A step is never cut in half: the tool call
// that runs is finished. A call after it that changes something and that
// the person did not themselves approve is held back, because their message
// may say not to; the model reads the message and decides again. A card
// that waits is closed the same way, so one held step no longer holds the
// chat. The review of a later step is given the message among what the
// person asked (review.go, mandate.go).
//
// docs/architecture/steering.md is the whole of it.

// EventSteer is the stream event of a message sent while the turn works:
// when it is taken, and again when something becomes of it.
const EventSteer = "steer"

// KeySteer is the person's setting for what such a message does when the
// call that sends it does not say.
const KeySteer = "chats.message_while_working"

// What a message sent while a turn works does.
const (
	SteerJoin  = "join"  // joins the turn at its next step
	SteerAfter = "after" // is answered once the turn has ended
	SteerStop  = "stop"  // stops the turn, and is answered next
)

// What became of it.
const (
	SteerWaiting = "waiting" // it waits for the turn's next step, or its end
	SteerJoined  = "joined"  // it is a message of the turn
	SteerSent    = "sent"    // it is the message of a turn of its own
	SteerLeft    = "left"    // the turn was stopped: it is in the chat, with no reply
	SteerRemoved = "removed" // the person took it back before it was read
)

// What a model reads in place of a result when a call was held back
// because the person said something.
const (
	textHeld     = "This tool was not run: the person sent a message before it started. Read their message first, then call it again if it is still what they want."
	textMessaged = "This tool was not run: the person sent a message instead of answering the request for approval. Read their message first, then call it again if it is still what they want."
)

// SteerBody sends a message while a turn works.
type SteerBody struct {
	Text string `json:"text,omitempty"`
	// Blocks is the message as blocks, for one with files, as in SendBody.
	// A message with files is never joined: it is answered after.
	Blocks []seam.Block `json:"blocks,omitempty"`
	// How is join, after or stop. Empty is the person's own setting,
	// chats.message_while_working.
	How string `json:"how,omitempty"`
}

// Steer is a message sent while a turn worked.
type Steer struct {
	ID     string `json:"id"`
	TurnID string `json:"turn_id"`
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
	// Files are the names of what was sent with it.
	Files []string `json:"files,omitempty"`
	// How is join, after or stop.
	How string `json:"how"`
	// Status is waiting, joined, sent, left or removed.
	Status string `json:"status"`
	// MessageID is the message it became, for joined and left.
	MessageID int64 `json:"message_id,omitempty"`
	// NextTurnID is the turn that answers it, for sent.
	NextTurnID string    `json:"next_turn_id,omitempty"`
	Created    time.Time `json:"created"`
}

func init() {
	streamEvents = append(streamEvents, api.EventDoc{
		Name:        EventSteer,
		Description: "A message the person sent while the turn works (status waiting), or what became of it: joined or left, after a message event that carries it into the record; sent, when the turn next_turn_id names answers it; or removed. It replaces an earlier steer event with the same id. One still waiting at the end event came as the turn ended and is settled at once after it: read the chat.",
		Data:        Steer{},
	})
}

// SteerRoutes returns the routes of a message sent while a turn works.
func SteerRoutes(r *Runner) []api.Route {
	const messages = api.Prefix + "chats/{id}/turns/{turn}/messages"
	return []api.Route{
		{
			Method: "POST", Path: messages, Handle: r.steer,
			Summary: "Send a message while this turn works. It joins the turn at its next step, is answered after it, or stops it and is answered next, as how says or the person's chats.message_while_working. A turn that has ended meanwhile loses nothing: the message is sent as a turn of its own, which next_turn_id names.",
			Body:    SteerBody{}, Reply: Steer{},
		},
		{
			Method: "POST", Path: messages + "/{steer}/now", Handle: r.steerNow,
			Summary: "Stop the turn and answer this waiting message next. It takes no body. A message that is no longer waiting is refused with 409.",
			Reply:   Steer{},
		},
		{
			Method: "DELETE", Path: messages + "/{steer}", Handle: r.unsteer,
			Summary: "Take back a message that is still waiting. One the turn has read is refused with 409.",
			Reply:   Steer{},
		},
	}
}

// steerRow is a message sent while a turn worked, as it is kept.
type steerRow struct {
	Steer
	body      SendBody
	requestID string
}

const steerColumns = "id, turn_id, chat_id, how, status, body, request_id, message_id, next_turn_id, created_at"

func scanSteer(sc interface{ Scan(...any) error }) (steerRow, error) {
	var w steerRow
	var body, created string
	err := sc.Scan(&w.ID, &w.TurnID, &w.ChatID, &w.How, &w.Status, &body, &w.requestID, &w.MessageID, &w.NextTurnID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return w, errNoTurn
	}
	if err != nil {
		return w, err
	}
	if err := json.Unmarshal([]byte(body), &w.body); err != nil {
		return w, fmt.Errorf("the message %s does not read: %w", w.ID, err)
	}
	var words []string
	for _, b := range w.body.content() {
		switch b.Type {
		case seam.BlockText:
			words = append(words, b.Text)
		case seam.BlockImage, seam.BlockFile:
			w.Files = append(w.Files, b.Name)
		}
	}
	w.Text = strings.Join(words, "\n\n")
	w.Created, err = time.Parse(timeLayout, created)
	return w, err
}

func getSteer(ctx context.Context, s *tenant.Store, turnID, id string) (steerRow, error) {
	return scanSteer(s.DB().QueryRowContext(ctx, "SELECT "+steerColumns+" FROM turn_steers WHERE id = ? AND turn_id = ?", id, turnID))
}

// steersWaiting returns a turn's messages that wait, oldest first: all of
// them, or only those that join.
func steersWaiting(s *tenant.Store, turnID string, joining bool) ([]steerRow, error) {
	q := "SELECT " + steerColumns + " FROM turn_steers WHERE turn_id = ? AND status = 'waiting'"
	if joining {
		q += " AND how = 'join'"
	}
	rows, err := s.DB().Query(q+" ORDER BY seq", turnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []steerRow
	for rows.Next() {
		w, err := scanSteer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// steered says whether a message waits to join the turn. One that cannot be
// read does not hold the turn up.
func (r *Runner) steered(s *tenant.Store, t row) bool {
	var n int
	if err := s.DB().QueryRow("SELECT count(*) FROM turn_steers WHERE turn_id = ? AND status = 'waiting' AND how = 'join'", t.ID).Scan(&n); err != nil {
		r.logf("turns: %s turn %s: reading whether the person sent a message meanwhile: %v", t.requestID, t.ID, err)
		return false
	}
	return n > 0
}

// become writes what became of a waiting message. It reports false when it
// no longer waits.
func (w *steerRow) become(s *tenant.Store, status string, messageID int64, next string) (bool, error) {
	res, err := s.DB().Exec("UPDATE turn_steers SET status = ?, message_id = ?, next_turn_id = ? WHERE id = ? AND status = 'waiting'", status, messageID, next, w.ID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if n == 1 {
		w.Status, w.MessageID, w.NextTurnID = status, messageID, next
	}
	return n == 1, err
}

// joinSteers puts the messages that wait to join the turn in the chat
// record, under the last thing the turn wrote, and returns the new last
// message. It is called where a step begins, so what it adds is in the
// next model call.
func (r *Runner) joinSteers(s *tenant.Store, t row, tail int64, say func(string, any)) (int64, error) {
	waiting, err := steersWaiting(s, t.ID, true)
	if err != nil {
		return tail, err
	}
	for _, w := range waiting {
		// Claimed first, so a message the person takes back at this moment
		// is either theirs again or the turn's, and never both.
		if ok, err := w.become(s, SteerJoined, 0, ""); err != nil {
			return tail, err
		} else if !ok {
			continue
		}
		msg, err := r.store(s, t, tail, seam.RoleUser, w.body.content(), meta{})
		if err != nil {
			return tail, err
		}
		tail, w.MessageID = msg.ID, msg.ID
		if _, err := s.DB().Exec("UPDATE turn_steers SET message_id = ? WHERE id = ?", msg.ID, w.ID); err != nil {
			return tail, err
		}
		say(EventMessage, msg)
		say(EventSteer, w.Steer)
	}
	return tail, nil
}

// heldFor says a planned call is to be held back because a message waits:
// one that changes something, and that the person did not themselves
// approve on its card.
func (p planned) heldFor() bool {
	return p.verdict == approval.VerdictRun && p.row != "" && !p.answered
}

// held is what the model reads of such a call.
func (r *Runner) held(c tools.Call) tools.Result { return r.o.Tools.Decline(c, textHeld) }

// afterSteers settles the messages a turn left waiting when it ended.
//
//   - The turn ended by itself, or failed: they are answered in a turn of
//     their own.
//   - The person stopped it: a message that was to join is put in the chat
//     and not answered, because they said stop after it. One that asked for
//     the stop, or to wait for the end, is answered.
//
// Of several, the last is the new turn's message and those before it are
// put in the chat above it, so one reply answers them all. started says a
// new turn waits in the chat's queue.
func (r *Runner) afterSteers(s *tenant.Store, t row, status string) (started bool) {
	broke := func(err error) bool {
		r.logf("turns: %s turn %s: sending on a message it left waiting: %v", t.requestID, t.ID, err)
		return started
	}
	waiting, err := steersWaiting(s, t.ID, false)
	if err != nil {
		return broke(err)
	}
	answer := status != StatusStopped
	for _, w := range waiting {
		answer = answer || w.How != SteerJoin
	}
	for i, w := range waiting {
		if answer && i == len(waiting)-1 {
			next, err := enqueueAs(context.Background(), s, t.ChatID, w.requestID, api.ActorPerson, w.body, r.o.Config.QueueMax+1, "", sentByPerson)
			if err != nil {
				return broke(err)
			}
			started = true
			if _, err := w.become(s, SteerSent, 0, next.ID); err != nil {
				return broke(err)
			}
			r.tellSteer(s, t, w)
			break
		}
		if ok, err := w.become(s, SteerLeft, 0, ""); err != nil {
			return broke(err)
		} else if !ok {
			continue
		}
		path, err := chat.Path(s, t.ChatID)
		if err != nil {
			return broke(err)
		}
		var parent int64
		if len(path) > 0 {
			parent = path[len(path)-1].ID
		}
		msg, err := r.store(s, t, parent, seam.RoleUser, w.body.content(), meta{})
		if err != nil {
			return broke(err)
		}
		if _, err := s.DB().Exec("UPDATE turn_steers SET message_id = ? WHERE id = ?", msg.ID, w.ID); err != nil {
			return broke(err)
		}
		w.MessageID = msg.ID
		if err := emitOne(s, t.ID, EventMessage, msg); err != nil {
			return broke(err)
		}
		r.tellSteer(s, t, w)
	}
	return started
}

// tellSteer sends what became of a message to the turn's readers.
func (r *Runner) tellSteer(s *tenant.Store, t row, w steerRow) {
	if err := emitOne(s, t.ID, EventSteer, w.Steer); err != nil && !errors.Is(err, errNoTurn) {
		r.logf("turns: %s turn %s: telling what became of a message: %v", t.requestID, t.ID, err)
	}
	r.wake(s.TenantID() + "/" + t.ID)
}

// recoverSteers settles what turns that ended left waiting when the server
// stopped between the two, and returns the chats with a new turn.
func (r *Runner) recoverSteers(s *tenant.Store) (chats []string, err error) {
	// One that was claimed and never written waits again.
	if _, err := s.DB().Exec("UPDATE turn_steers SET status = 'waiting' WHERE status IN ('joined', 'left') AND message_id = 0"); err != nil {
		return nil, err
	}
	rows, err := s.DB().Query("SELECT DISTINCT w.chat_id, w.turn_id FROM turn_steers w JOIN turns t ON t.id = w.turn_id WHERE w.status = 'waiting' AND t.status NOT IN ('queued', 'running')")
	if err != nil {
		return nil, err
	}
	var left [][2]string
	for rows.Next() {
		var x [2]string
		if err := rows.Scan(&x[0], &x[1]); err != nil {
			rows.Close()
			return nil, err
		}
		left = append(left, x)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, x := range left {
		t, err := getTurn(context.Background(), s, x[0], x[1])
		if err != nil {
			return chats, err
		}
		if r.afterSteers(s, t, t.Status) {
			chats = append(chats, x[0])
		}
	}
	return chats, nil
}

// steersIn returns the messages that joined a chat's turns or were left in
// it, as message ids: the person's own words beside the first message of
// each turn they sent.
func steersIn(ctx context.Context, s *tenant.Store, where string, args ...any) ([]int64, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT message_id FROM turn_steers WHERE message_id > 0 AND "+where+" ORDER BY seq", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// steer is the route that sends a message while a turn works.
func (r *Runner) steer(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx := req.Context()
	chatID := req.PathValue("id")
	t, err := getTurn(ctx, c.Store, chatID, req.PathValue("turn"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body SteerBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	send := SendBody{Text: body.Text, Blocks: body.Blocks}
	if err := checkSend(c.Store, chatID, &send); err != nil {
		r.answer(w, req, c, err)
		return
	}
	how := body.How
	if how == "" {
		how = r.setting(ctx, c.Store, KeySteer)
	}
	switch how {
	case SteerJoin, SteerAfter, SteerStop:
	default:
		if body.How != "" {
			refused(w, req, "how is join, after or stop")
			return
		}
		how = SteerJoin
	}
	if how == SteerJoin && (len(send.Blocks) > 0 || r.sentByCode(ctx, c.Store, chatID)) {
		// The turn chose its model for the images it began with, and a chat
		// worked by code reads its steps as code wrote them.
		how = SteerAfter
	}
	x, err := r.keepSteer(ctx, c.Store, t, c.RequestID, how, send)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	if x.Status == SteerWaiting && how == SteerStop {
		x, err = r.stopFor(ctx, c.Store, x)
		if err != nil {
			r.answer(w, req, c, err)
			return
		}
	}
	api.WriteJSON(w, http.StatusCreated, x.Steer)
}

// sentByCode says a chat is one research or a wiki job works in.
func (r *Runner) sentByCode(ctx context.Context, s *tenant.Store, chatID string) bool {
	return (r.o.ResearchChat != nil && r.o.ResearchChat(ctx, s, chatID)) || (r.o.SkipMemory != nil && r.o.SkipMemory(ctx, s, chatID))
}

// keepSteer writes the message as one that waits for its turn, if the turn
// has not ended, and otherwise sends it as a turn of its own.
func (r *Runner) keepSteer(ctx context.Context, s *tenant.Store, t row, requestID, how string, send SendBody) (steerRow, error) {
	id, err := newID()
	if err != nil {
		return steerRow{}, err
	}
	raw, err := json.Marshal(send)
	if err != nil {
		return steerRow{}, err
	}
	took := false
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM turn_steers WHERE turn_id = ? AND status = 'waiting'", t.ID).Scan(&n); err != nil {
			return err
		}
		if n >= max(r.o.Config.QueueMax, 1) {
			return errQueueFull
		}
		// With the turn's own status in the one statement, a message is
		// never kept for a turn that has already settled what it left.
		res, err := tx.Exec(`INSERT INTO turn_steers(id, turn_id, chat_id, how, status, body, request_id, created_at)
			SELECT ?, id, chat_id, ?, 'waiting', ?, ?, ? FROM turns WHERE id = ? AND status IN ('queued', 'running')`,
			id, how, string(raw), requestID, stamp(), t.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		took = true
		x, err := scanSteer(tx.QueryRow("SELECT "+steerColumns+" FROM turn_steers WHERE id = ?", id))
		if err != nil {
			return err
		}
		_, err = emit(tx, t.ID, EventSteer, x.Steer)
		return err
	})
	if err != nil {
		return steerRow{}, err
	}
	if took {
		r.wake(s.TenantID() + "/" + t.ID) // the readers, and a step that waits for an answer
		return getSteer(ctx, s, t.ID, id)
	}
	next, err := enqueueAs(ctx, s, t.ChatID, requestID, api.ActorPerson, send, r.o.Config.QueueMax, "", sentByPerson)
	if err != nil {
		return steerRow{}, err
	}
	r.kick(s.TenantID(), t.ChatID)
	x := steerRow{Steer: Steer{ID: id, TurnID: t.ID, ChatID: t.ChatID, Text: send.Text, How: how, Status: SteerSent, NextTurnID: next.ID, Created: time.Now().UTC()}}
	return x, nil
}

// stopFor stops the turn a message waits for, and returns the message as
// it then stands.
func (r *Runner) stopFor(ctx context.Context, s *tenant.Store, x steerRow) (steerRow, error) {
	if _, err := r.stopTurn(ctx, s, x.ChatID, x.TurnID); err != nil {
		return x, err
	}
	return getSteer(ctx, s, x.TurnID, x.ID)
}

// waitingSteer reads the message a route names, and answers for one that
// is not there or no longer waits.
func (r *Runner) waitingSteer(w http.ResponseWriter, req *http.Request, c api.Call) (row, steerRow, bool) {
	t, err := getTurn(req.Context(), c.Store, req.PathValue("id"), req.PathValue("turn"))
	var x steerRow
	if err == nil {
		x, err = getSteer(req.Context(), c.Store, t.ID, req.PathValue("steer"))
	}
	if err != nil {
		r.answer(w, req, c, err)
		return t, x, false
	}
	if x.Status != SteerWaiting {
		r.steerGone(w, req)
		return t, x, false
	}
	return t, x, true
}

func (r *Runner) steerGone(w http.ResponseWriter, req *http.Request) {
	api.Error(w, req, http.StatusConflict, "not_waiting", "this message is no longer waiting")
}

func (r *Runner) steerNow(w http.ResponseWriter, req *http.Request, c api.Call) {
	_, x, ok := r.waitingSteer(w, req, c)
	if !ok {
		return
	}
	res, err := c.Store.DB().ExecContext(req.Context(), "UPDATE turn_steers SET how = 'stop' WHERE id = ? AND status = 'waiting'", x.ID)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		r.steerGone(w, req)
		return
	}
	x, err = r.stopFor(req.Context(), c.Store, x)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, x.Steer)
}

func (r *Runner) unsteer(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, x, ok := r.waitingSteer(w, req, c)
	if !ok {
		return
	}
	took, err := x.become(c.Store, SteerRemoved, 0, "")
	switch {
	case err != nil:
		r.answer(w, req, c, err)
		return
	case !took:
		r.steerGone(w, req)
		return
	}
	r.tellSteer(c.Store, t, x)
	api.WriteJSON(w, http.StatusOK, x.Steer)
}
