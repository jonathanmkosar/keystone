package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"keystone/internal/artifacts"
	"keystone/internal/audit"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/uploads"
)

// ToolName is the tool a model runs code with.
const ToolName = "run_code"

// ReadOptions reads the code.* settings.
func ReadOptions(get func(key string) (string, bool)) (Options, error) {
	var o Options
	number := func(key string, times int, into *int) error {
		v, ok := get(key)
		if !ok {
			return fmt.Errorf("the %s setting is missing", key)
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return fmt.Errorf("%s must be 1 or more", key)
		}
		*into = n * times
		return nil
	}
	v, ok := get("code.time")
	if !ok {
		return o, errors.New("the code.time setting is missing")
	}
	var err error
	if o.Time, err = time.ParseDuration(v); err != nil || o.Time <= 0 {
		return o, errors.New("code.time must be longer than nothing")
	}
	return o, errors.Join(number("code.memory_mb", 1<<20, &o.Memory), number("code.print_max", 1, &o.MaxPrint),
		number("code.save_max_mb", 1<<20, &o.MaxSave), number("code.at_once", 1, &o.AtOnce))
}

const description = "Run JavaScript you write, to count, compute, sort or convert exactly, or to loop over many things. Use it instead of working out numbers yourself. " +
	"It is sealed off: no network, disk or imports, only what you name. " +
	"In it, read(name) gives the text of one of files, print(...) shows you something, save(name, text) keeps a file for the person, " +
	"and call(tool, input) returns the text of one of tools, which must be tools that only read. You see what it prints and returns, so print the answer and not the data."

type toolArgs struct {
	What  string   `json:"what"`
	Code  string   `json:"code"`
	Files []string `json:"files"`
	Tools []string `json:"tools"`
}

