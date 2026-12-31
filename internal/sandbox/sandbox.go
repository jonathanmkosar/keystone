// Package sandbox runs code a model wrote, where it reaches only what the
// run was given (P25-01, docs/architecture/sandbox.md).
//
// Two walls stand round it. The code is JavaScript in QuickJS, which is itself
// a WebAssembly module: it has no files, no network, no processes and no
// environment, because nothing gives it any, and a fault in the engine stays
// in the module's own memory. And the engine runs in a helper process, started
// for one run with an empty environment, killed at the end of its time. On a
// Mac the system's own sandbox holds the helper too.
//
// The code reads the files it was given, prints, saves text and calls the
// tools it was given. A call comes back to this process, where the caller
// (internal/turn) puts it through the same rule as any other call.
package sandbox

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"time"
)

// Command is the hidden command of the Keystone binary that is the helper.
const Command = "run-code"

// Options are the limits, all settings of the agents lane (code.*).
type Options struct {
	Time     time.Duration // code.time: how long one run may take, its tool calls with it
	Memory   int           // code.memory_mb, in bytes
	MaxPrint int           // code.print_max: the most bytes it prints or returns
	MaxSave  int           // code.save_max_mb, in bytes
	AtOnce   int           // code.at_once: how many runs there are at a time, for everyone
	// Program is the Keystone binary. Empty means the one that runs.
	Program string
}

// Job is one run.
type Job struct {
	Code  string
	Files map[string]string // what read gives, by name
	Tools []string          // the tools call may name
	// Call runs one tool call. Nil means there are none.
	Call func(ctx context.Context, tool string, input json.RawMessage) (string, error)
}

// File is text the code saved.
type File struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Result is how a run ended. Error is the code's, in words for its writer.
type Result struct {
	Printed  string `json:"printed,omitempty"`
	Returned string `json:"returned,omitempty"`
	Saved    []File `json:"saved,omitempty"`
	Error    string `json:"error,omitempty"`
	Cut      bool   `json:"cut,omitempty"`
	Millis   int64  `json:"millis"`
}

// Runner runs jobs, so many at a time.
type Runner struct {
	o     Options
	slots chan struct{}
}

// New returns a runner.
func New(o Options) (*Runner, error) {
	if o.Time <= 0 || o.Memory < 1<<20 || o.MaxPrint < 1 || o.MaxSave < 1 || o.AtOnce < 1 {
		return nil, errors.New("sandbox: every code.* limit must be more than nothing")
	}
	if o.Program == "" {
		p, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("sandbox: %w", err)
		}
		o.Program = p
	}
	return &Runner{o: o, slots: make(chan struct{}, o.AtOnce)}, nil
}

// Time is the longest one run may take.
func (r *Runner) Time() time.Duration { return r.o.Time }

const macSandbox = "/usr/bin/sandbox-exec"

// profile is the Mac's second wall: the helper reads its own program and the
// system's libraries, and writes, connects and starts nothing.
const profile = `(version 1)(allow default)(deny network*)(deny file-write*)(deny process-fork)(deny mach-lookup)(deny appleevent-send)` +
	`(deny file-read* (subpath "/Users") (subpath "/Volumes") (subpath "/private/var") (subpath "/private/tmp") (subpath "/Library/Keychains"))` +
	`(allow file-read* (literal (param "PROGRAM")))`

func (r *Runner) command(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, r.o.Program, Command)
	if runtime.GOOS == "darwin" {
		if _, err := os.Stat(macSandbox); err == nil {
			cmd = exec.CommandContext(ctx, macSandbox, "-D", "PROGRAM="+r.o.Program, "-p", profile, r.o.Program, Command)
		}
	}
	cmd.Env = []string{} // nothing of the server's: no key, no path
	cmd.Dir = os.TempDir()
	if runtime.GOOS != "windows" {
		cmd.Dir = "/"
	}
	return cmd
}

// Run runs a job and says how it ended. An error is Keystone's own: the code
// was not run, or its helper broke. What the code did wrong is in the Result.
func (r *Runner) Run(ctx context.Context, j Job) (Result, error) {
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	// The engine stops the code at its time. The helper is killed a little
	// later, whatever it does.
	ctx, cancel := context.WithTimeout(ctx, r.o.Time+5*time.Second)
	defer cancel()
	cmd := r.command(ctx)
	in, err := cmd.StdinPipe()
	if err != nil {
		return Result{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("sandbox: the helper did not start: %w", err)
	}
	defer func() {
		in.Close()
		cancel()
		cmd.Wait()
	}()
	res, err := r.talk(ctx, j, in, out)
	if err != nil && ctx.Err() != nil {
		return Result{Error: fmt.Sprintf("it ran longer than %s and was stopped", r.o.Time)}, nil
	}
	return res, err
}

func (r *Runner) talk(ctx context.Context, j Job, in io.Writer, out io.Reader) (Result, error) {
	write, rd := json.NewEncoder(in), bufio.NewReader(out)
	if err := write.Encode(job{Code: j.Code, Files: j.Files, Tools: j.Tools, Millis: int(r.o.Time.Milliseconds()), Memory: r.o.Memory, MaxPrint: r.o.MaxPrint, MaxSave: r.o.MaxSave}); err != nil {
		return Result{}, fmt.Errorf("sandbox: the helper took no work: %w", err)
	}
	for {
		var l line
		if err := readLine(rd, &l); err != nil {
			return Result{}, fmt.Errorf("sandbox: the helper broke off: %w", err)
		}
		if l.Done != nil {
			return *l.Done, nil
		}
		// Asked again on this side: the helper's word is not taken for it.
		var got line
		if j.Call == nil || !slices.Contains(j.Tools, l.Call) {
			got.Error = fmt.Sprintf("the tool %s was not given to this code", l.Call)
		} else if text, err := j.Call(ctx, l.Call, l.Input); err != nil {
			got.Error = err.Error()
		} else {
			got.Text = text
		}
		if got.Error == "" && got.Text == "" {
			got.Text = " "
		}
		if err := write.Encode(got); err != nil {
			return Result{}, fmt.Errorf("sandbox: the helper broke off: %w", err)
		}
	}
}
