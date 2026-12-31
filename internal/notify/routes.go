package notify

import (
	"errors"
	"net/http"

	"keystone/internal/api"
)

// The routes the app adds its phone with, says where it is, and sends a
// test notice with. Each reaches the signed-in person's own devices alone.

// DevicesReply answers GET /api/v1/me/devices.
type DevicesReply struct {
	// Devices are the person's phones, the newest first.
	Devices []Device `json:"devices"`
	// Ready says the install has its APNs key, so a notice can be sent.
	Ready bool `json:"ready"`
	// On is the person's notify.on.
	On bool `json:"on"`
}

// DeviceReply answers a registration.
type DeviceReply struct {
	Device Device `json:"device"`
	// Ready says the install has its APNs key.
	Ready bool `json:"ready"`
}

// TestReply answers POST /api/v1/me/devices/{id}/test.
type TestReply struct {
	Outcome Outcome `json:"outcome"`
}

// Routes returns the device routes.
func Routes(n *Notifier) []api.Route {
	const base = api.Prefix + "me/devices"
	one := base + "/{id}"
	return []api.Route{
		{
			Method: "GET", Path: base, Handle: n.list,
			Summary: "The signed-in person's phones that take notices, each with its last six token digits, the address it was added from, whether the app is open and on which chat, and how its last notice went; whether the install has its APNs key; and the person's notify.on.",
			Reply:   DevicesReply{},
		},
		{
			Method: "POST", Path: base, Handle: n.register,
			Summary: "The Keystone app adds its phone, or refreshes its token: the device token Apple gave it in hex, ios, the push service it was built for (production or development), its bundle id, and a name. The same token, or replaces naming the row it takes the place of, refreshes that row (200); otherwise a row is added (201). The address the call came to is kept with it.",
			Body:    Registration{},
			Reply:   DeviceReply{},
		},
		{
			Method: "DELETE", Path: one, Handle: n.remove,
			Summary: "Takes one of the person's phones away: it takes no more notices. Answers 204.",
		},
		{
			Method: "PUT", Path: one + "/state", Handle: n.state,
			Summary: "The Keystone app says it came to the front (open true, with the chat on screen, if any), again every minute while it stays there, and that it went to the background (open false). A chat open on a phone sends no notice; the word holds for notify.open_for. Answers 204.",
			Body:    State{},
		},
		{
			Method: "POST", Path: one + "/test", Handle: n.test,
			Summary: "Sends one test notice to one of the person's phones now, whatever their rules, and answers with how Apple's push service took it. 409 not_ready when the install has no APNs key yet.",
			Reply:   TestReply{},
		},
	}
}

func (n *Notifier) failed(w http.ResponseWriter, r *http.Request, c api.Call, what string, err error) {
	if errors.Is(err, ErrNoDevice) {
		api.Error(w, r, http.StatusNotFound, "not_found", "there is no such device")
		return
	}
	n.logf("%s %s for tenant %s: %v", c.RequestID, what, c.Store.TenantID(), err)
	api.Error(w, r, http.StatusInternalServerError, "failed", what+" failed")
}

func (n *Notifier) list(w http.ResponseWriter, r *http.Request, c api.Call) {
	devices, err := Devices(r.Context(), c.Store, n.now(), n.o.Config.OpenFor)
	if err != nil {
		n.failed(w, r, c, "reading the devices", err)
		return
	}
	p, err := n.personOf(r.Context(), c.Store)
	if err != nil {
		n.failed(w, r, c, "reading the settings", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, DevicesReply{Devices: devices, Ready: HasKey(n.o.Install), On: p.on})
}

func (n *Notifier) register(w http.ResponseWriter, r *http.Request, c api.Call) {
	var g Registration
	if !api.ReadJSON(w, r, &g) {
		return
	}
	if err := g.Check(); err != nil {
		api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
		return
	}
	g.session = c.Session.ID
	d, created, err := Register(r.Context(), c.Store, g, r.Host, n.now(), n.o.Config.OpenFor)
	if err != nil {
		n.failed(w, r, c, "adding the device", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	api.WriteJSON(w, status, DeviceReply{Device: d, Ready: HasKey(n.o.Install)})
}

func (n *Notifier) remove(w http.ResponseWriter, r *http.Request, c api.Call) {
	if err := RemoveDevice(r.Context(), c.Store, r.PathValue("id")); err != nil {
		n.failed(w, r, c, "removing the device", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (n *Notifier) state(w http.ResponseWriter, r *http.Request, c api.Call) {
	var st State
	if !api.ReadJSON(w, r, &st) {
		return
	}
	if err := SetState(r.Context(), c.Store, r.PathValue("id"), st, n.now()); err != nil {
		if !errors.Is(err, ErrNoDevice) && len(st.ChatID) > 100 {
			api.Error(w, r, http.StatusBadRequest, "invalid", err.Error())
			return
		}
		n.failed(w, r, c, "keeping the app's state", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (n *Notifier) test(w http.ResponseWriter, r *http.Request, c api.Call) {
	out, err := n.Test(r.Context(), c.Store, r.PathValue("id"), c.RequestID)
	switch {
	case errors.Is(err, ErrNotReady):
		api.Error(w, r, http.StatusConflict, "not_ready", err.Error())
		return
	case err != nil:
		n.failed(w, r, c, "sending the test notice", err)
		return
	}
	api.WriteJSON(w, http.StatusOK, TestReply{Outcome: out})
}
