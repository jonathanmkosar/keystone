package waymarks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/knowledgetest"
)

// The contract suite against a real Waymarks (P12-01, decision 1070).
//
// It runs only when KEYSTONE_WAYMARKS_BIN names a Waymarks binary. With the
// variable unset every test here skips, so `go test ./...` and verify stay
// offline and need no Waymarks. Nothing else switches it on: not a binary
// on the path, and not one in a folder nearby.
//
// The suite wants a fresh store for every check, and a Waymarks instance
// cannot be emptied, so each store is an instance of its own: the binary
// started on this machine with a throwaway data folder, on a port the
// system picks on 127.0.0.1, and stopped when the check ends. Its owner and
// its agents are invented and their tokens live in the test's memory alone.
//
// Content is put in the way an instance's owner and agents would: spaces
// with the owner's token, sources and pages with the token of an agent
// made for it, pages through a batch. Nothing reaches into the database.

// RealBinaryEnv is the variable that names the Waymarks binary.
const RealBinaryEnv = "KEYSTONE_WAYMARKS_BIN"

func realBinary(t *testing.T) string {
	t.Helper()
	bin := strings.TrimSpace(os.Getenv(RealBinaryEnv))
	if bin == "" {
		t.Skip("no real Waymarks: set " + RealBinaryEnv + " to the path of a Waymarks binary to run the contract against one")
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		t.Fatalf("%s names %q, which is not a file", RealBinaryEnv, bin)
	}
	return bin
}

// real is one Waymarks instance started for a check.
type real struct {
	t       *testing.T
	address string
	owner   string            // the owner's token
	tokens  map[string]string // by principal
	seeder  string            // the token content is put in with
}

// The principals a real instance is given, with the grant each has in
// Keystone's own setup (wikijobs: decisions 1017 and 1018), and one more
// that puts the suite's content in.
const (
	realReader   = "keystone-reader"
	realIntake   = "keystone-intake"
	realEmbedder = "keystone-embedder"
	realSeeder   = "suite-seeder"
)

var realGrants = map[string][]string{
	realReader:   {"read", "search"},
	realIntake:   {"add_sources"},
	realEmbedder: {"read", "write_pages"},
	realSeeder:   {"read", "add_sources", "write_pages", "delete_pages"},
}

func startReal(t *testing.T, bin string) *real {
	t.Helper()
	// The folder is the test's own and not t.TempDir's: the instance's
	// mirror runs git beside it, which can still be writing for a moment
	// after the instance is stopped, so the folder is removed with a wait.
	dir, err := os.MkdirTemp("", "keystone-waymarks-real-")
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "waymarks")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		for range 40 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Errorf("the test instance's folder %s could not be removed", dir)
	})

	var out, errOut bytes.Buffer
	initCmd := exec.CommandContext(ctx, bin, "init", "--data", data, "--owner", "keeper")
	initCmd.Stdout, initCmd.Stderr = &out, &errOut
	if err := initCmd.Run(); err != nil {
		t.Fatalf("waymarks init: %v: %s", err, errOut.String())
	}
	r := &real{t: t, owner: strings.TrimSpace(out.String()), tokens: map[string]string{}}

	// A port the system picks. It is let go before the instance takes it,
	// so another program could take it in between; the wait below says so.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no port on this machine: %v", err)
	}
	listen := l.Addr().String()
	l.Close()
	r.address = "http://" + listen

	var serveErr bytes.Buffer
	serve := exec.CommandContext(ctx, bin, "serve", "--data", data, "--listen", listen)
	serve.Stdout, serve.Stderr = io.Discard, &serveErr
	if err := serve.Start(); err != nil {
		t.Fatalf("waymarks serve: %v", err)
	}
	t.Cleanup(func() {
		_ = serve.Process.Kill()
		_ = serve.Wait()
	})
	deadline := time.Now().Add(20 * time.Second)
	for {
		// Any answer means it is up: the health call wants a token.
		if resp, err := http.Get(r.address + "/v1/health"); err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the Waymarks test instance did not answer at %s: %s", listen, serveErr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	// The instance takes the suite's vectors, as an owner sets it up for
	// their embedding model.
	r.call("PUT", "/v1/settings/search.embedding_model", r.owner, map[string]string{"value": knowledgetest.VectorModel}, nil)
	r.call("PUT", "/v1/settings/search.vector_size", r.owner, map[string]string{"value": fmt.Sprint(knowledgetest.VectorSize)}, nil)

	for name, actions := range realGrants {
		r.call("POST", "/v1/principals", r.owner, map[string]any{"name": name, "kind": "agent", "tool": "Keystone (test)",
			"model": "an invented local model", "grant": []map[string]any{{"space": "*", "actions": actions}}}, nil)
		var issued struct {
			Token string `json:"token"`
		}
		r.call("POST", "/v1/principals/"+name+"/tokens", r.owner, map[string]string{"label": "the contract suite"}, &issued)
		if issued.Token == "" {
			t.Fatalf("no token was issued for %s", name)
		}
		r.tokens[name] = issued.Token
	}
	r.seeder = r.tokens[realSeeder]
	return r
}

