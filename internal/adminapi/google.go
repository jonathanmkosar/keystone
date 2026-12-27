package adminapi

import (
	"errors"
	"net/http"

	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/googleclient"
)

// The Google client everyone signs in with (decision 1106), under
// /api/v1/admin/google.

// GoogleBody sets the install's Google client.
type GoogleBody struct {
	ID string `json:"id"`
	// Secret is stored in the install vault and never returned. Left out,
	// the one stored for the same id stays.
	Secret string `json:"secret,omitempty"`
	// Return is the address Google sends a browser back to, as registered
	// on the client. Empty means the address of the page Connect Google was
	// pressed on.
	Return string `json:"return,omitempty"`
}

// GoogleRoutes returns the routes of the install's Google client.
func GoogleRoutes(o Options) []api.Route {
	const path = api.AdminPrefix + "google"
	h := handlers{o}
	return []api.Route{
		{Method: "GET", Path: path, Admin: true, Handle: h.google, Reply: adminview.GoogleClient{},
			Summary: "The Google client everyone on the install signs in with: its id, whether its secret is stored (never the secret), and the return address."},
		{Method: "PUT", Path: path, Admin: true, Handle: h.setGoogle, Body: GoogleBody{}, Reply: adminview.GoogleClient{},
			Summary: "Set the Google client everyone signs in with. The secret goes to the install vault and is never shown again; left out, the one stored for the same id stays. 400 bad_client says what is not right."},
		{Method: "DELETE", Path: path, Admin: true, Handle: h.removeGoogle, Reply: adminview.GoogleClient{},
			Summary: "Forget the Google client. Sign-ins made with it stop working until one is set again."},
	}
}

func (h handlers) answerGoogle(w http.ResponseWriter, r *http.Request, c api.Call, got adminview.GoogleClient, err error) {
	switch {
	case err == nil:
		api.WriteJSON(w, http.StatusOK, got)
	case errors.Is(err, adminview.ErrNotAdmin):
		api.Error(w, r, http.StatusUnauthorized, "no_session", "sign in first")
	case errors.Is(err, googleclient.ErrID), errors.Is(err, googleclient.ErrSecret), errors.Is(err, googleclient.ErrReturn):
		api.Error(w, r, http.StatusBadRequest, "bad_client", err.Error())
	default:
		h.o.Log.Printf("%s the Google client failed: %v", c.RequestID, err)
		api.Error(w, r, http.StatusInternalServerError, "failed", "the Google client could not be read or kept")
	}
}

func (h handlers) google(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	got, err := h.o.View.Google(r.Context(), asker(r, c))
	h.answerGoogle(w, r, c, got, err)
}

func (h handlers) setGoogle(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	var b GoogleBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	got, err := h.o.View.SetGoogle(r.Context(), asker(r, c), googleclient.Client{ID: b.ID, Secret: b.Secret, Return: b.Return})
	h.answerGoogle(w, r, c, got, err)
}

func (h handlers) removeGoogle(w http.ResponseWriter, r *http.Request, c api.Call) {
	if !signedIn(w, r, c) {
		return
	}
	got, err := h.o.View.RemoveGoogle(r.Context(), asker(r, c))
	h.answerGoogle(w, r, c, got, err)
}
