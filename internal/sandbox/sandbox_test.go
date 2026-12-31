package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test's own binary is the helper, as Keystone's is.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == Command {
		if err := Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "try" { // what a helper that was taken over could do
		_, err := os.ReadFile(os.Args[2])
		if err == nil {
			os.Stdout.WriteString("read ")
		}
		if os.WriteFile(os.Args[2]+".new", nil, 0o600) == nil {
			os.Stdout.WriteString("written")
		}
		return
	}
	os.Exit(m.Run())
}

func runner(t *testing.T, change func(*Options)) *Runner {
	t.Helper()
	o := Options{Time: 20 * time.Second, Memory: 64 << 20, MaxPrint: 2000, MaxSave: 1 << 20, AtOnce: 4}
	if change != nil {
		change(&o)
	}
	r, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCodeReadsPrintsSavesAndReturns(t *testing.T) {
	res, err := runner(t, nil).Run(context.Background(), Job{
		Code:  "const rows = read('jars.csv').split('\\n').map(l => l.split(','))\nconsole.log(files(), rows.length)\nsave('sum.md', '# Jars')\nsave('sum.md', '# Jars again')\nawait null\nreturn {jars: rows.reduce((n, r) => n + Number(r[1]), 0)} // the sum",
		Files: map[string]string{"jars.csv": "plum,3\nfig,4"},
	})
	if err != nil || res.Error != "" {
		t.Fatal(err, res.Error)
	}
	if res.Printed != "[\n \"jars.csv\"\n] 2\n" || res.Returned != "{\n \"jars\": 7\n}" || len(res.Saved) != 1 || res.Saved[0] != (File{"sum.md", "# Jars again"}) {
		t.Fatalf("%+v", res)
	}
}

func TestCodeReachesNothingItWasNotGiven(t *testing.T) {
	t.Setenv("KEYSTONE_TRY", "a secret")
	r := runner(t, func(o *Options) { o.Time = 2 * time.Second })
	for code, want := range map[string]string{
		`return read("/etc/hosts")`:                                          "was not given to this code",
		`return call("list_chats", {})`:                                      "was not given to this code",
		`const std = await import("std"); return std.getenv("KEYSTONE_TRY")`: "could not load module",
		`const os = await import("os"); return os.readdir("/")`:              "could not load module",
		`return await fetch("http://127.0.0.1:9080")`:                        "fetch is not defined",
		`return process.env`:                                                 "process is not defined",
		`return __host("read", "x")`:                                         "__host is not defined",
		`while (true) {}`:                                                    "ran longer than 2s",
		`return /(a+)+$/.test("a".repeat(50) + "b")`:                         "ran longer than 2s",
		`const a = []; while (true) a.push(new Array(1e5).fill(7))`:          "more than 64 MB",
		`function f() { f() } f()`:                                           "call stack",
		`save("big", "x".repeat(2e6))`:                                       "too large",
		`throw new Error("no jars")`:                                         "Error: no jars",
		`})(); return 1; (async () => {`:                                     "SyntaxError",
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			res, err := r.Run(context.Background(), Job{Code: code})
			if err != nil || !strings.Contains(res.Error, want) {
				t.Errorf("err %v, result %+v, want an error with %q", err, res, want)
			}
		})
	}
}

func TestAToolIsCalledOnlyWhenGiven(t *testing.T) {
	var got string
	res, err := runner(t, nil).Run(context.Background(), Job{
		Code:  `console.log(call("tides", {day: 3})); try { call("tides", {day: 4}) } catch (e) { console.log(e.message) } console.log(call("tides", {day: 5}).length)`,
		Tools: []string{"tides"},
		Call: func(_ context.Context, tool string, input json.RawMessage) (string, error) {
			got += tool + string(input)
			if strings.Contains(string(input), "4") {
				return "", errors.New("no table for that day")
			}
			if strings.Contains(string(input), "5") {
				return "", nil
			}
			return "high at noon", nil
		},
	})
	if err != nil || res.Printed != "high at noon\nno table for that day\n1\n" || got != `tides{"day":3}tides{"day":4}tides{"day":5}` {
		t.Fatal(err, res, got)
	}
}

func TestPrintingIsCutAndAStopIsAStop(t *testing.T) {
	r := runner(t, nil)
	res, err := r.Run(context.Background(), Job{Code: `for (let i = 0; i < 1e5; i++) console.log("ééé", i)`})
	if err != nil || !res.Cut || len(res.Printed) > 2000 || !strings.HasPrefix(res.Printed, "ééé 0\n") {
		t.Fatal(err, res.Cut, len(res.Printed))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	began := time.Now()
	r.Run(ctx, Job{Code: `while (true) {}`})
	if took := time.Since(began); took > 3*time.Second {
		t.Fatal("a stopped run went on for", took)
	}
}

// The second wall, on a Mac: a helper that was taken over reads and writes nothing of the person's.
func TestTheHelperItselfIsHeld(t *testing.T) {
	if _, err := os.Stat(macSandbox); err != nil {
		t.Skip("this machine has no sandbox-exec")
	}
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	program, _ := filepath.EvalSymlinks(os.Args[0])
	open, err := exec.Command(program, "try", file).Output()
	if err != nil || string(open) != "read written" {
		t.Fatal("without the wall it should reach the file:", string(open), err)
	}
	os.Remove(file + ".new")
	held, err := exec.Command(macSandbox, "-D", "PROGRAM="+program, "-p", profile, program, "try", file).Output()
	if err != nil || string(held) != "" {
		t.Fatalf("held, it did %q, %v", held, err)
	}
	if cmd := runner(t, nil).command(context.Background()); len(cmd.Env) != 0 || cmd.Env == nil || cmd.Path != macSandbox {
		t.Fatal("the helper is not started held:", cmd.Path, cmd.Env)
	}
}
