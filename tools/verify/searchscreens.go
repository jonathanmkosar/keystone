package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adminapi"
	"github.com/jonathanmkosar/keystone/internal/adminview"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
)

// The web search screens (P7-08) in "no keys in output".
//
// keysInSearchScreens stores value as the key of a person's own search
// provider, written through their route on the real handler, and as the
// key of one of the admin's providers for them and of a general one, in the
// install vault. For each of the stand-in's answers (a result, a refusal, a
// limit, a failure, and a result that repeats the key in every field) it
// searches through the web tools and reads the person's screen, then
// changes the key through the route. It returns every reply of the
// person's routes, every result, the admin's view as the web tools give it
// to the admin's screens, and every file in the data folder. It fails
// outright if a type a route answers with has a field that could carry a
// key. Nothing leaves the machine: the stand-in is served on it.
func init() {
	keySurfaces = append(keySurfaces, struct {
		name string
		run  func(root, dir, value string) ([]keyOutput, error)
	}{"the web search screens", keysInSearchScreens})
}

// searchReplyTypes are the types the web search routes answer with.
var searchReplyTypes = []any{web.SearchReply{}, web.ProviderReply{}, adminview.SearchList{}, adminapi.SearchProviderReply{}, adminapi.SearchUseReply{}}

// keyFieldIn names a field of t, at any depth, whose JSON name says it
// could carry a key: one that names a key, a secret or a token and is not
// a yes or no.
func keyFieldIn(t reflect.Type, seen map[reflect.Type]bool) string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return ""
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		// A yes or no, such as key_set, carries no key.
		if f.Type.Kind() != reflect.Bool && (strings.Contains(name, "key") || strings.Contains(name, "secret") || strings.Contains(name, "token")) {
			return t.Name() + "." + f.Name
		}
		if got := keyFieldIn(f.Type, seen); got != "" {
			return got
		}
	}
	return ""
}

const searchScreensPassword = "screens person's own phrase"

func keysInSearchScreens(_, dir, value string) ([]keyOutput, error) {
	for _, r := range searchReplyTypes {
		if f := keyFieldIn(reflect.TypeOf(r), map[reflect.Type]bool{}); f != "" {
			return nil, fmt.Errorf("a web search route answers with %s, a field that could carry a key", f)
		}
	}
	stand := newWebStandIn()
	defer stand.Close()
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
	so, err := signin.Defaults()
	if err != nil {
		return nil, err
	}
	if err := signin.SetPassword(s, searchScreensPassword, so); err != nil {
		return nil, err
	}
	w, err := newWalker(in)
	if err != nil {
		return nil, err
	}
	token, rec := w.signIn(made.ID, searchScreensPassword)
	if token == "" {
		return nil, fmt.Errorf("the person cannot sign in: status %d", rec.Code)
	}
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	o := c.Web
	o.Install = in
	reg := tools.New()
	if err := web.Add(reg, o); err != nil {
		return nil, err
	}
	inst, err := web.OpenInstall(in)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	var out []keyOutput
	route := func(method, path string, body any) {
		raw, _ := json.Marshal(body)
		if body == nil {
			raw = nil
		}
		rec := w.request(method, path, token, string(raw), nil)
		out = append(out, keyOutput{fmt.Sprintf("the reply to %s %s (%d)", method, path, rec.Code), rec.Body.Bytes()})
	}
	const mine = api.Prefix + "web-search"
	for _, q := range []string{"harbour", "refused", "limit", "broken", "echo"} {
		own, forOne, general := "own-"+q, "one-"+q, "all-"+q
		route("POST", mine+"/providers", web.AddBody{Name: own, Kind: web.KindTavily, Endpoint: stand.URL, Key: value})
		if err := inst.AddEntry(ctx, web.Provider{Name: forOne, Kind: web.KindTavily, Endpoint: stand.URL, Enabled: true, For: made.ID}, value); err != nil {
			return out, err
		}
		if err := inst.AddEntry(ctx, web.Provider{Name: general, Kind: web.KindTavily, Endpoint: stand.URL, Enabled: true}, value); err != nil {
			return out, err
		}
		stand.auth.Store("")
		res := reg.Run(ctx, tools.Call{Store: s, RequestID: "req-screens-" + q, Actor: "person", ID: "call_" + q, Name: web.SearchName, Input: json.RawMessage(fmt.Sprintf(`{"query":%q}`, q))})
		out = append(out, keyOutput{"the result of a search for " + q, []byte(fmt.Sprintf("%+v", res))})
		if stand.auth.Load() != "Bearer "+value {
			return out, fmt.Errorf("the stand-in search provider was not sent the key written through the route for %s", own)
		}
		route("GET", mine, nil)
		route("PUT", mine+"/providers/"+own, map[string]any{"key": value, "enabled": false})
		route("PUT", mine+"/providers/"+own, map[string]any{"monthly_quota": 10})
		views, err := inst.List(ctx)
		if err != nil {
			return out, err
		}
		raw, _ := json.Marshal(views)
		out = append(out, keyOutput{"the admin's providers as the web tools give them to the admin's screens", raw},
			keyOutput{"the admin's providers, printed", []byte(fmt.Sprintf("%+v", views))})
		for _, name := range []string{forOne, general} {
			off := false
			if err := inst.ChangeEntry(ctx, name, web.Change{Enabled: &off, Key: &value}); err != nil {
				return out, err
			}
		}
	}
	route("PUT", mine+"/providers", web.OrderBody{Order: []string{"own-echo", "own-harbour"}})
	route("GET", mine, nil)
	route("DELETE", mine+"/providers/own-harbour", nil)
	n, total, err := web.OwnCounts(ctx, s, time.Now())
	out = append(out, keyOutput{"the person's own as counts", []byte(fmt.Sprint(n, total, err))})
	out = append(out, keyOutput{"the server's log", w.log.Bytes()})
	files, err := folderFiles(data)
	return append(out, files...), err
}
