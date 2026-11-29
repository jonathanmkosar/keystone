package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"

	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
)

// The admin's connectors (P7-10): connectors for everyone or one person,
// kept in data/admin/connectors.db with their tokens in the install vault,
// and the shared service ledger that counts them for the install.
//
//   - keysInSharedConnectors is a surface of "no keys in output": the stored
//     value is the token of an admin connector, in the install vault, sent
//     to a server on this machine that repeats it in a result and in a
//     refusal's body. It must be in no result, error, entry, view or file.
func init() {
	componentDocs["internal/sharedservice"] = "docs/architecture/shared-services.md"
	componentDocs["internal/sharedconnectors"] = "docs/architecture/connectors.md"
	networkAllowed["tools/admin"] = "its connector command checks an admin connector at the address in its entry, through internal/connectors; its tests call a server on this machine only"
	keySurfaces = append(keySurfaces, struct {
		name string
		run  func(root, dir, value string) ([]keyOutput, error)
	}{"the admin's connectors", keysInSharedConnectors})
}

func keysInSharedConnectors(_, dir, value string) ([]keyOutput, error) {
	data := filepath.Join(dir, "data")
	in, err := tenant.OpenWithKeeper(data, secrets.NewMemoryKeeper())
	if err != nil {
		return nil, err
	}
	made, err := in.Create("Test Person One")
	if err != nil {
		return nil, err
	}
	s, err := in.Store(made.ID)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	o := c.Connectors
	o.Install = in
	set := o.AdminSet()
	ctx := context.Background()

	// One server takes the token and repeats it in whoami's result; the
	// other wants another token, and repeats what it was sent in its 401.
	good, refusing := mcptest.Notes(), mcptest.Notes()
	good.Token, refusing.Token = value, "another invented token the server wants"
	gs, rs := httptest.NewServer(good), httptest.NewServer(refusing)
	defer gs.Close()
	defer rs.Close()
	var out []keyOutput
	for name, url := range map[string]string{"house": gs.URL, "refusing": rs.URL} {
		k, err := set.Add(ctx, sharedconnectors.Entry{Name: name, Transport: sharedconnectors.TransportHTTP, URL: url + "/mcp", Local: true,
			Enabled: true, Outside: true}, value, sharedconnectors.ByAdmin)
		if err != nil {
			return out, err
		}
		raw, _ := json.Marshal(k)
		out = append(out, keyOutput{"the admin's connector " + name + " as kept", raw})
		k, err = o.ListShared(ctx, name)
		raw, _ = json.Marshal(k)
		out = append(out, keyOutput{"the check of " + name, append(raw, []byte(fmt.Sprint(err))...)})
	}
	p := connectors.NewPool(o, nil)
	defer p.Close()
	ch, err := chat.Create(s)
	if err != nil {
		return out, err
	}
	_, run := p.ForCall(ctx, s, ch.ID, nil, nil)
	for _, name := range []string{"house_whoami", "house_search", "house_fail", "refusing_whoami"} {
		t, ok := run[name]
		if !ok {
			if name == "refusing_whoami" {
				continue // never listed: its server refused the check
			}
			return out, fmt.Errorf("the admin's connector's %s was not offered", name)
		}
		res, err := t.Run(ctx, tools.Input{Store: s, Args: json.RawMessage(`{"query":"harbour"}`)})
		out = append(out, keyOutput{"the call of " + name, []byte(res + fmt.Sprint(err))})
	}
	for _, k := range mustList(set) {
		st, _ := o.Standing(ctx, k)
		raw, _ := json.Marshal(st)
		out = append(out, keyOutput{"where " + k.Name + " stands", raw})
	}
	err = filepath.Walk(data, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		out = append(out, keyOutput{path, raw})
		return err
	})
	return out, err
}

func mustList(set *sharedconnectors.Set) []sharedconnectors.Kept {
	all, _ := set.List(context.Background())
	return all
}
