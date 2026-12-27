package wikijobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"keystone/internal/api"
	"keystone/internal/embedding"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/tenant"
)

// Setting the Waymarks jobs up in one step (P8-11, decision 1009). The
// person gives an administrator's Waymarks token once, on the Scheduled
// screen. With it Keystone makes each job's principal in Waymarks with the
// agent kit's grant, issues the principal a token of its own, and keeps
// that token in the person's vault under the job's secret. The
// administrator's token is used for those calls and nothing else: it is
// never stored, logged or sent back, and it is taken out of every error.
// A job's own token is never sent back either.

const (
	// setupTool is what Waymarks shows as the tool of a principal made
	// here, and setupLabel the label of a token issued here.
	setupTool  = "Keystone"
	setupLabel = "keystone"
	// maxAdminToken is the longest token the route reads.
	maxAdminToken = 512
)

// SetupBody is what POST wiki-jobs/setup takes.
type SetupBody struct {
	// AdminToken is a Waymarks token whose grant holds administer. It is
	// used for this call only.
	AdminToken string `json:"admin_token"`
}

// SetupJob says what the setup did for one job.
type SetupJob struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Principal string `json:"principal"`
	// Made says its principal was made now; false when Waymarks had it.
	Made bool `json:"made"`
	// Stored says a token was issued for it now and is in the vault.
	Stored bool `json:"stored"`
	// Said is one line for a person on what happened.
	Said string `json:"said"`
	// Problem says why it was not set up. The jobs after it were not tried.
	Problem string `json:"problem,omitempty"`
}

// SetupSearch says what the setup did for search by meaning (decision
// 1017): the model and size Waymarks was told to take vectors of, and the
// embedder's own principal and token.
type SetupSearch struct {
	// Model is the name the vectors carry, and Size how many numbers each
	// holds, as the person's embedding model answered just now.
	Model string `json:"model,omitempty"`
	Size  int    `json:"size,omitempty"`
	// Principal is the embedder's principal in Waymarks.
	Principal string `json:"principal,omitempty"`
	// Stored says a token was issued for it now and is in the vault.
	Stored bool `json:"stored"`
	// Said is one line for a person on what happened.
	Said string `json:"said"`
	// Problem says why it was not set up.
	Problem string `json:"problem,omitempty"`
}

// SetupReply answers POST wiki-jobs/setup.
type SetupReply struct {
	// Roles are the knowledge store's own reader and intake (decision
	// 1018), set up before the jobs.
	Roles []SetupJob `json:"roles"`
	Jobs  []SetupJob `json:"jobs"`
	// Search is absent when a setup before it failed, so it was not tried.
	Search *SetupSearch `json:"search,omitempty"`
}

// The embedder's principal in Waymarks and its grant: it lists the pages
// that need a vector and writes one for each, in every normal space. A
// sensitive space is never covered by "*": its owner adds it by name in
// Waymarks, and only where the embedding model may read sensitive content.
const (
	embedderPrincipal = "keystone-embedder"
	embedderGrant     = "*:read,write_pages"
	embedderTitle     = "Search by meaning"
)

// Waymarks' two settings that say which vectors the instance takes.
const (
	waymarksEmbeddingModel = "search.embedding_model"
	waymarksVectorSize     = "search.vector_size"
)

// setUpSearch connects search by meaning: it asks the person's embedding
// model for one vector to learn its name and size, tells Waymarks to take
// vectors of that model and size, and makes the embedder's principal and
// token as a job's are made. With no embedding model it changes nothing.
func (r *Runner) setUpSearch(ctx context.Context, s *tenant.Store, c *client, requestID string) *SetupSearch {
	out := &SetupSearch{}
	probe := r.probe
	if probe == nil {
		r.mu.Lock()
		turns := r.turns
		r.mu.Unlock()
		if turns == nil {
			return nil
		}
		probe = turns.EmbeddingProbe
	}
	model, size, err := probe(ctx, s, requestID)
	switch {
	case errors.Is(err, embedding.ErrNoModel):
		out.Said = "You have no embedding model, so search by meaning was left as it was. Add one in Settings, then connect again."
		return out
	case err != nil:
		out.Problem = "Your embedding model did not answer, so search by meaning was not set up: " + c.scrub(err.Error())
		return out
	}
	out.Model, out.Size, out.Principal = model, size, embedderPrincipal
	for _, set := range [][2]string{{waymarksEmbeddingModel, model}, {waymarksVectorSize, strconv.Itoa(size)}} {
		if _, err := c.call(ctx, http.MethodPut, "/v1/settings/"+url.PathEscape(set[0]), nil, map[string]string{"value": set[1]}); err != nil {
			out.Problem = "Waymarks would not take the setting " + set[0] + ": " + c.scrub(err.Error())
			return out
		}
	}
	takes := fmt.Sprintf("Waymarks takes vectors of %s, %d numbers each.", model, size)
	got, changed := r.setUpOrKeep(ctx, s, c, Job{Name: TokenEmbedder, Title: embedderTitle, Principal: embedderPrincipal, Grant: embedderGrant, Secret: waymarks.SecretEmbedder})
	if got.Problem != "" {
		out.Problem = got.Problem
		return out
	}
	if !changed {
		out.Said = takes + " The embedder already has its token."
		return out
	}
	out.Stored = got.Stored
	out.Said = takes + " " + got.Said + " Your pages get their vectors at the next refresh."
	return out
}

