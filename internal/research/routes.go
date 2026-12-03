package research

import (
	"errors"
	"net/http"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// Routes returns the research routes, served by r. The progress view reads
// one task about once a second while it is under way: there is no stream,
// since a task's steps stream on their own turns.
func Routes(r *Runner) []api.Route {
	const all = api.Prefix + "chats/{id}/research"
	const one = all + "/{research}"
	return []api.Route{
		{
			Method: "GET", Path: api.Prefix + "research", Handle: r.terms,
			Summary: "What a research task started now would run with: the person's budget for one, how many parts and sources it aims for, how long the report is asked to be, and how many of their tasks are under way.",
			Reply:   Terms{},
		},
		{
			Method: "GET", Path: all, Handle: r.list,
			Summary: "The research tasks started from this chat, or working in it, oldest first, each with its plan, its parts, the sources they have read and what it has spent.",
			Reply:   ListReply{},
		},
		{
			Method: "POST", Path: all, Handle: r.start,
			Summary: "Start a research task from this chat. It plans the question as parts, sends a sub-agent to search and read for each, and writes one report with numbered citations to the sources they read, saved as a Markdown artifact in this chat with a note that summarises it. It goes on without a client, within its own budget.",
			Body:    StartBody{}, Reply: Research{},
		},
		{
			Method: "GET", Path: one, Handle: r.get,
			Summary: "One research task: where it is, its plan, its parts, the sources read, what it has spent, and its report's artifact once it is written.",
			Reply:   Research{},
		},
		{
			Method: "POST", Path: one + "/stop", Handle: r.stop,
			Summary: "Stop a research task. The step under way and its parts are stopped, what they did is kept in their chats, and the chat it was started from is told. It takes no body. Stopping one that has ended changes nothing.",
			Reply:   Research{},
		},
		{
			Method: "POST", Path: one + "/budget", Handle: r.answerBudget,
			Summary: "Answer a research task that waits at its budget. add raises the budget by agents.research_budget_add_usd and its calls go on; finish refuses them, so the task goes on with a smaller model or writes its report from what it has, and does not ask again. Refused when the task is not asking.",
			Body:    BudgetAnswerBody{}, Reply: Research{},
		},
		// P8-07: the card's answers, and "Research this instead" (card.go).
		{
			Method: "POST", Path: all + "/cards", Handle: r.openCard,
			Summary: "Research this instead: the card for a reply research was offered below. A task is made for it whose plan is made at once, and nothing more starts until the card is answered. The same card is given again for the same turn.",
			Body:    CardsBody{}, Reply: Research{},
		},
		{
			Method: "POST", Path: one + "/start", Handle: r.startCard,
			Summary: "Start research from its card, with the plan as it was made, or with the parts given (Edit plan). Refused until the plan is made, and once the card has its answer.",
			Body:    CardStartBody{}, Reply: Research{},
		},
		{
			Method: "POST", Path: one + "/answer", Handle: r.answerCard,
			Summary: "Just answer: the card's task ends unstarted, with no note. When the card stood in place of the reply, the message is answered as an ordinary turn, a branch beside the card, which the reply names so a screen can follow it.",
			Reply:   AnswerReply{},
		},
	}
}

// answer writes the error a research function gave as the API's error body.
func (r *Runner) answer(w http.ResponseWriter, req *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, chat.ErrNotFound), errors.Is(err, errNoResearch):
		api.Error(w, req, http.StatusNotFound, "not_found", "there is no such chat or research task")
	case errors.Is(err, errInvalid):
		api.Error(w, req, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, errTooMany):
		api.Error(w, req, http.StatusTooManyRequests, "too_many_research", err.Error())
	case errors.Is(err, errAnswered): // P8-07 (card.go)
		api.Error(w, req, http.StatusConflict, "answered", err.Error())
	case errors.Is(err, errNotReady):
		api.Error(w, req, http.StatusConflict, "plan_not_ready", err.Error())
	case errors.Is(err, turn.ErrNoTurn):
		api.Error(w, req, http.StatusNotFound, "not_found", "there is no such turn in this chat")
	default:
		r.logf("%s %s %s: %v", c.RequestID, req.Method, req.URL.Path, err)
		api.Error(w, req, http.StatusInternalServerError, "failed", "the call failed")
	}
}

func (r *Runner) terms(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, err := r.Terms(req.Context(), c.Store)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, t)
}

func (r *Runner) list(w http.ResponseWriter, req *http.Request, c api.Call) {
	id := req.PathValue("id")
	if _, err := chat.Get(c.Store, id); err != nil {
		r.answer(w, req, c, err)
		return
	}
	got, err := list(req.Context(), c.Store.DB(), "chat_id = ? OR work_chat_id = ?", id, id)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	reply := ListReply{Research: []Research{}}
	for _, j := range got {
		reply.Research = append(reply.Research, r.show(req.Context(), c.Store, j))
	}
	if reply.Offers, err = turn.ResearchOffersOf(req.Context(), c.Store, id); err != nil { // P8-07 (card.go)
		r.answer(w, req, c, err)
		return
	}
	for i := range reply.Offers { // P8-09: research, or extend for a follow-up on the chat's report (followups.go)
		reply.Offers[i].Kind, _ = turn.VerdictKind(req.Context(), c.Store, reply.Offers[i].VerdictID)
	}
	// P8-08: research the agent proposed, first, so a turn's proposal is
	// found before its verdict's action (propose.go).
	proposed, err := proposalsOf(req.Context(), c.Store, id)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	reply.Offers = append(proposed, reply.Offers...)
	api.WriteJSON(w, http.StatusOK, reply)
}

func (r *Runner) start(w http.ResponseWriter, req *http.Request, c api.Call) {
	id := req.PathValue("id")
	if _, err := chat.Get(c.Store, id); err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body StartBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	j, err := r.Start(req.Context(), c.Store, id, c.RequestID, api.ActorPerson, body)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, j)
}

func (r *Runner) get(w http.ResponseWriter, req *http.Request, c api.Call) {
	j, err := getInChat(req.Context(), c.Store, req.PathValue("id"), req.PathValue("research"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, r.show(req.Context(), c.Store, j))
}

func (r *Runner) stop(w http.ResponseWriter, req *http.Request, c api.Call) {
	j, err := r.Stop(req.Context(), c.Store, req.PathValue("id"), req.PathValue("research"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, j)
}
