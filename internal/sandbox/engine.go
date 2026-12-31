package sandbox

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/fastschema/qjs"
)

// job is what the server sends the helper: one line, first.
type job struct {
	Code     string            `json:"code"`
	Files    map[string]string `json:"files"`
	Tools    []string          `json:"tools"`
	Millis   int               `json:"millis"`
	Memory   int               `json:"memory"`
	MaxPrint int               `json:"max_print"`
	MaxSave  int               `json:"max_save"`
}

// line is every later line, both ways: a call and its answer, or the end.
type line struct {
	Call  string          `json:"call,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
	Text  string          `json:"text,omitempty"`
	Error string          `json:"error,omitempty"`
	Done  *Result         `json:"done,omitempty"`
}

// maxLine is the longest line either side reads. A line holds every file of a run.
const maxLine = 256 << 20

// prelude is what the code finds there. It is all it finds: the engine has no
// files, no network, no clock but the time, and nothing of the machine's.
const prelude = `(() => {
  const host = globalThis.__host;
  delete globalThis.__host;
  const show = (v) => typeof v === "string" ? v : v instanceof Error ? String(v) : typeof v === "object" && v !== null ? (() => { try { return JSON.stringify(v, null, 1) } catch { return String(v) } })() : String(v);
  const ask = (kind, a, b) => { const got = JSON.parse(host(kind, a, b)); if (got.error) throw new Error(got.error); return got.text ?? "" };
  const log = (...all) => { ask("print", all.map(show).join(" ")) };
  globalThis.console = { log, info: log, warn: log, error: log, debug: log };
  globalThis.print = log;
  globalThis.read = (name) => ask("read", String(name));
  globalThis.files = () => JSON.parse(ask("files", ""));
  globalThis.save = (name, text) => { ask("save", String(name), show(text)) };
  globalThis.call = (tool, input) => ask("call", String(tool), JSON.stringify(input ?? {}));
  globalThis.__show = show;
})()`

// Serve is the helper's side: it reads one job, runs its code and writes how
// it ended. It is the whole of the hidden command run-code.
func Serve(in io.Reader, out io.Writer) error {
	rd := bufio.NewReader(in)
	write := json.NewEncoder(out)
	var j job
	if err := readLine(rd, &j); err != nil {
		return err
	}
	res := runJob(j, func(tool string, input json.RawMessage) (string, error) {
		if err := write.Encode(line{Call: tool, Input: input}); err != nil {
			return "", err
		}
		var got line
		if err := readLine(rd, &got); err != nil {
			return "", err
		}
		if got.Error != "" {
			return "", errors.New(got.Error)
		}
		return got.Text, nil
	})
	return write.Encode(line{Done: &res})
}

func readLine(rd *bufio.Reader, into any) error {
	var b []byte
	for {
		part, err := rd.ReadSlice('\n')
		b = append(b, part...)
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
		if len(b) > maxLine {
			return errors.New("sandbox: a line is too long")
		}
	}
	return json.Unmarshal(b, into)
}

// runJob runs the code in an engine of its own.
func runJob(j job, call func(string, json.RawMessage) (string, error)) (res Result) {
	var printed strings.Builder
	saved := 0
	defer func() {
		if p := recover(); p != nil {
			res.Error = "the code broke the engine it ran in"
		}
		res.Printed = printed.String()
	}()
	rt, err := qjs.New(qjs.Option{DisableFilesystem: true, MemoryLimit: j.Memory, MaxExecutionTime: j.Millis, Stdout: io.Discard, Stderr: io.Discard})
	if err != nil {
		return Result{Error: "the engine did not start"}
	}
	defer rt.Close()

	granted := map[string]bool{}
	for _, t := range j.Tools {
		granted[t] = true
	}
	host := func(kind, a, b string) (string, error) {
		switch kind {
		case "print":
			if printed.Len()+len(a) > j.MaxPrint {
				if !res.Cut {
					printed.WriteString(strings.ToValidUTF8(a[:max(0, j.MaxPrint-printed.Len())], ""))
				}
				res.Cut = true
				return "", nil
			}
			printed.WriteString(a + "\n")
			return "", nil
		case "files":
			names := []string{}
			for n := range j.Files {
				names = append(names, n)
			}
			b, _ := json.Marshal(names)
			return string(b), nil
		case "read":
			text, ok := j.Files[a]
			if !ok {
				return "", fmt.Errorf("%q was not given to this code: name it in files", a)
			}
			return text, nil
		case "save":
			if saved += len(b); saved > j.MaxSave {
				return "", errors.New("what this code saves is too large")
			}
			for i := range res.Saved {
				if res.Saved[i].Name == a {
					res.Saved[i].Text = b
					return "", nil
				}
			}
			res.Saved = append(res.Saved, File{Name: a, Text: b})
			return "", nil
		case "call":
			if !granted[a] {
				return "", fmt.Errorf("the tool %s was not given to this code: name it in tools", a)
			}
			return call(a, json.RawMessage(b))
		}
		return "", errors.New("there is no such thing here")
	}
	rt.Context().SetFunc("__host", func(this *qjs.This) (*qjs.Value, error) {
		var args [3]string
		for i, v := range this.Args() {
			if i < len(args) && !v.IsUndefined() {
				args[i] = v.String()
			}
		}
		text, err := host(args[0], args[1], args[2])
		got := line{Text: text}
		if err != nil {
			got = line{Error: err.Error()}
		}
		b, _ := json.Marshal(got)
		return this.Context().NewString(string(b)), nil
	})
	if v, err := rt.Eval("keystone.js", qjs.Code(prelude)); err != nil {
		return Result{Error: "the engine did not start"}
	} else {
		v.Free()
	}
	began := time.Now()
	// In a function, so that return and await both work. The code starts on the first line, so a line in an error is its own.
	v, err := rt.Eval("code.js", qjs.Code("const __out = await (async () => { "+j.Code+"\n})(); __out === undefined ? '' : __show(__out)"), qjs.FlagAsync())
	res.Millis = time.Since(began).Milliseconds()
	if err != nil {
		res.Error = plainError(err.Error(), j)
		return res
	}
	defer v.Free()
	res.Returned = v.String()
	if len(res.Returned) > j.MaxPrint {
		res.Returned, res.Cut = strings.ToValidUTF8(res.Returned[:j.MaxPrint], ""), true
	}
	return res
}

// plainError says why code ended, in words its writer can act on.
func plainError(s string, j job) string {
	switch {
	case strings.Contains(s, "InternalError: interrupted"):
		return fmt.Sprintf("it ran longer than %s and was stopped", time.Duration(j.Millis)*time.Millisecond)
	case strings.Contains(s, "InternalError: out of memory"):
		return fmt.Sprintf("it needed more than %d MB of memory and was stopped", j.Memory>>20)
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[:min(len(lines), 6)], "\n")
}
