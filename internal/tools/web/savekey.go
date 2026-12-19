package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"keystone/internal/models"
	"keystone/internal/tools"
)

// A search key saved by the agent (P10-24). The owner asked his agent to
// sign in to a search service, get his key and set search up, and the last
// step had no tool: a key could only be pasted in Settings. save_search_key
// is that tool. The key passes through the model, so the tool saves one
// only in a chat whose latest turn runs on a model that is local or trusted
// (localTurn), and what the tool answers never holds the key. docs/architecture/web-search.md,
// "A key the agent saves"; decision 1042.

// SaveKeyName is the tool's name.
const SaveKeyName = "save_search_key"

// The length a key may have. Shorter is a slip, and longer is a page of
// text handed over by mistake.
const (
	minSavedKey = 12
	maxSavedKey = 512
)

// keyed lists the kinds of provider that take a key, in order.
func keyed() []string {
	var out []string
	for name, k := range kinds {
		if !k.NoKey {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// keyEnd is the last four characters of a key, for the card and the answer.
func keyEnd(key string) string {
	r := []rune(key)
	if len(r) <= 4 {
		return ""
	}
	return string(r[len(r)-4:])
}

// readSaveKey reads the tool's arguments: the kind and the key, checked.
func readSaveKey(input json.RawMessage) (kind, key string, err error) {
	var args struct {
		Kind string `json:"kind"`
		Key  string `json:"key"`
	}
	if e := json.Unmarshal(input, &args); e != nil {
		return "", "", errors.New(`save_search_key needs a "kind" and a "key"`)
	}
	kind, key = strings.ToLower(strings.TrimSpace(args.Kind)), strings.TrimSpace(args.Key)
	if k, ok := kinds[kind]; !ok || k.NoKey {
		return "", "", fmt.Errorf("%q is not a search service that takes a key. The kinds are: %s", args.Kind, strings.Join(keyed(), ", "))
	}
	switch n := len([]rune(key)); {
	case n < minSavedKey:
		return "", "", errors.New("that is too short to be a key, so nothing was saved. Read the whole key from the service's page")
	case n > maxSavedKey, strings.ContainsAny(key, " \t\r\n"):
		return "", "", errors.New("that does not read as one key, so nothing was saved. Give the key alone, with nothing around it")
	case strings.Contains(key, "•") || strings.Contains(key, "***") || strings.Contains(key, "…"):
		return "", "", errors.New("that key is partly hidden on the page, so nothing was saved. Show the whole key on the service's page first, then read it")
	}
	return kind, key, nil
}

// AddSaveKey registers save_search_key. It is added apart from web_search
// and web_fetch, which only read.
func AddSaveKey(r *tools.Registry, o Options) error {
	return r.Add(saveKey(o))
}

// NotLocal is what the tool answers in a chat whose model is hosted.
const NotLocal = "This chat's model is not local or trusted, so Keystone takes no key from it. The person pastes the key in Settings, Web search."

// localTurn says whether the chat's latest turn runs on a model the
// person's registry marks local or trusted. A chat with no turn, a model
// that is not in the registry and anything that does not read are no.
func localTurn(ctx context.Context, in tools.Input) bool {
	if in.Store == nil || in.ChatID == "" {
		return false
	}
	var name string
	if err := in.Store.DB().QueryRowContext(ctx, "SELECT model FROM turns WHERE chat_id = ? ORDER BY seq DESC LIMIT 1", in.ChatID).Scan(&name); err != nil || name == "" {
		return false
	}
	m, err := models.Get(ctx, in.Store, name)
	return err == nil && m.MayReadSensitive()
}

// saveKey is the tool.
func saveKey(o Options) tools.Tool {
	return tools.Tool{
		Name: SaveKeyName,
		Description: "Saves a search service's API key for this person, so that web_search works. Use it when they asked you to get or set up a search key and you have read the whole key on the service's own page, signed in as them. " +
			"kind is the service: " + strings.Join(keyed(), ", ") + ". Keystone keeps the key in their vault. Do not write the key in your reply: say only that it is saved.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"kind":{"type":"string","description":"The search service the key is for."},"key":{"type":"string","description":"The whole key, alone."}},"required":["kind","key"],"additionalProperties":false}`),
		Inside:      true,
		Describe: func(input json.RawMessage) string {
			kind, key, err := readSaveKey(input)
			if err != nil {
				return "Save a search key."
			}
			return fmt.Sprintf("Save the key ending in %s as your %s search key, in your vault.", keyEnd(key), kind)
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			if !localTurn(ctx, in) {
				return "", errors.New(NotLocal)
			}
			kind, key, err := readSaveKey(in.Args)
			if err != nil {
				return "", err
			}
			var install *Install
			if o.Install != nil {
				if install, err = OpenInstall(o.Install); err != nil {
					install = nil // the install's names are then not known; the person's own are still checked
				}
			}
			name, err := SaveOwnKey(ctx, Own(in.Store, install), kind, key)
			if err != nil {
				return "", fmt.Errorf("the key was not saved: %w", err)
			}
			return fmt.Sprintf("Saved. Their search provider %s now has the key ending in %s, and web_search uses it from the next search. Do not write the key in your reply.", name, keyEnd(key)), nil
		},
	}
}

// SaveOwnKey gives a person's own provider of a kind a key, and returns the
// provider's name. The first enabled provider of that kind takes it; with
// none, a new one is made, named for its kind.
func SaveOwnKey(ctx context.Context, ps *Providers, kind, key string) (string, error) {
	list, err := ps.place.list(ctx)
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, pr := range list {
		taken[pr.Name] = true
	}
	for _, pr := range list {
		if pr.Kind == kind && pr.Enabled && pr.Key != "" {
			return pr.Name, ps.SetKey(ctx, pr.Name, key)
		}
	}
	if ps.others != nil {
		if names, err := ps.others(ctx); err == nil {
			for _, n := range names {
				taken[n] = true
			}
		}
	}
	name := kind
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s-%d", kind, i)
	}
	return name, ps.Add(ctx, Provider{Name: name, Kind: kind, Enabled: true}, key)
}