// Add registers run_code. It changes nothing outside Keystone: what it saves
// is an artifact, and what it calls goes through the same rule as any other
// call and may only read. So it says ReadOnly, and runs without asking unless
// the person sets it to ask or never (decision 1123).
func Add(r *tools.Registry, o Options, ao artifacts.Options) error {
	run, err := New(o)
	if err != nil {
		return err
	}
	return r.Add(tools.Tool{
		Name:        ToolName,
		Description: description,
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"what":{"type":"string","description":"What the code does, in a few words the person reads, such as: Adding up the jars on each shelf."},` +
			`"code":{"type":"string","description":"The JavaScript. return and await work at the top."},` +
			`"files":{"type":"array","items":{"type":"string"},"description":"The attached files and artifacts of this chat it may read, by name or id."},` +
			`"tools":{"type":"array","items":{"type":"string"},"description":"The names of the tools it may call. Leave out for none."}},` +
			`"required":["what","code"]}`),
		ReadOnly: true,
		Inside:   true, // what a call in it reads from outside is marked by that call
		Timeout:  o.Time + 10*time.Second,
		Describe: func(input json.RawMessage) string {
			var a toolArgs
			json.Unmarshal(input, &a)
			if a.What = strings.Join(strings.Fields(a.What), " "); a.What == "" {
				return "Run code, sealed off."
			}
			return fmt.Sprintf("Run code, sealed off: %s.", strings.TrimRight(a.What, "."))
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var a toolArgs
			if err := json.Unmarshal(in.Args, &a); err != nil || strings.TrimSpace(a.Code) == "" {
				return "", errors.New("the input does not read: give what and code, and files and tools as lists of names")
			}
			files := map[string]string{}
			for _, name := range a.Files {
				text, err := fileText(ctx, in.Store, in.ChatID, name)
				if err != nil {
					return "", err
				}
				files[name] = text
			}
			res, err := run.Run(ctx, Job{Code: a.Code, Files: files, Tools: a.Tools, Call: tools.CallerOf(ctx)})
			if err != nil {
				return "", errors.New("the code could not be run here")
			}
			return said(res, keep(ctx, in, ao, res.Saved))
		},
	})
}

// fileText is the text of one of the chat's own artifacts or uploads.
func fileText(ctx context.Context, s *tenant.Store, chatID, name string) (string, error) {
	made, err := artifacts.List(ctx, s, chatID)
	if err != nil {
		return "", errors.New("the chat's artifacts could not be read")
	}
	for i := len(made) - 1; i >= 0; i-- { // the newest of a name
		if a := made[i]; a.ID == name || strings.EqualFold(a.Title, name) {
			_, text, err := artifacts.Content(ctx, s, a.ID, a.Latest)
			if err != nil {
				return "", fmt.Errorf("the artifact %q could not be read", name)
			}
			return text, nil
		}
	}
	given, err := uploads.List(ctx, s, chatID)
	if err != nil {
		return "", errors.New("the chat's files could not be read")
	}
	var names []string
	for i := len(given) - 1; i >= 0; i-- {
		up := given[i]
		if up.ID == name || strings.EqualFold(up.Name, name) {
			if up.Kind != uploads.KindText && up.Text() == "" {
				return "", fmt.Errorf("%q has no text for code to read", name)
			}
			return up.Text(), nil
		}
		names = append(names, up.Name)
	}
	for _, a := range made {
		names = append(names, a.Title)
	}
	if len(names) == 0 {
		return "", fmt.Errorf("this chat has no file or artifact named %q: it has none", name)
	}
	return "", fmt.Errorf("this chat has no file or artifact named %q. It has: %s", name, strings.Join(names, ", "))
}

// kindOf is what an artifact with a file's name is drawn as.
func kindOf(name string) (artifacts.Kind, string) {
	switch ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), "."); ext {
	case "md", "markdown":
		return artifacts.KindMarkdown, ""
	case "html", "htm":
		return artifacts.KindHTML, ""
	case "svg":
		return artifacts.KindSVG, ""
	case "mmd":
		return artifacts.KindMermaid, ""
	case "":
		return artifacts.KindCode, "text"
	default:
		return artifacts.KindCode, ext
	}
}

// keep makes an artifact of each text the code saved, or a new version of the
// one the chat has by that name, and says so in a line each.
func keep(ctx context.Context, in tools.Input, ao artifacts.Options, saved []File) []string {
	var lines []string
	for _, f := range saved {
		made, _ := artifacts.List(ctx, in.Store, in.ChatID)
		id := ""
		for _, a := range made {
			if a.Title == f.Name {
				id = a.ID
			}
		}
		var a artifacts.Artifact
		var err error
		if id != "" {
			a, _, err = artifacts.Update(ctx, in.Store, ao, in.ChatID, id, artifacts.Change{Content: &f.Text}, audit.RequestID(ctx))
		} else {
			kind, language := kindOf(f.Name)
			a, _, err = artifacts.Create(ctx, in.Store, ao, in.ChatID, artifacts.Draft{Type: kind, Language: language, Title: f.Name, Content: f.Text}, audit.RequestID(ctx))
		}
		if err != nil {
			lines = append(lines, fmt.Sprintf("%q was not kept: %s", f.Name, strings.TrimPrefix(err.Error(), "artifacts: refused: ")))
			continue
		}
		lines = append(lines, fmt.Sprintf("Kept [%s](%s) for the person, artifact %s, version %d.", f.Name, artifacts.LinkOf(a.ID), a.ID, a.Latest))
	}
	return lines
}

// said is what the model reads of a run.
func said(res Result, kept []string) (string, error) {
	var parts []string
	if s := strings.TrimSpace(res.Printed); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(res.Returned); s != "" {
		parts = append(parts, "Returned: "+s)
	}
	if res.Cut {
		parts = append(parts, "[It printed more than is kept. Print less.]")
	}
	parts = append(parts, kept...)
	text := strings.Join(parts, "\n\n")
	if res.Error != "" {
		if text != "" {
			text = "\n\nBefore that:\n" + text
		}
		return "", fmt.Errorf("the code failed: %s%s", res.Error, text)
	}
	if text == "" {
		return "The code ran, and printed and returned nothing.", nil
	}
	return text, nil
}
