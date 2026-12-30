package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"keystone/internal/adapters"
	keystoneapi "keystone/internal/api"
	"keystone/internal/app"
	"keystone/internal/installsettings"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/waymarksweb"
	"keystone/settings"
	"keystone/web"
)

// handler serves the API under /api/ and, everywhere else, the web
// interface that is compiled into the binary. With no API it serves the
// page alone.
func handler(api http.Handler) http.Handler {
	files := http.FileServerFS(web.Files())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'")
		h.Set("Permissions-Policy", "microphone=(self)")  // dictation, from Keystone's own pages only (decision 0500)
		h.Add("Permissions-Policy", "geolocation=(self)") // location per message, on a tap, from Keystone's own pages only (decision 0602)
		if api != nil && (under(r.URL.Path, "/api") || under(r.URL.Path, waymarksweb.Base)) {
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// The interface routes in the browser, so a path that is not a file,
		// such as /chats, is the page itself (decision 0071). A path under
		// /api never reaches here when there is an API, and is never the page.
		if r.URL.Path == "/" || isRoute(r.URL.Path) {
			page, err := versionedPage()
			if err != nil {
				http.Error(w, "the page is missing from this build", http.StatusInternalServerError)
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Cache-Control", "no-cache")
			if r.Method == http.MethodGet {
				w.Write(page)
			}
			return
		}
		// A file under /assets has its content's hash in its name, so a browser
		// may keep it for good. Every other file keeps its name from build to
		// build (keystone.css, theme.js, mark.svg), so a browser must ask again
		// each time, and an ETag of its content lets it keep its copy when
		// nothing changed. Without this a phone kept an old stylesheet after a
		// release (November 27, 2026).
		// The page names those files with their content's version
		// (/keystone.css?v=...), so a release reaches every browser and every
		// cache between, even one that keeps a file it was told to ask about
		// again: the new page names a new address. A request with the current
		// version may be kept for good, as a file under /assets is.
		tag, tagged := etagOf(r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/assets/") || (tagged && r.URL.Query().Get("v") == strings.Trim(tag, `"`)) {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		if tagged {
			h.Set("ETag", tag)
		}
		files.ServeHTTP(w, r)
	})
}

// under reports whether a path is at one, or beneath it. It is how the API's paths and
// those of the Waymarks Keystone runs (P12-06) are told from its own page's.
func under(p, at string) bool { return p == at || strings.HasPrefix(p, at+"/") }

var (
	pageOnce  sync.Once
	pageBytes []byte
	pageErr   error
)

// versionedPage returns index.html with each file beside it that keeps its
// name from build to build (keystone.css, theme.js, mark.svg) named with
// its content's version, as "/keystone.css?v=<version>". The built files
// are compiled in, so it is worked out once.
func versionedPage() ([]byte, error) {
	pageOnce.Do(func() {
		b, err := fs.ReadFile(web.Files(), "index.html")
		if err != nil {
			pageErr = err
			return
		}
		entries, err := fs.ReadDir(web.Files(), ".")
		if err != nil {
			pageErr = err
			return
		}
		s := string(b)
		for _, e := range entries {
			if e.IsDir() || e.Name() == "index.html" {
				continue
			}
			tag, ok := etagOf(e.Name())
			if !ok {
				continue
			}
			s = strings.ReplaceAll(s, `"/`+e.Name()+`"`, `"/`+e.Name()+`?v=`+strings.Trim(tag, `"`)+`"`)
		}
		pageBytes = []byte(s)
	})
	return pageBytes, pageErr
}

// etags holds the ETag of each built file, worked out once from its bytes.
var etags sync.Map

// etagOf returns the ETag of the built file a path names, or false when
// there is no such file.
func etagOf(p string) (string, bool) {
	name := strings.TrimPrefix(path.Clean("/"+p), "/")
	if name == "" {
		name = "index.html"
	}
	if tag, ok := etags.Load(name); ok {
		return tag.(string), true
	}
	b, err := fs.ReadFile(web.Files(), name)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(b)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	etags.Store(name, tag)
	return tag, true
}

// isRoute reports whether a request path is a route of the interface and
// not a file: it is not the root, has no file extension, is not under /api,
// and names no file in the built interface. A missing file stays a 404.
func isRoute(p string) bool {
	name := strings.TrimPrefix(path.Clean("/"+p), "/")
	if name == "" || path.Ext(name) != "" || name == "api" || strings.HasPrefix(name, "api/") {
		return false
	}
	_, err := fs.Stat(web.Files(), name)
	return err != nil
}

// setting returns the shipped value of a setting.
func setting(reg []settings.Setting, key string) (string, error) {
	s, ok := settings.Lookup(reg, key)
	if !ok {
		return "", fmt.Errorf("the %s setting is missing from the registry", key)
	}
	return s.Default, nil
}

