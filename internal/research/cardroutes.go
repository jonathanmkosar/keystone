package research

import (
	"net/http"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/chat"
)

// The card's routes (P8-07): its answers, and "Research this instead".
// Routes lists them; card.go is the work.

func (r *Runner) openCard(w http.ResponseWriter, req *http.Request, c api.Call) {
	id := req.PathValue("id")
	if _, err := chat.Get(c.Store, id); err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body CardsBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	j, made, err := r.OpenCard(req.Context(), c.Store, id, c.RequestID, api.ActorPerson, body)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	status := http.StatusOK
	if made {
		status = http.StatusCreated
	}
	api.WriteJSON(w, status, j)
}

func (r *Runner) startCard(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body CardStartBody
	if req.ContentLength != 0 && !api.ReadJSON(w, req, &body) {
		return
	}
	j, err := r.StartCard(req.Context(), c.Store, req.PathValue("id"), req.PathValue("research"), body)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, j)
}

func (r *Runner) answerCard(w http.ResponseWriter, req *http.Request, c api.Call) {
	reply, err := r.AnswerCard(req.Context(), c.Store, req.PathValue("id"), req.PathValue("research"), c.RequestID, api.ActorPerson)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, reply)
}
