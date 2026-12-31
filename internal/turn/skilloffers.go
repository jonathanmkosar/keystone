package turn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"keystone/internal/api"
	"keystone/internal/chat"
	"keystone/internal/knowledge/memory"
	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/skills"
	"keystone/internal/tenant"
)

// A job the person asks for again is offered to them as a skill (P26-03,
// decision 1128). internal/skills/offers.go has what is alike and what is
// kept; here are the round that looks, and what a yes does.

// The settings of it.
const (
	KeySkillOffers       = "agents.skill_offers"
	KeySkillOffersTimes  = "agents.skill_offers_times"
	KeySkillOffersWithin = "agents.skill_offers_within"
	KeySkillOffersPrompt = "agents.skill_offers_prompt"
)

const (
	offersProblem = "skill_offers"
	offersNew     = 48 * time.Hour // a turn older than this is no longer looked at, only compared with
	offersRest    = 10 * time.Minute
	offersARound  = 3   // model calls in one round for a person
	offersTurns   = 400 // turns read back
	offersAlike   = 6   // earlier times one call is given
	offersAfter   = 3   // messages after a request that go with it
)

// offerRound looks at what the person asked for lately, and offers a skill
// for a job they asked for before.
func (r *Runner) offerRound(ctx context.Context, s *tenant.Store, now time.Time) error {
	if r.setting(ctx, s, KeySkillOffers) != "true" || r.Busy() {
		return nil
	}
	fresh, err := r.unlooked(ctx, s, now)
	if err != nil || len(fresh) == 0 {
		return err
	}
	within, err := time.ParseDuration(r.setting(ctx, s, KeySkillOffersWithin))
	if err != nil {
		return fmt.Errorf("%s: %w", KeySkillOffersWithin, err)
	}
	all, err := r.jobsAsked(ctx, s, now.Add(-within), now.Add(-offersRest))
	if err != nil {
		return err
	}
	calls := 0
	for _, id := range fresh {
		if r.Busy() || ctx.Err() != nil || calls == offersARound {
			return ctx.Err()
		}
		at := slices.IndexFunc(all, func(a skills.Asked) bool { return a.TurnID == id.TurnID })
		if at < 0 || !skills.IsJob(all[at]) {
			if err := skills.NoteLooked(ctx, s, id, skills.Draft{}, nil); err != nil {
				return err
			}
			continue
		}
		asked := []skills.Asked{all[at]}
		for _, b := range all[at+1:] { // newest first, so these came before it
			if len(asked) <= offersAlike && skills.Alike(all[at], b) {
				asked = append(asked, b)
			}
		}
		var d skills.Draft
		var same []skills.Asked
		if least := max(2, r.number(ctx, s, KeySkillOffersTimes)); len(asked) >= least {
			calls++
			if d, same, err = r.judgeJob(ctx, s, asked, least); err != nil {
				if ctx.Err() == nil {
					r.logf("turns: looking for a job asked for again: %v", err)
				}
				return ctx.Err() // no private model to ask: the next round tries again
			}
		}
		if err := skills.NoteLooked(ctx, s, id, d, same); err != nil {
			return err
		}
	}
	return r.offersWait(ctx, s)
}

// judgeJob asks a private model whether requests are one job, and holds its
// answer to what can be checked. No requests back is no offer.
func (r *Runner) judgeJob(ctx context.Context, s *tenant.Store, asked []skills.Asked, least int) (skills.Draft, []skills.Asked, error) {
	none := func() (skills.Draft, []skills.Asked, error) { return skills.Draft{}, nil, nil }
	fail := func(err error) (skills.Draft, []skills.Asked, error) { return skills.Draft{}, nil, err }
	have, err := skills.List(ctx, s)
	if err != nil {
		return fail(err)
	}
	l, err := skillLimits(ctx, s)
	if err != nil {
		return fail(err)
	}
	if len(have) >= l.Most {
		return none()
	}
	before, err := skills.Offers(ctx, s, "")
	if err != nil {
		return fail(err)
	}
	req, err := skills.OfferRequest(r.setting(ctx, s, KeySkillOffersPrompt), r.number(ctx, s, KeyFixesMaxOutput), asked, have)
	if err != nil {
		return fail(err)
	}
	msg, err := r.askPrivate(ctx, s, "skill offers", req)
	if err != nil {
		return fail(err)
	}
	d, same, err := skills.ReadOffer(seam.Text(msg), asked, least)
	if err != nil || len(same) == 0 {
		return none() // an answer that does not read is not asked for again
	}
	for _, o := range before { // offered once, whatever they said to it
		if slices.ContainsFunc(o.Asked, func(a skills.Asked) bool {
			return slices.ContainsFunc(same, func(b skills.Asked) bool { return a.TurnID == b.TurnID })
		}) {
			return none()
		}
	}
	if d, err = skills.Clean(d, l); err != nil {
		return none()
	}
	if _, err := skills.Named(ctx, s, d.Name); !errors.Is(err, skills.ErrNotFound) {
		if err != nil {
			return fail(err)
		}
		return none()
	}
	return d, same, nil
}