func runServe(args []string, out, errw io.Writer) int {
	reg, err := settings.Registry()
	if err != nil {
		fmt.Fprintln(errw, "keystone: the settings registry is broken:", err)
		return 1
	}
	fail := func(err error) int {
		fmt.Fprintln(errw, "keystone:", err)
		return 1
	}
	defAddress, err := setting(reg, "server.address")
	if err != nil {
		return fail(err)
	}
	defData, err := setting(reg, "data.dir")
	if err != nil {
		return fail(err)
	}
	keeper, err := setting(reg, "secrets.keeper")
	if err != nil {
		return fail(err)
	}
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	fl.SetOutput(errw)
	address := fl.String("address", defAddress, "the address and port to listen on")
	data := fl.String("data", defData, "the data folder; a relative folder is read from where keystone is started")
	// --keeper, as tools/tenant has it: where an install with no master key
	// yet keeps one. An install that has one keeps it where keystone.json
	// says. The smoke test starts its candidate with a key file of its own,
	// so a build is tried without this machine's key store (decision 1028).
	fl.StringVar(&keeper, "keeper", keeper, "where an install with no master key yet keeps one: system or file")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if keeper != "system" && keeper != "file" {
		fmt.Fprintln(errw, "keystone: --keeper is system or file")
		return 2
	}

	api, stopWork, err := openAPI(*data, keeper, errw)
	if err != nil {
		return fail(err)
	}
	defer endWork(stopWork)
	// The install's own server.address, set by the admin (P15-03), when
	// --address was not given: openAPI has read keystone.json by now.
	if !flagGiven(fl, "address") {
		if *address, err = installedSetting("server.address"); err != nil {
			return fail(err)
		}
	}
	// server.also_address: a second address, such as the home network's,
	// served beside the first (decision 1020).
	also, err := installedSetting("server.also_address")
	if err != nil {
		return fail(err)
	}
	// Ctrl+C, and the request to end that macOS and Linux send a program at
	// sign-out, at shutdown and from kill: both close the connections first.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx, *address, also, handler(api), out); err != nil {
		return fail(err)
	}
	return 0
}

// openAPI opens the data folder and returns the API's handler for it, with
// the shipped settings. keeper is the secrets.keeper setting: the tenant
// package reads no setting, so the server tells it where an install with
// no master key yet keeps one. The server's own log goes to log.
func openAPI(dataDir, keeper string, log io.Writer) (http.Handler, func(), error) {
	return openAPIWith(dataDir, nil, keeper, log)
}

// workGrace is how long the server's own work has to end once its
// connections are closed. The release script ends a server that is still
// there ten seconds after it was asked to stop, and closing the connections
// may take five of them.
const workGrace = 4 * time.Second

// endWork stops the server's work and waits for it, workGrace at most. What
// a stop cuts short goes on at the next start, as after a stop with no
// warning.
func endWork(stop func()) {
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(workGrace):
	}
}

// openAPIWith is openAPI with k as the keeper of the install master key
// when it is not nil. Tests pass one held in memory, so that sealing a
// person at start (P15-06) never touches this machine's key store. They
// also call the function it returns, which stops the work the server
// started and waits for it, before the data folder is removed.
func openAPIWith(dataDir string, k secrets.Keeper, keeper string, log io.Writer) (http.Handler, func(), error) {
	in, err := tenant.OpenWithKeeper(dataDir, k)
	if err != nil {
		return nil, nil, err
	}
	in.NewInstallKeeper(keeper)
	if err := encryptAtStart(in, dataDir, log); err != nil { // P15-06: atrest.go
		return nil, nil, err
	}
	// The install's own setting values in keystone.json, before any setting is read (P15-03).
	if err := installsettings.Load(in); err != nil {
		return nil, nil, err
	}
	c, err := app.Defaults()
	if err != nil {
		return nil, nil, err
	}
	reg, err := settings.Registry()
	if err != nil {
		return nil, nil, err
	}
	set, err := adapters.Real(reg)
	if err != nil {
		return nil, nil, err
	}
	c.Install, c.Log, c.Adapters = in, log, set
	app.SeedBuiltins(c) // P7-11: weather for everyone, when the install has none
	return app.Open(c)
}

// serve listens on address and serves h until ctx is done. It prints the
// address it is really listening on, so a caller that asked for port 0
// learns the port. also, when it is not empty, is a second address served
// the same way (server.also_address, decision 1020). A second address that
// cannot be listened on is said in a line and left out: the first, which
// the tunnel and the watchdog use, keeps serving.
func serve(ctx context.Context, address, also string, h http.Handler, out io.Writer) error {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	srv := newServer(h)
	var srv2 *http.Server
	fmt.Fprintf(out, "Keystone is listening on http://%s\n", ln.Addr())

	failed := make(chan error, 2)
	go func() { failed <- srv.Serve(ln) }()
	if also = strings.TrimSpace(also); also != "" {
		if ln2, err := net.Listen("tcp", also); err != nil {
			fmt.Fprintf(out, "Keystone is not listening on %s as well: %v\n", also, err)
		} else {
			fmt.Fprintf(out, "Keystone is also listening on http://%s\n", ln2.Addr())
			// A server of its own, so each request that arrives here is
			// marked: the API holds the home network to less (decision
			// 1021, internal/api/localnet.go).
			srv2 = newServer(keystoneapi.LocalNetwork(h))
			go func() { failed <- srv2.Serve(ln2) }()
		}
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if srv2 != nil {
		if err := srv2.Shutdown(wait); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
	}
	if err := srv.Shutdown(wait); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// newServer is a server with Keystone's limits on a connection. It has no
// write timeout: a stream of server-sent events stays open. An idle
// connection is closed after two minutes and a request's headers are held
// to 64 KB, so a device that only holds connections open cannot keep the
// others out (decision 1021).
func newServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
}
