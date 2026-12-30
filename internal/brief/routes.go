package brief

import (
	"errors"
	"net/http"
	"time"

	"keystone/internal/api"
	"keystone/internal/state"
)

// Reply answers GET brief.
type Reply struct {
	// Today is the day on the person's own clock.
	Today string `json:"today"`
	// Brief is the day's that was asked for. Absent when none was written.
	Brief *Brief `json:"brief,omitempty"`
	// Days are the days that have one, the newest first.
	Days []string `json:"days"`
	// On is the person's brief.on, and Time their brief.time, HH:MM.
	On   bool   `json:"on"`
	Time string `json:"time"`
}

// TapBody is what POST brief/tap takes.
type TapBody struct {
	Day  string `json:"day"`
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
	// Tap is done, dismissed or stopped, or empty to take it back.
	Tap string `json:"tap"`
}

// StoppedReply answers GET brief/stopped.
type StoppedReply struct {
	Stopped []Stopped `json:"stopped"`
}

// StateReply answers GET state.
type StateReply struct {
	Today string `json:"today"`
	// Open are the open goals and promises, by day, those with none last.
	Open []state.Item `json:"open"`
	// Closed are the newest that were done or dropped.
	Closed []state.Item `json:"closed"`
}

// NewItem is what POST state takes.
type NewItem struct {
	// Kind is goal or promise.
	Kind  string `json:"kind"`
	Words string `json:"words"`
	Who   string `json:"who,omitempty"`
	// Owes is me when the person owes a promise, and them when it is owed to
	// them.
	Owes string `json:"owes,omitempty"`
	// Due is the day, YYYY-MM-DD.
	Due string `json:"due,omitempty"`
}

const (
	mostDays   = 60
	mostOpen   = 1000
	mostClosed = 50
)

// Routes returns the brief's routes and those of the list behind it.
func (k *Keeper) Routes() []api.Route {
	const base, list = api.Prefix + "brief", api.Prefix + "state"
	return []api.Route{
		{Method: "GET", Path: base, Handle: k.read, Reply: Reply{},
			Query:   []api.Param{{Name: "day", Description: "YYYY-MM-DD. Empty is today."}},
			Summary: "The signed-in person's morning brief for a day: today and tomorrow on their calendar, what is overdue or due, what waits for their word, and what went wrong. Written by code, with no model."},
		{Method: "POST", Path: base, Handle: k.writeNow, Reply: Reply{},
			Summary: "Writes today's brief now, or writes it again. What was pressed on a line stays. No notice is sent."},
		{Method: "POST", Path: base + "/tap", Handle: k.tap, Body: TapBody{}, Reply: Reply{},
			Summary: "Marks a line done, dismissed or stopped, or takes that back with an empty tap. Done closes the goal or promise behind it. Stopped keeps it out of later briefs. Answers with the day's brief."},
		{Method: "GET", Path: base + "/stopped", Handle: k.stopped, Reply: StoppedReply{},
			Summary: "What the person asked not to be told of again."},
		{Method: "DELETE", Path: base + "/stopped/{about}/{ref}", Handle: k.resume,
			Summary: "Lets something stopped be in the brief again. Answers 204."},
		{Method: "GET", Path: list, Handle: k.state, Reply: StateReply{},
			Summary: "What Keystone thinks the person is working toward, and what was promised by them or to them, with where each came from and whether they have confirmed it."},
		{Method: "POST", Path: list, Handle: k.add, Body: NewItem{}, Reply: state.Item{},
			Summary: "Adds a goal or a promise (201)."},
		{Method: "PATCH", Path: list + "/{item}", Handle: k.change, Body: state.Change{}, Reply: state.Item{},
			Summary: "Corrects a goal or promise, confirms it, or marks it done, dropped or open. One that is dropped stays on record, so it is not raised again."},
	}
}

func (k *Keeper) answer(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, state.ErrNotFound), errors.Is(err, errNoBrief):
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, state.ErrInvalid):
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
	default:
		k.logf("%s brief for tenant %s: %v", c.RequestID, c.Store.TenantID(), err)
		api.Error(w, r, http.StatusInternalServerError, "failed", "the call failed")
	}
}

func (k *Keeper) reply(w http.ResponseWriter, r *http.Request, c api.Call, p Person, d string) {
	out := Reply{Today: k.o.Now().In(p.Zone).Format(day), On: p.On, Time: p.at(k.o.Now().In(p.Zone)).Format("15:04")}
	if d == "" {
		d = out.Today
	}
	b, ok, err := Read(r.Context(), c.Store, d)
	if err == nil {
		out.Days, err = Days(r.Context(), c.Store, mostDays)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	if ok {
		out.Brief = &b
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) read(w http.ResponseWriter, r *http.Request, c api.Call) {
	d := r.URL.Query().Get("day")
	if _, err := time.Parse(day, d); d != "" && err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", "day is a day, YYYY-MM-DD")
		return
	}
	p, err := ReadPerson(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, d)
}

func (k *Keeper) writeNow(w http.ResponseWriter, r *http.Request, c api.Call) {
	p, err := ReadPerson(r.Context(), c.Store)
	if err == nil {
		_, err = k.Write(r.Context(), c.Store, p)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, "")
}

func (k *Keeper) tap(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in TapBody
	if !api.ReadJSON(w, r, &in) {
		return
	}
	switch in.Tap {
	case TapDone, TapDismissed, TapStopped, TapUndo:
	default:
		api.Error(w, r, http.StatusBadRequest, "invalid", "tap is done, dismissed, stopped or empty")
		return
	}
	p, err := ReadPerson(r.Context(), c.Store)
	if err == nil {
		err = Tap(r.Context(), c.Store, in.Day, in.Kind, in.Ref, in.Tap, k.o.Now())
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	k.reply(w, r, c, p, in.Day)
}

func (k *Keeper) stopped(w http.ResponseWriter, r *http.Request, c api.Call) {
	list, err := StoppedList(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, StoppedReply{Stopped: list})
}

func (k *Keeper) resume(w http.ResponseWriter, r *http.Request, c api.Call) {
	if err := Resume(r.Context(), c.Store, r.PathValue("about"), r.PathValue("ref")); err != nil {
		k.answer(w, r, c, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (k *Keeper) state(w http.ResponseWriter, r *http.Request, c api.Call) {
	p, err := ReadPerson(r.Context(), c.Store)
	out := StateReply{Today: k.o.Now().In(p.Zone).Format(day)}
	if err == nil {
		out.Open, err = state.List(r.Context(), c.Store, true, mostOpen)
	}
	if err == nil {
		out.Closed, err = state.List(r.Context(), c.Store, false, mostClosed)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (k *Keeper) add(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in NewItem
	if !api.ReadJSON(w, r, &in) {
		return
	}
	it, _, err := state.Add(r.Context(), c.Store, state.New{Kind: in.Kind, Words: in.Words, Who: in.Who, Owes: in.Owes, Due: in.Due,
		Source: state.FromHand, Stated: true, Confirmed: true}, k.o.Now())
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, it)
}

func (k *Keeper) change(w http.ResponseWriter, r *http.Request, c api.Call) {
	var in state.Change
	if !api.ReadJSON(w, r, &in) {
		return
	}
	it, err := state.Update(r.Context(), c.Store, r.PathValue("item"), in, k.o.Now())
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, it)
}