// unlooked are the person's turns of the last days that ended a while ago
// and were not looked at, oldest first.
func (r *Runner) unlooked(ctx context.Context, s *tenant.Store, now time.Time) ([]skills.Asked, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT id, chat_id FROM turns WHERE sent_by = ? AND status = 'done' AND created_at >= ? AND ended_at <= ?
		AND id NOT IN (SELECT turn_id FROM skill_offers) ORDER BY seq LIMIT ?`,
		sentByPerson, now.Add(-offersNew).UTC().Format(timeLayout), now.Add(-offersRest).UTC().Format(timeLayout), offersTurns)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []skills.Asked
	for rows.Next() {
		var a skills.Asked
		if err := rows.Scan(&a.TurnID, &a.ChatID); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// jobsAsked reads what the person asked for between two times, newest first,
// each with the tools used for it. Left out: an incognito chat, one that
// holds sensitive content, since a skill's words go to every model, and a
// turn that was done by a skill already.
func (r *Runner) jobsAsked(ctx context.Context, s *tenant.Store, from, to time.Time) ([]skills.Asked, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT id, chat_id FROM turns WHERE sent_by = ? AND status = 'done' AND created_at >= ? AND ended_at <= ?
		AND id NOT IN (SELECT turn_id FROM skill_loads) ORDER BY seq DESC LIMIT ?`,
		sentByPerson, from.UTC().Format(timeLayout), to.UTC().Format(timeLayout), offersTurns)
	if err != nil {
		return nil, err
	}
	var ids [][2]string
	for rows.Next() {
		var id [2]string
		if err := rows.Scan(&id[0], &id[1]); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	shut := map[string]bool{} // by chat
	var out []skills.Asked
	next := map[string][]string{} // what was asked later in each chat, the nearest first
	for _, id := range ids {
		t, err := getTurn(ctx, s, id[1], id[0])
		if err != nil {
			return nil, err
		}
		closed, known := shut[t.ChatID]
		if !known {
			hidden, err := memory.Incognito(ctx, s, t.ChatID)
			if err != nil {
				return nil, err
			}
			closed = hidden || r.sensitive(ctx, s, t, true)
			shut[t.ChatID] = closed
		}
		if closed || t.UserMessageID == 0 {
			continue
		}
		m, err := chat.GetMessage(s, t.ChatID, t.UserMessageID)
		if err != nil {
			return nil, err
		}
		a := skills.Asked{ChatID: t.ChatID, TurnID: t.ID, Said: typed(m), At: t.Created, After: next[t.ChatID]}
		if a.Said == "" {
			continue
		}
		next[t.ChatID] = append([]string{a.Said}, next[t.ChatID][:min(len(next[t.ChatID]), offersAfter-1)]...)
		if a.Tools, err = toolsUsed(ctx, s, t); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// toolsUsed are the names of the tools a turn called, in order, each once.
func toolsUsed(ctx context.Context, s *tenant.Store, t row) ([]string, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT message_id FROM turn_messages WHERE turn_id = ? ORDER BY message_id", t.ID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		m, err := chat.GetMessage(s, t.ChatID, id)
		if err != nil {
			return nil, err
		}
		for _, b := range m.Blocks {
			if b.Type == seam.BlockToolCall && !slices.Contains(out, b.Name) {
				out = append(out, b.Name)
			}
		}
	}
	return out, nil
}

// offersWait puts one line on what waits for the person while a skill does,
// and takes it off when none does.
func (r *Runner) offersWait(ctx context.Context, s *tenant.Store) error {
	list, err := skills.Offers(ctx, s, skills.OfferWaits)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		_, err = problems.End(ctx, s, offersProblem, time.Now())
		return err
	}
	return problems.Raise(ctx, s, offersProblem, "You asked for a job again. Save it as a skill?", "/skills", time.Now())
}

func (r *Runner) saveOffer(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx, s := req.Context(), c.Store
	o, err := skills.GetOffer(ctx, s, req.PathValue("offer"))
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	var body SkillBody
	if req.ContentLength != 0 && !api.ReadJSON(w, req, &body) {
		return
	}
	d, err := body.draft(skills.Draft{Name: o.Name, When: o.When, Instructions: o.Instructions})
	if err == nil {
		err = r.skillModelNamed(ctx, s, body.Model, "")
	}
	var l skills.Limits
	if err == nil {
		l, err = skillLimits(ctx, s)
	}
	if err == nil { // first, so that a second press finds it answered
		err = skills.AnswerOffer(ctx, s, o.ID, skills.OfferWaits, skills.OfferSaved)
	}
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	k, err := skills.Add(ctx, s, l, d, skills.ByAgent)
	if err != nil {
		if back := skills.AnswerOffer(context.WithoutCancel(ctx), s, o.ID, skills.OfferSaved, skills.OfferWaits); back != nil {
			r.logf("turns: %s: a skill that was not saved could not be offered again: %v", c.RequestID, back)
		}
		r.skillAnswer(w, req, c, err)
		return
	}
	if body.Model != nil {
		if k, err = skills.SetModel(ctx, s, k.ID, *body.Model); err != nil {
			r.skillAnswer(w, req, c, err)
			return
		}
	}
	if err := r.offersWait(ctx, s); err != nil {
		r.logf("turns: %s: %v", c.RequestID, err)
	}
	api.WriteJSON(w, http.StatusOK, k)
}

func (r *Runner) declineOffer(w http.ResponseWriter, req *http.Request, c api.Call) {
	o, err := skills.GetOffer(req.Context(), c.Store, req.PathValue("offer"))
	if err == nil {
		err = skills.AnswerOffer(req.Context(), c.Store, o.ID, skills.OfferWaits, skills.OfferDeclined)
	}
	if err == nil {
		err = r.offersWait(req.Context(), c.Store)
	}
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, DeletedReply{Deleted: true})
}
