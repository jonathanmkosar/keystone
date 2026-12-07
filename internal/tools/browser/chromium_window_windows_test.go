//go:build windows

package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// A browser started with a window (decision 1023) against a real browser on
// this machine: it is a regular browser to a page, it is driven and read as
// the headless one is, and its window is on a desktop of its own: never on
// the person's screen, and never taking the keyboard from what they do.

var procEnumDesktopWindows = windows.NewLazySystemDLL("user32.dll").NewProc("EnumDesktopWindows")

// windowsOf counts the top-level windows of the processes in pids on a
// desktop, and how many of them are visible there. Desktop 0 is the one
// this test runs on: the person's own.
func windowsOf(desktop uintptr, pids map[uint32]bool) (all, visible int) {
	cb := syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(h, &pid)
		if pids[pid] {
			all++
			if windows.IsWindowVisible(h) {
				visible++
			}
		}
		return 1
	})
	if desktop == 0 {
		windows.EnumWindows(cb, nil)
	} else {
		procEnumDesktopWindows.Call(desktop, cb, 0)
	}
	return all, visible
}

// browserPids is the browser's process and every process it started: the
// processes in its job. A process's parent id is not asked, since Windows
// gives a finished process's id to a new one.
func browserPids(p *process) map[uint32]bool {
	pids := map[uint32]bool{uint32(p.proc.Pid): true}
	var list struct {
		Assigned, InList uint32
		IDs              [512]uintptr
	}
	const jobObjectBasicProcessIDList = 3
	if err := windows.QueryInformationJobObject(p.job, jobObjectBasicProcessIDList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil); err != nil {
		return pids
	}
	for _, id := range list.IDs[:min(int(list.InList), len(list.IDs))] {
		pids[uint32(id)] = true
	}
	return pids
}

// startReal starts the browser found on this machine, headless or with a
// window, with a site served on this machine only. The test is skipped
// where no browser is installed.
func startReal(t *testing.T, window bool) (*chromium, string) {
	t.Helper()
	program, err := FindProgram("")
	if errors.Is(err, ErrNoBrowser) {
		t.Skip("no Chromium-family browser is installed on this machine, so the real browser is not driven here")
	}
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/ferries" {
			fmt.Fprint(w, `<!doctype html><title>Ferries</title><h1>Ferries</h1><p>The evening ferry leaves at nine.</p>`)
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Harbour</title><h1>Harbour</h1><a href="/ferries">Ferries</a>`)
	}))
	t.Cleanup(srv.Close)
	profile := filepath.Join(t.TempDir(), guard.ProfileFolder)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	b, err := Chromium{}.Start(ctx, Launch{Program: program, Profile: profile, Width: 1280, Height: 800, Window: window,
		Policy: func(_ context.Context, address, _ string, _ bool) error {
			if u, err := url.Parse(address); err == nil && (u.Hostname() == "127.0.0.1" || u.Scheme == "about") {
				return nil
			}
			return errors.New("not the server of this test")
		}})
	if err != nil {
		t.Fatalf("the browser did not start: %v", err)
	}
	t.Cleanup(func() { b.Close() })
	return b.(*chromium), srv.URL
}

func TestARealBrowserWithAWindowIsARegularBrowserNobodySees(t *testing.T) {
	b, base := startReal(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := b.Navigate(ctx, base+"/"); err != nil {
		t.Fatalf("opening a page gave %v", err)
	}
	// To a page it is the browser it is, under its own name, and it still
	// says it is driven: nothing hides that (guard.CheckArgs).
	var agent, driven string
	if err := b.eval(ctx, `JSON.stringify(navigator.userAgent)`, &agent); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(agent, "Headless") {
		t.Errorf("a browser with a window says it is headless: %s", agent)
	}
	if err := b.eval(ctx, `JSON.stringify(String(navigator.webdriver))`, &driven); err != nil || driven != "true" {
		t.Errorf("the browser tells a page it is driven: %q, %v, want true", driven, err)
	}
	// It is read, clicked and photographed as the headless one is.
	page, err := b.Page(ctx, 20)
	if err != nil || len(page.Elements) != 1 || page.Title != "Harbour" {
		t.Fatalf("the page read as %+v, %v", page, err)
	}
	if err := b.Click(ctx, page.Elements[0].Ref); err != nil {
		t.Fatalf("a click gave %v", err)
	}
	if page, err = b.Page(ctx, 20); err != nil || page.Title != "Ferries" {
		t.Fatalf("after the click the page read as %+v, %v", page, err)
	}
	if shot, err := b.Screenshot(ctx); err != nil || len(shot) < 1000 {
		t.Fatalf("a screenshot gave %d bytes, %v", len(shot), err)
	}

	// Its window is on its own desktop and nowhere else, and the keyboard
	// stayed where it was.
	pids := browserPids(b.p)
	if len(pids) < 2 {
		t.Fatalf("the browser's job lists %d processes, so its windows cannot be told from others'", len(pids))
	}
	if b.p.desktop == 0 {
		t.Fatal("the browser was not started on a desktop of its own")
	}
	if all, _ := windowsOf(0, pids); all != 0 {
		t.Errorf("%d windows of the browser are on the person's desktop", all)
	}
	if _, visible := windowsOf(b.p.desktop, pids); visible == 0 {
		t.Error("the browser has no window on its own desktop, so it is not a browser with a window")
	}
	var front uint32
	windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &front)
	if pids[front] {
		t.Error("the window in front is now the browser's")
	}
	b.Close()
	if b.p.desktop != 0 {
		t.Error("the browser's desktop was not closed with it")
	}
	t.Logf("a page sees %s", agent)
}

// A headless browser is what it was: named headless to a page, on no
// desktop of its own.
func TestARealHeadlessBrowserIsStillNamedHeadless(t *testing.T) {
	b, base := startReal(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.Navigate(ctx, base+"/"); err != nil {
		t.Fatalf("opening a page gave %v", err)
	}
	var agent string
	if err := b.eval(ctx, `JSON.stringify(navigator.userAgent)`, &agent); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(agent, "Headless") || b.p.desktop != 0 {
		t.Errorf("a headless browser reads %s, on a desktop of its own: %v", agent, b.p.desktop != 0)
	}
}