// setUpOrKeep sets one token up unless the vault holds one Waymarks still
// knows (decision 1018). A token Waymarks refuses is replaced: its
// principal is kept, or made if it is gone, and a new token is issued.
// changed says a token was issued, or was tried.
func (r *Runner) setUpOrKeep(ctx context.Context, s *tenant.Store, c *client, j Job) (out SetupJob, changed bool) {
	refused := false
	if had, _, err := s.Secrets().Get(j.Secret); err == nil && strings.TrimSpace(had) != "" {
		switch tokenState(ctx, c, strings.TrimSpace(had)) {
		case TokenKnown:
			return SetupJob{Name: j.Name, Title: j.Title, Principal: j.Principal, Said: "It already has its token. Nothing was changed."}, false
		case TokenUnreachable:
			return SetupJob{Name: j.Name, Title: j.Title, Principal: j.Principal, Said: "It has a token, and Waymarks did not say whether it knows it. Nothing was changed."}, false
		}
		refused = true
	}
	out = r.setUp(ctx, s, c, j)
	if refused && out.Problem == "" {
		if out.Made {
			out.Said = "Waymarks no longer knew its token. Its agent was made in Waymarks, and a new token is kept."
		} else {
			out.Said = "Waymarks no longer knew its token. A new one was issued for its agent and is kept."
		}
	}
	return out, true
}

// grantEntry is one space of a grant, as Waymarks' API takes it.
type grantEntry struct {
	Space   string   `json:"space"`
	Actions []string `json:"actions"`
}

// parseGrant reads a grant as the agent kit and Waymarks' command line
// write it: "space:action,action;space2:action".
func parseGrant(text string) ([]grantEntry, error) {
	var out []grantEntry
	for _, part := range strings.Split(text, ";") {
		space, actions, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok || space == "" || actions == "" {
			return nil, fmt.Errorf("the grant %q does not read", text)
		}
		e := grantEntry{Space: space}
		for _, a := range strings.Split(actions, ",") {
			if a = strings.TrimSpace(a); a == "" {
				return nil, fmt.Errorf("the grant %q does not read", text)
			}
			e.Actions = append(e.Actions, a)
		}
		out = append(out, e)
	}
	return out, nil
}

// errNotAdmin says the token given cannot make principals. Its words are
// shown by the Memory screen and the Scheduled screen alike.
var errNotAdmin = errors.New("that token cannot connect Waymarks")

// checkAdmin asks Waymarks whose the token is, and wants administer in its
// grant.
func checkAdmin(ctx context.Context, c *client) error {
	var who struct {
		Grant []grantEntry `json:"grant"`
	}
	if _, err := c.into(ctx, http.MethodGet, "/v1/whoami", nil, nil, &who); err != nil {
		var ref *refusal
		if errors.As(err, &ref) && (ref.status == http.StatusUnauthorized || ref.status == http.StatusForbidden) {
			return fmt.Errorf("%w: Waymarks does not know it, or it was revoked", errNotAdmin)
		}
		return err
	}
	for _, g := range who.Grant {
		if slices.Contains(g.Actions, "administer") {
			return nil
		}
	}
	return fmt.Errorf("%w: its grant does not hold administer. Use a token of your own person in Waymarks, or of another administrator", errNotAdmin)
}