// do sends one call and returns the status, the data and the error's code.
// No token is ever put into what it returns.
func (r *real) do(method, path, token string, body any) (status int, data json.RawMessage, code, message string) {
	r.t.Helper()
	var rd io.Reader
	contentType := ""
	switch b := body.(type) {
	case nil:
	case *multipartBody:
		rd, contentType = bytes.NewReader(b.raw), b.contentType
	default:
		raw, err := json.Marshal(body)
		if err != nil {
			r.t.Fatal(err)
		}
		rd, contentType = bytes.NewReader(raw), "application/json"
	}
	req, err := http.NewRequest(method, r.address+path, rd)
	if err != nil {
		r.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env struct {
		Data  json.RawMessage `json:"data"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &env)
	if env.Error != nil {
		return resp.StatusCode, nil, env.Error.Code, r.clean(env.Error.Message)
	}
	return resp.StatusCode, env.Data, "", ""
}

// clean takes every token this instance knows out of a text.
func (r *real) clean(text string) string {
	text = strings.ReplaceAll(text, r.owner, "(a token)")
	for _, token := range r.tokens {
		text = strings.ReplaceAll(text, token, "(a token)")
	}
	return text
}

// call is do for a call that must succeed.
func (r *real) call(method, path, token string, body any, into any) {
	r.t.Helper()
	status, data, code, message := r.do(method, path, token, body)
	if code != "" || status >= 300 {
		r.t.Fatalf("%s %s answered %d %s: %s", method, path, status, code, message)
	}
	if into != nil {
		if err := json.Unmarshal(data, into); err != nil {
			r.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

type multipartBody struct {
	raw         []byte
	contentType string
}

// seed puts the suite's content into the instance.
func (r *real) seed(c knowledgetest.Content) {
	r.t.Helper()
	spaces := map[string]bool{}
	var have []struct {
		Name string `json:"name"`
	}
	r.call("GET", "/v1/spaces", r.owner, nil, &have)
	for _, sp := range have {
		spaces[sp.Name] = true
	}
	ensure := func(space string) {
		if !spaces[space] {
			r.call("PUT", "/v1/spaces/"+url.PathEscape(space), r.owner, map[string]string{"label": "normal", "title": space}, nil)
			spaces[space] = true
		}
	}
	// A space marked sensitive is named in every agent's grant, as an owner
	// does who wants Keystone to go on reading it.
	for _, space := range c.Sensitive {
		r.call("PUT", "/v1/spaces/"+url.PathEscape(space), r.owner, map[string]string{"label": "sensitive", "title": space}, nil)
		spaces[space] = true
		for name, actions := range realGrants {
			var p struct {
				Grant []struct {
					Space   string   `json:"space"`
					Actions []string `json:"actions"`
				} `json:"grant"`
			}
			r.call("GET", "/v1/principals/"+name, r.owner, nil, &p)
			grant := []map[string]any{}
			named := false
			for _, g := range p.Grant {
				named = named || g.Space == space
				grant = append(grant, map[string]any{"space": g.Space, "actions": g.Actions})
			}
			if named {
				continue
			}
			grant = append(grant, map[string]any{"space": space, "actions": actions})
			r.call("PUT", "/v1/principals/"+name+"/grant", r.owner, map[string]any{"grant": grant}, nil)
		}
	}

	named := map[string]int64{}
	for _, src := range c.Sources {
		ensure(src.Space)
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for _, field := range [][2]string{{"space", src.Space}, {"name", src.Name}, {"media_type", "text/plain"},
			{"origin", src.Origin}, {"dated", src.Dated}, {"text", src.Text}} {
			if field[1] != "" {
				_ = form.WriteField(field[0], field[1])
			}
		}
		file, _ := form.CreateFormFile("file", src.Name)
		_, _ = file.Write([]byte(src.Text))
		_ = form.Close()
		var row struct {
			ID int64 `json:"id"`
		}
		r.call("POST", "/v1/sources", r.seeder, &multipartBody{body.Bytes(), form.FormDataContentType()}, &row)
		named[src.Name] = row.ID
	}

	for _, sp := range c.Pages {
		ensure(sp.Space)
		write := map[string]any{"space": sp.Space, "path": sp.Path, "title": sp.Title, "body": sp.Body}
		if sp.Kind != "" {
			write["properties"] = map[string]string{"kind": sp.Kind}
		}
		var cites []int64
		for _, name := range sp.Cites {
			cites = append(cites, named[name])
		}
		if len(cites) > 0 {
			write["sources"] = cites
		}
		// A page already at that path is written again from its revision.
		var at struct {
			ID      int64 `json:"id"`
			Rev     int   `json:"rev"`
			Deleted bool  `json:"deleted"`
		}
		if status, data, _, _ := r.do("GET", "/v1/spaces/"+url.PathEscape(sp.Space)+"/pages/"+sp.Path, r.seeder, nil); status == 200 {
			if err := json.Unmarshal(data, &at); err == nil && at.ID > 0 && !at.Deleted {
				write["page_id"], write["base_rev"] = at.ID, at.Rev
			}
		}
		var batch struct {
			ID int64 `json:"id"`
		}
		r.call("POST", "/v1/batches", r.seeder, map[string]string{"note": "the contract suite's content"}, &batch)
		r.call("POST", fmt.Sprintf("/v1/batches/%d/writes", batch.ID), r.seeder, write, nil)
		r.call("POST", fmt.Sprintf("/v1/batches/%d/close", batch.ID), r.seeder, map[string]any{}, nil)
		var now struct {
			ID  int64 `json:"id"`
			Rev int   `json:"rev"`
		}
		r.call("GET", "/v1/spaces/"+url.PathEscape(sp.Space)+"/pages/"+sp.Path, r.seeder, nil, &now)
		if sp.Vector != nil {
			r.call("PUT", fmt.Sprintf("/v1/pages/%d/vector", now.ID), r.seeder,
				map[string]any{"rev": now.Rev, "model": knowledgetest.VectorModel, "vector": sp.Vector}, nil)
		}
	}
}

// reals remembers which instance each store the suite was given talks to.
var reals sync.Map

// realSecretOf is the secret each principal's token is kept under.
var realSecretOf = map[string]string{realReader: SecretReader, realIntake: SecretIntake, realEmbedder: SecretEmbedder}

func realHarness(bin string, principals ...string) knowledgetest.Harness {
	return knowledgetest.Harness{
		New: func(t *testing.T) knowledge.Store {
			r := startReal(t, bin)
			ts := newTenant(t)
			setSetting(t, ts, SettingAddress, r.address)
			for _, name := range principals {
				if err := ts.Secrets().Set(realSecretOf[name], r.tokens[name]); err != nil {
					t.Fatal(err)
				}
			}
			s := openStore(t, ts)
			reals.Store(s, r)
			t.Cleanup(func() { reals.Delete(s) })
			return s
		},
		Seed: func(t *testing.T, s knowledge.Store, c knowledgetest.Content) {
			r, _ := reals.Load(s)
			r.(*real).seed(c)
		},
	}
}

// The item's proof for the adapter: the contract every knowledge store
// must pass, against Waymarks itself. With all three tokens every
// capability is on.
func TestContractOnARealWaymarks(t *testing.T) {
	bin := realBinary(t)
	knowledgetest.Run(t, realHarness(bin, realReader, realIntake, realEmbedder))
}

func TestContractOnARealWaymarksWithTheReaderAndIntakeTokens(t *testing.T) {
	bin := realBinary(t)
	knowledgetest.Run(t, realHarness(bin, realReader, realIntake))
}

func TestContractOnARealWaymarksWithTheReaderTokenAlone(t *testing.T) {
	bin := realBinary(t)
	knowledgetest.Run(t, realHarness(bin, realReader))
}
