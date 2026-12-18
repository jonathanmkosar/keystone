// Command smoke asks a Keystone that is running the few questions that tell
// a working server from a broken one, in seconds. It is the test around a
// release (decision 1004): the new build is asked before it is live, and
// the live server straight after the switch.
//
//	go run ./tools/smoke -candidate bin/a/keystone.exe   a build, before it is live
//	go run ./tools/smoke -address 127.0.0.1:9080         the live server
//
// A candidate is started on a free port of this machine with a data folder
// of its own, made new and holding only the test tenant, so it never opens
// the live data; it is signed in to with the test tenant's invented
// password, and stopped again. The live server is asked only what needs no
// sign-in: smoke holds no person's password.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"keystone/internal/project"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
)

func main() {
	address := flag.String("address", "", "the address of a running server to ask, such as 127.0.0.1:9080")
	candidate := flag.String("candidate", "", "a built keystone binary to start on test data, ask, and stop")
	wait := flag.Duration("wait", 30*time.Second, "how long to wait for the server to answer at all")
	anyPage := flag.Bool("any-page", false, "do not ask that the page served is this checkout's web/dist")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: smoke -address <host:port> | -candidate <binary>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 || (*address == "") == (*candidate == "") {
		flag.Usage()
		os.Exit(2)
	}
	root, err := project.Root()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	script := ""
	if !*anyPage {
		if script, err = builtScript(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	start := time.Now()
	var steps []step
	what := "the server on " + *address
	if *candidate != "" {
		what = "the build " + *candidate
		run, stop, err := startCandidate(root, *candidate, *wait)
		if err != nil {
			fmt.Printf("FAIL  %-34s %v\n\nThe build did not start on test data.\n", "it starts", err)
			os.Exit(1)
		}
		defer stop()
		steps = append(noSignInSteps(run.client, script, *wait), signedInSteps(run.client, run.person)...)
		failed := runSteps(steps)
		stop()
		finish(what, len(steps), failed, start)
		return
	}
	if err := onThisMachine(*address); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	steps = noSignInSteps(newClient("http://"+*address), script, *wait)
	finish(what, len(steps), runSteps(steps), start)
}

func runSteps(steps []step) (failed int) {
	for _, s := range steps {
		began := time.Now()
		if err := s.run(); err != nil {
			failed++
			fmt.Printf("FAIL  %-34s %v\n", s.name, err)
			continue
		}
		fmt.Printf("ok    %-34s %s\n", s.name, time.Since(began).Round(time.Millisecond))
	}
	return failed
}

func finish(what string, total, failed int, start time.Time) {
	fmt.Printf("\n%d of %d smoke checks passed on %s in %s\n", total-failed, total, what, time.Since(start).Round(time.Millisecond))
	if failed > 0 {
		os.Exit(1)
	}
}

// onThisMachine refuses an address that is not this machine's own: smoke
// asks the server beside it and never reaches out (the offline check lists
// this folder on that understanding).
func onThisMachine(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%q is not a host and a port: %w", address, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("%s is not this machine: smoke asks only a server at a loopback address, such as 127.0.0.1:9080", address)
}

// candidateRun is a build started on test data: how to reach it and who
// may sign in.
type candidateRun struct {
	client *client
	person person
}

// person is the test tenant as the candidate knows it.
type person struct {
	ID, Name, Password string
}

// startCandidate makes a new data folder under the system's temporary
// folder, loads the test tenant into it, and starts the binary on it at a
// free port of this machine, from the checkout's folder as the live server
// is. stop ends the binary and removes the folder; it can be called twice.
//
// The candidate keeps its master key in a file in a profile folder of its
// own, beside its data folder, and not in this machine's key store. On
// macOS the key store keeps what it is given: a candidate on the system's
// keeper would make the install master key in the login keychain on a Mac
// that has none, and could not start where the keychain is locked
// (decision 1028).
func startCandidate(root, binary string, wait time.Duration) (candidateRun, func(), error) {
	none := func() {}
	if !filepath.IsAbs(binary) {
		binary = filepath.Join(root, binary)
	}
	if _, err := os.Stat(binary); err != nil {
		return candidateRun{}, none, err
	}
	dir, err := os.MkdirTemp("", "keystone-smoke-")
	if err != nil {
		return candidateRun{}, none, err
	}
	data, profile := filepath.Join(dir, "data"), filepath.Join(dir, "profile")
	remove := func() {
		for i := 0; i < 20; i++ { // Windows lets go of a stopped program's files a moment later
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		remove()
		return candidateRun{}, none, err
	}
	who, err := loadTestPerson(data)
	if err != nil {
		remove()
		return candidateRun{}, none, fmt.Errorf("loading the test tenant: %w", err)
	}

	cmd := exec.Command(binary, "serve", "--address", "127.0.0.1:0", "--data", data, "--keeper", "file")
	cmd.Dir = root
	// Where each system looks for a person's profile, as verify's backup
	// check sets it: the key file is made under the candidate's own folder.
	cmd.Env = append(os.Environ(), "AppData="+profile, "XDG_CONFIG_HOME="+profile, "HOME="+profile)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		remove()
		return candidateRun{}, none, err
	}
	var said strings.Builder
	cmd.Stderr = &said
	if err := cmd.Start(); err != nil {
		remove()
		return candidateRun{}, none, err
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cmd.Process.Kill()
		cmd.Wait()
		remove()
	}
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		first <- line
	}()
	var line string
	select {
	case line = <-first:
	case <-time.After(wait):
		stop()
		return candidateRun{}, none, fmt.Errorf("the build did not say where it listens within %s: %s", wait, strings.TrimSpace(said.String()))
	}
	base, ok := listensAt(line)
	if !ok {
		stop()
		return candidateRun{}, none, fmt.Errorf("the build did not say where it listens: %s %s", strings.TrimSpace(line), strings.TrimSpace(said.String()))
	}
	return candidateRun{client: newClient(base), person: who}, stop, nil
}

// listensAt reads the address out of the line a server prints as it starts.
func listensAt(line string) (string, bool) {
	i := strings.Index(line, "http://")
	if i < 0 {
		return "", false
	}
	base := strings.TrimRight(strings.TrimSpace(line[i:]), "/")
	if j := strings.IndexAny(base, " \t"); j >= 0 {
		base = base[:j]
	}
	return base, base != "http:"
}

// loadTestPerson loads the shipped test tenant into a data folder, as
// `tools/tenant test` does.
func loadTestPerson(data string) (person, error) {
	in, err := tenant.Open(data)
	if err != nil {
		return person{}, err
	}
	fx, err := testtenant.Shipped()
	if err != nil {
		return person{}, err
	}
	o, err := testtenant.DefaultOptions()
	if err != nil {
		return person{}, err
	}
	res, err := testtenant.Load(in, fx, o)
	if err != nil {
		return person{}, err
	}
	return person{ID: res.Tenant.ID, Name: res.Tenant.Name, Password: fx.Password}, nil
}

// builtScript is the name of the script this checkout's built page loads:
// the one a server built from this checkout serves.
func builtScript(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "web", "dist", "index.html"))
	if err != nil {
		return "", fmt.Errorf("this checkout's built page could not be read: %w", err)
	}
	name, ok := pageScript(string(raw))
	if !ok {
		return "", fmt.Errorf("web/dist/index.html names no script under /assets")
	}
	return name, nil
}
