package browser

import (
	"errors"
	"net/http"

	"github.com/jonathanmkosar/keystone/internal/api"
)

// The routes of the person's saved cards (decision 1022), in Settings,
// General, Browser use, Saved cards. Each is a person's own, through the
// call's store, and none gives a card's number or security code back: a
// card is listed by its label. The API's log line and audit entry hold the
// method, the path and the status, never a body; saving and removing write
// one audit entry each, naming the card by its label alone.

// CardsReply is the person's saved cards.
type CardsReply struct {
	Cards []Card `json:"cards"`
}

func cardRoutes() []api.Route {
	return []api.Route{
		{Method: "GET", Path: api.Prefix + "browser/cards", Handle: listCards, Reply: CardsReply{},
			Summary: "The person's saved cards (decision 1022), each by its nickname, brand, last four digits and expiry. No route gives a number or a security code back."},
		{Method: "POST", Path: api.Prefix + "browser/cards", Handle: addCard, Body: CardBody{}, Reply: Card{},
			Summary: "Saves a card in the person's vault, sealed (decision 1022). Keystone types it only into a site's card form, after the person approves that one payment in the chat."},
		{Method: "DELETE", Path: api.Prefix + "browser/cards/{card}", Handle: deleteCard, Reply: CardsReply{},
			Summary: "Removes a saved card from the person's vault (decision 1022)."},
	}
}

func listCards(w http.ResponseWriter, r *http.Request, c api.Call) {
	cards, err := Cards(c.Store)
	if err != nil {
		api.Error(w, r, http.StatusInternalServerError, "failed", err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, CardsReply{Cards: cards})
}

func addCard(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b CardBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	x, err := SaveCard(r.Context(), c.Store, b)
	b = CardBody{}
	if err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, x)
}

func deleteCard(w http.ResponseWriter, r *http.Request, c api.Call) {
	id := r.PathValue("card")
	if !cardIDShape.MatchString(id) {
		api.Error(w, r, http.StatusNotFound, "not_found", ErrNoCard.Error())
		return
	}
	err := RemoveCard(r.Context(), c.Store, id)
	switch {
	case errors.Is(err, ErrNoCard):
		api.Error(w, r, http.StatusNotFound, "not_found", err.Error())
		return
	case err != nil:
		api.Error(w, r, http.StatusInternalServerError, "failed", err.Error())
		return
	}
	listCards(w, r, c)
}
