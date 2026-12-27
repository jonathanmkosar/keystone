package wikijobs

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"keystone/internal/api"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// Connecting Waymarks in one step (P12-01, decision 1071). Until now a
// person's Waymarks needed an address typed into a setting, three tokens
// stored by command, and the knowledge.adapter setting changed by hand;
// only the jobs had a box. Here the person gives the address and an
// administrator's Waymarks token once, on the Memory screen, and Keystone
// does the rest:
//
//  1. it asks the Waymarks at that address whose the token is, and wants
//     administer in its grant. Nothing is saved before that answers;
//  2. it keeps the address as the person's knowledge.waymarks_address;
//  3. it makes the reader, the intake and, with an embedding model, the
//     embedder, each a principal of its own with the least grant its work
//     needs, and keeps each token in the person's vault (setUpWith: the
//     same step the Scheduled screen's box runs, decisions 1009, 1017 and
//     1018). With jobs set it sets the four wiki jobs up too;
//  4. it opens the store as a chat would and reads the catalog under the
//     reader's own new token;
//  5. only when that answered, it sets the person's knowledge.adapter to
//     waymarks.
//
// The administrator's token is used for this call's requests to that one
// address and nothing else: it is never kept, logged or sent back, and it
// is taken out of every error. No token Waymarks issues is sent back.
//
// Connecting changes nothing in the store the person had: a built-in
// store's pages stay in their database, and are sent across by the move
// (internal/knowledge/crossing).

// ConnectBody is what POST knowledge/waymarks/connect takes.
type ConnectBody struct {
	// Address is where the person's Waymarks is, such as
	// http://127.0.0.1:7878.
	Address string `json:"address"`
	// AdminToken is a Waymarks token whose grant holds administer. It is
	// used for this call only.
	AdminToken string `json:"admin_token"`
	// Jobs says to set the four wiki upkeep jobs up as well, each with its
	// own agent and token. They stay off until switched on.
	Jobs bool `json:"jobs"`
}

// ConnectStore says whether the store answered under Keystone's own reader.
type ConnectStore struct {
	// Answers says the catalog was read under the reader's token.
	Answers bool `json:"answers"`
	// Pages is how many pages the reader can see.
	Pages int `json:"pages"`
	// Problem says why it did not answer, or why it was not asked.
	Problem string `json:"problem,omitempty"`
}

// ConnectReply answers POST knowledge/waymarks/connect.
type ConnectReply struct {
	// Address is the address kept, as Keystone will call it.
	Address string `json:"address"`
	// Roles, Jobs and Search are what the one-step setup did, as
	// SetupReply has them. Jobs is empty when they were not asked for.
	Roles  []SetupJob   `json:"roles"`
	Jobs   []SetupJob   `json:"jobs"`
	Search *SetupSearch `json:"search,omitempty"`
	// Store is the check that Waymarks answers Keystone's reader.
	Store ConnectStore `json:"store"`
	// Adapter is the person's knowledge store after the call, and
	// Switched says this call changed it to Waymarks.
	Adapter  string `json:"adapter"`
	Switched bool   `json:"switched"`
}

// connect is POST knowledge/waymarks/connect.
func (r *Runner) connect(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body ConnectBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	token := strings.TrimSpace(body.AdminToken)
	if token == "" || len(token) > maxAdminToken || strings.ContainsAny(token, " \t\r\n") {
		api.Error(w, req, http.StatusBadRequest, "bad_token", "give one Waymarks token, an administrator's")
		return
	}
	out, err := r.Connect(req.Context(), c.Store, c.RequestID, body.Address, token, body.Jobs)
	var bad *ConnectError
	switch {
	case errors.As(err, &bad):
		api.Error(w, req, bad.Status, bad.Code, bad.Words)
		return
	case err != nil:
		r.failed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// ConnectError is a refusal of Connect in words for the person. It never
// holds a token.
type ConnectError struct {
	Status      int
	Code, Words string
}

func (e *ConnectError) Error() string { return e.Words }

// Connect connects a person's Keystone to the Waymarks at an address, as the
// top of this file says, for the route above and for the Waymarks Keystone
// runs itself (internal/knowledge/waymarks/keeper). A store that did not
// answer is no error: the reply says so and Switched is false.
func (r *Runner) Connect(ctx context.Context, s *tenant.Store, requestID, address, token string, jobs bool) (ConnectReply, error) {
	base, err := checkAddress(address)
	if err != nil {
		return ConnectReply{}, &ConnectError{http.StatusBadRequest, "bad_address", "give the address of your Waymarks alone, such as http://127.0.0.1:7878, with no name, password, ? or #"}
	}
	admin, err := dialAt(ctx, s, base, token)
	if err != nil {
		return ConnectReply{}, err
	}
	// Nothing is saved until the Waymarks at that address has answered
	// that the token is an administrator's.
	if err := checkAdmin(ctx, admin); err != nil {
		if errors.Is(err, errNotAdmin) {
			return ConnectReply{}, &ConnectError{http.StatusConflict, "not_admin", admin.scrub(err.Error())}
		}
		return ConnectReply{}, &ConnectError{http.StatusBadGateway, "waymarks", admin.scrub(err.Error())}
	}
	reg, err := settings.Registry()
	if err != nil {
		return ConnectReply{}, err
	}
	if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, waymarks.SettingAddress, base); err != nil {
		return ConnectReply{}, err
	}
	done, failed := r.setUpWith(ctx, s, requestID, admin, jobs)
	out := ConnectReply{Address: base, Roles: done.Roles, Jobs: done.Jobs, Search: done.Search}

	was, err := r.setting(ctx, s, knowledge.SettingAdapter)
	if err != nil {
		return ConnectReply{}, err
	}
	out.Adapter = was
	switch {
	case failed:
		out.Store.Problem = "Waymarks was not asked, because a token above could not be made."
	default:
		// As a chat opens it: by name, with the tokens just kept.
		store, err := knowledge.Open(ctx, waymarks.Name, s)
		if err == nil {
			var entries []knowledge.Entry
			entries, err = store.Catalog(ctx)
			_ = store.Close()
			out.Store.Pages = len(entries)
		}
		if err != nil {
			out.Store.Problem = "Waymarks did not answer Keystone's reader: " + admin.scrub(err.Error())
			break
		}
		out.Store.Answers = true
		if was != StoreWaymarks {
			if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, knowledge.SettingAdapter, StoreWaymarks); err != nil {
				return ConnectReply{}, err
			}
			out.Adapter, out.Switched = StoreWaymarks, true
		}
	}
	r.logf("%s Waymarks connected for tenant %s: adapter %s, switched %v, the store answers %v", requestID, s.TenantID(), out.Adapter, out.Switched, out.Store.Answers)
	r.forgetTokens(s.TenantID())
	// The jobs' schedules follow the store they keep, at the runner's
	// next look.
	r.Wake()
	r.o.Schedules.Wake()
	return out, nil
}
