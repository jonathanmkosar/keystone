package wikijobs

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/knowledge"
	"github.com/jonathanmkosar/keystone/internal/knowledge/waymarks"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Whether Waymarks still knows the tokens Keystone keeps for it (decision
// 1018). A token that was revoked in Waymarks stops what it serves without
// a word on any screen: a chat carries on when its knowledge store is
// unavailable, the memory pass keeps its facts for later, and a job's run
// fails in a chat nobody opens. So Keystone asks Waymarks who each token
// is, GET /v1/whoami, the one call any token may make, and says which ones
// Waymarks refused. The home screen and the Scheduled screen show it, and
// the one-step setup issues a new token for each (setup.go).

// SettingTokenCheckEvery is how long an answer about a person's tokens
// stands before Waymarks is asked again.
const SettingTokenCheckEvery = "knowledge.waymarks_token_check_every"

// How a token stands in Waymarks.
const (
	// TokenKnown: Waymarks answered who it is.
	TokenKnown = "known"
	// TokenRefused: Waymarks does not know it, or its principal may not
	// call. What it serves does not work until a new one is kept.
	TokenRefused = "refused"
	// TokenUnreachable: Waymarks did not answer, so nothing is known.
	TokenUnreachable = "unreachable"
)

// The names of the knowledge store's own three tokens, beside the jobs'.
const (
	TokenReader   = "reader"
	TokenIntake   = "intake"
	TokenEmbedder = "embedder"
)

// The principals the setup makes for the knowledge store's reader and
// intake, with the least grant each needs: the reader reads and searches,
// and the intake adds sources and reads nothing. Each has a principal of
// its own, because revoking a principal's token in Waymarks revokes every
// token of that principal. A sensitive space is never covered by "*": its
// owner adds it by name in Waymarks.
const (
	readerPrincipal = "keystone-reader"
	readerGrant     = "*:read,search"
	readerTitle     = "Reading your wiki"
	intakePrincipal = "keystone-intake"
	intakeGrant     = "*:add_sources"
	intakeTitle     = "Saving what Keystone learns"
)

// roles are the knowledge store's own tokens as the setup makes them, in
// the order a screen lists them. The embedder is set up with search by
// meaning (setUpSearch), so it is not among them.
func roles() []Job {
	return []Job{
		{Name: TokenReader, Title: readerTitle, Store: StoreWaymarks, Secret: waymarks.SecretReader, Principal: readerPrincipal, Grant: readerGrant},
		{Name: TokenIntake, Title: intakeTitle, Store: StoreWaymarks, Secret: waymarks.SecretIntake, Principal: intakePrincipal, Grant: intakeGrant},
	}
}

// kept lists every Waymarks token Keystone may keep for a person: the
// store's three, then each Waymarks job's.
func kept() []Job {
	out := roles()
	out = append(out, Job{Name: TokenEmbedder, Title: embedderTitle, Store: StoreWaymarks, Secret: waymarks.SecretEmbedder, Principal: embedderPrincipal, Grant: embedderGrant})
	for _, j := range Jobs() {
		if j.Store == StoreWaymarks && j.Secret != "" {
			out = append(out, j)
		}
	}
	return out
}

// TokenState is how one token Keystone keeps stands in Waymarks.
type TokenState struct {
	// Name is reader, intake or embedder, or a wiki job's name.
	Name string `json:"name"`
	// Title names what it serves, for a person.
	Title string `json:"title"`
	// Secret is the name it is kept under in the person's vault. The
	// token itself is never sent.
	Secret string `json:"secret"`
	// State is known, refused or unreachable.
	State string `json:"state"`
}

// TokensReply answers GET knowledge/waymarks/tokens.
type TokensReply struct {
	// Tokens are the tokens the person's vault holds, each as Waymarks
	// answered for it. Empty when the knowledge store is not Waymarks, or
	// has no address.
	Tokens []TokenState `json:"tokens"`
	// Refused counts the tokens Waymarks refused.
	Refused int `json:"refused"`
	// Unreachable says Waymarks did not answer for any token.
	Unreachable bool `json:"unreachable"`
	// At is when Waymarks was asked.
	At time.Time `json:"at"`
}

// tokenState asks Waymarks who a token is, through a caller of the same
// instance. A refusal of the token, 401, or of its principal, 403, is
// refused; any other failure is unreachable.
func tokenState(ctx context.Context, base *client, token string) string {
	c := *base
	c.token = token
	_, err := c.call(ctx, http.MethodGet, "/v1/whoami", nil, nil)
	var ref *refusal
	switch {
	case err == nil:
		return TokenKnown
	case errors.As(err, &ref) && (ref.status == http.StatusUnauthorized || ref.status == http.StatusForbidden):
		return TokenRefused
	}
	return TokenUnreachable
}

// Tokens says how each Waymarks token the person's vault holds stands. An
// answer stands for knowledge.waymarks_token_check_every, so a screen that
// looks often does not fill Waymarks' audit log; the setup forgets it.
func (r *Runner) Tokens(ctx context.Context, s *tenant.Store) (TokensReply, error) {
	empty := TokensReply{Tokens: []TokenState{}, At: time.Now().UTC()}
	adapter, err := r.setting(ctx, s, knowledge.SettingAdapter)
	if err != nil {
		return empty, err
	}
	if adapter != StoreWaymarks {
		return empty, nil
	}
	text, err := r.setting(ctx, s, SettingTokenCheckEvery)
	if err != nil {
		return empty, err
	}
	every, err := time.ParseDuration(text)
	if err != nil || every < 0 || every > 24*time.Hour {
		every = 0
		r.logf("the setting %s is %q, and must be a time from 0s to 24h: Waymarks is asked at every look", SettingTokenCheckEvery, text)
	}
	r.mu.Lock()
	had, ok := r.tokens[s.TenantID()]
	r.mu.Unlock()
	if ok && every > 0 && time.Since(had.At) < every {
		return had, nil
	}

	base, err := dial(ctx, s, "")
	if errors.Is(err, errNotSetUp) {
		return empty, nil // no address: the store's own words say so elsewhere
	}
	if err != nil {
		return empty, err
	}
	out := empty
	var held []string
	for _, k := range kept() {
		token, _, err := s.Secrets().Get(k.Secret)
		if err != nil || strings.TrimSpace(token) == "" {
			continue
		}
		out.Tokens = append(out.Tokens, TokenState{Name: k.Name, Title: k.Title, Secret: k.Secret})
		held = append(held, strings.TrimSpace(token))
	}
	var wg sync.WaitGroup
	for i := range out.Tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.Tokens[i].State = tokenState(ctx, base, held[i])
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	unreachable := 0
	for _, t := range out.Tokens {
		switch t.State {
		case TokenRefused:
			out.Refused++
		case TokenUnreachable:
			unreachable++
		}
	}
	out.Unreachable = len(out.Tokens) > 0 && unreachable == len(out.Tokens)
	r.mu.Lock()
	if r.tokens == nil {
		r.tokens = map[string]TokensReply{}
	}
	r.tokens[s.TenantID()] = out
	r.mu.Unlock()
	return out, nil
}

// forgetTokens drops a person's last answer, so the next look asks again.
func (r *Runner) forgetTokens(tenantID string) {
	r.mu.Lock()
	delete(r.tokens, tenantID)
	r.mu.Unlock()
}

// tokensRoute is GET knowledge/waymarks/tokens.
func (r *Runner) tokensRoute(w http.ResponseWriter, req *http.Request, c api.Call) {
	out, err := r.Tokens(req.Context(), c.Store)
	if err != nil {
		r.failed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}