// setUp makes one job's principal if Waymarks has none of its name, issues
// it a token, and keeps the token in the vault.
func (r *Runner) setUp(ctx context.Context, s *tenant.Store, c *client, j Job) SetupJob {
	out := SetupJob{Name: j.Name, Title: j.Title, Principal: j.Principal}
	fail := func(err error) SetupJob {
		out.Problem = c.scrub(err.Error())
		return out
	}
	path := "/v1/principals/" + url.PathEscape(j.Principal)
	_, err := c.call(ctx, http.MethodGet, path, nil, nil)
	var ref *refusal
	switch {
	case err == nil:
	case errors.As(err, &ref) && ref.status == http.StatusNotFound:
		grant, err := parseGrant(j.Grant)
		if err != nil {
			return fail(err)
		}
		body := map[string]any{"name": j.Principal, "kind": "agent", "tool": setupTool, "grant": grant}
		if w, err := r.want(ctx, s, j); err == nil && w.model != "" {
			body["model"] = w.model
		}
		if _, err := c.call(ctx, http.MethodPost, "/v1/principals", nil, body); err != nil {
			return fail(err)
		}
		out.Made = true
	default:
		return fail(err)
	}
	var issued struct {
		Token string `json:"token"`
	}
	if _, err := c.into(ctx, http.MethodPost, path+"/tokens", nil, map[string]string{"label": setupLabel}, &issued); err != nil {
		return fail(err)
	}
	if strings.TrimSpace(issued.Token) == "" {
		return fail(errors.New("Waymarks issued no token"))
	}
	if err := s.Secrets().Set(j.Secret, issued.Token); err != nil {
		r.logf("keeping the token of the wiki job %s: %v", j.Name, err)
		return fail(errors.New("its token was issued, and could not be kept in your vault. Revoke it in Waymarks and try again"))
	}
	out.Stored = true
	if out.Made {
		out.Said = "Its agent was made in Waymarks, and its token is kept."
	} else {
		out.Said = "Its agent was already in Waymarks, with the grant it had. A new token was issued for it and is kept."
	}
	return out
}

// setup is POST wiki-jobs/setup.
func (r *Runner) setup(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body SetupBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	token := strings.TrimSpace(body.AdminToken)
	if token == "" || len(token) > maxAdminToken || strings.ContainsAny(token, " \t\r\n") {
		api.Error(w, req, http.StatusBadRequest, "bad_token", "give one Waymarks token, an administrator's")
		return
	}
	ctx := req.Context()
	admin, err := dial(ctx, c.Store, token)
	if err != nil {
		r.failed(w, req, c, err)
		return
	}
	if err := checkAdmin(ctx, admin); err != nil {
		if errors.Is(err, errNotAdmin) {
			api.Error(w, req, http.StatusConflict, "not_admin", admin.scrub(err.Error()))
			return
		}
		api.Error(w, req, http.StatusBadGateway, "waymarks", admin.scrub(err.Error()))
		return
	}
	out, _ := r.setUpWith(ctx, c.Store, c.RequestID, admin, true)
	r.forgetTokens(c.Store.TenantID())
	r.o.Schedules.Wake()
	api.WriteJSON(w, http.StatusOK, out)
}

// setUpWith is the one step itself, under an administrator's caller: the
// knowledge store's reader and intake, then each Waymarks job when jobs is
// set, then search by meaning. It stops at the first that fails, and
// failed says one did.
func (r *Runner) setUpWith(ctx context.Context, s *tenant.Store, requestID string, admin *client, jobs bool) (out SetupReply, failed bool) {
	out = SetupReply{Roles: []SetupJob{}, Jobs: []SetupJob{}}
	// The knowledge store's own reader and intake first: without the
	// reader nothing of Waymarks is read, a job's pages included.
	for _, k := range roles() {
		got, _ := r.setUpOrKeep(ctx, s, admin, k)
		out.Roles = append(out.Roles, got)
		if got.Problem != "" {
			failed = true
			break
		}
	}
	for _, j := range Jobs() {
		if !jobs || failed || j.Store != StoreWaymarks || j.Secret == "" {
			continue
		}
		got, changed := r.setUpOrKeep(ctx, s, admin, j)
		out.Jobs = append(out.Jobs, got)
		if got.Problem != "" {
			failed = true
			break
		}
		if !changed {
			continue
		}
		// Its schedule follows now that it can run.
		if _, err := r.sync(ctx, s, j); err != nil {
			r.logf("%s the schedule of the wiki job %s after its setup: %v", requestID, j.Name, err)
		}
	}
	if !failed {
		out.Search = r.setUpSearch(ctx, s, admin, requestID)
	}
	return out, failed
}
