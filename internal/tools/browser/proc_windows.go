//go:build windows

package browser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// process is a running browser and the two ends of its DevTools pipe that
// this process holds. No other process holds them, and no port is opened.
type process struct {
	proc *os.Process
	in   *os.File // Keystone writes, the browser reads
	out  *os.File // the browser writes, Keystone reads
	job  windows.Handle
	// desktop is the desktop of its own a browser with a window is started
	// on (decision 1023), and 0 for a headless one.
	desktop uintptr
	wait    chan struct{}
}

// startProcess starts the browser with the command line guard.Args makes,
// checked by guard.CheckArgs. On Windows the pipe's ends are handles the
// browser inherits, named by --remote-debugging-io-pipes, and passed to it
// alone (the handle list of the new process). The browser and everything
// it starts are in a job object that kills them when Keystone's handle to
// it closes, so a browser never outlives Keystone.
//
// A browser with a window (Launch.Window) is started on a desktop of its
// own, made for it and never shown: its window is real, so a page sees a
// regular browser, and it is on no screen, covers nothing and cannot take
// the keyboard from what the person is doing, since a window takes it only
// on the desktop it is on.
func startProcess(program string, l Launch) (*process, error) {
	browserIn, keystoneOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	keystoneIn, browserOut, err := os.Pipe()
	if err != nil {
		browserIn.Close()
		keystoneOut.Close()
		return nil, err
	}
	closeAll := func() {
		for _, f := range []*os.File{browserIn, keystoneOut, keystoneIn, browserOut} {
			f.Close()
		}
	}
	hIn, hOut := syscall.Handle(browserIn.Fd()), syscall.Handle(browserOut.Fd())
	for _, h := range []syscall.Handle{hIn, hOut} {
		if err := syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); err != nil {
			closeAll()
			return nil, err
		}
	}
	args := launchArgs(l, fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", uintptr(hIn), uintptr(hOut)))
	if err := guard.CheckArgs(args, l.Profile); err != nil {
		closeAll()
		return nil, err
	}
	job, err := killOnCloseJob()
	if err != nil {
		closeAll()
		return nil, err
	}
	p := &process{in: keystoneOut, out: keystoneIn, job: job, wait: make(chan struct{})}
	wait := func() {}
	if l.Window {
		p.proc, p.desktop, err = startOnOwnDesktop(program, args, browserEnv(os.Environ()), []windows.Handle{windows.Handle(hIn), windows.Handle(hOut)})
		if err == nil {
			wait = func() { p.proc.Wait() }
		}
	} else {
		cmd := exec.Command(program, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{hIn, hOut}, HideWindow: true}
		cmd.Env = browserEnv(os.Environ())
		if err = cmd.Start(); err == nil {
			p.proc, wait = cmd.Process, func() { cmd.Wait() }
		}
	}
	if err != nil {
		windows.CloseHandle(job)
		closeAll()
		return nil, err
	}
	browserIn.Close()
	browserOut.Close()
	if ph, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.proc.Pid)); err == nil {
		windows.AssignProcessToJobObject(job, ph)
		windows.CloseHandle(ph)
	}
	go func() {
		wait()
		close(p.wait)
	}()
	return p, nil
}

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procCreateDesktop = user32.NewProc("CreateDesktopW")
	procCloseDesktop  = user32.NewProc("CloseDesktop")
	desktops          atomic.Uint64
)

// desktopAll is every right to a desktop: GENERIC_ALL.
const desktopAll = 0x10000000

// startOnOwnDesktop starts program on a desktop made for it, in Keystone's
// own window station, and returns the process and the desktop. The standard
// library cannot name a desktop for a new process, so this calls
// CreateProcess itself: the same command line and environment, and the
// handles in inherit, and no others, handed to the browser.
func startOnOwnDesktop(program string, args, env []string, inherit []windows.Handle) (*os.Process, uintptr, error) {
	name := fmt.Sprintf("KeystoneBrowser-%d-%d", os.Getpid(), desktops.Add(1))
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, 0, err
	}
	desktop, _, callErr := procCreateDesktop.Call(uintptr(unsafe.Pointer(namePtr)), 0, 0, 0, desktopAll, 0)
	if desktop == 0 {
		return nil, 0, fmt.Errorf("a desktop for the browser's window could not be made: %w", callErr)
	}
	fail := func(err error) (*os.Process, uintptr, error) {
		procCloseDesktop.Call(desktop)
		return nil, 0, err
	}
	programPtr, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return fail(err)
	}
	linePtr, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{program}, args...)))
	if err != nil {
		return fail(err)
	}
	if len(inherit) == 0 {
		return fail(errors.New("the browser is started with the two ends of its pipe"))
	}
	list, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return fail(err)
	}
	defer list.Delete()
	if err := list.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&inherit[0]), uintptr(len(inherit))*unsafe.Sizeof(inherit[0])); err != nil {
		return fail(err)
	}
	var block []uint16
	for _, kv := range env {
		block = append(append(block, utf16.Encode([]rune(kv))...), 0)
	}
	block = append(block, 0, 0)
	si := windows.StartupInfoEx{ProcThreadAttributeList: list.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Desktop = namePtr
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(programPtr, linePtr, nil, nil, true,
		windows.CREATE_UNICODE_ENVIRONMENT|windows.EXTENDED_STARTUPINFO_PRESENT, &block[0], nil, &si.StartupInfo, &pi); err != nil {
		return fail(err)
	}
	windows.CloseHandle(pi.Thread)
	// The handle is held until the process is found by its id, so the id
	// cannot have gone to another process in between.
	proc, err := os.FindProcess(int(pi.ProcessId))
	windows.CloseHandle(pi.Process)
	if err != nil {
		return fail(err)
	}
	return proc, desktop, nil
}

// browserEnv is the environment the browser is started with: Keystone's own,
// without __COMPAT_LAYER. That is the variable Windows uses to hand a
// compatibility layer down to the programs a process starts, and some shells
// carry it. Edge started with it set starts itself again as a new process
// without it and ends the first one; the new process is not Keystone's child
// and does not inherit the pipe's handles, so the pipe closes at once and
// the browser reads as stopped. Windows names are matched in any case.
func browserEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(name, compatLayerVar) {
			continue
		}
		kept = append(kept, kv)
	}
	return kept
}

const compatLayerVar = "__COMPAT_LAYER"

func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// kill ends the browser and everything it started.
func (p *process) kill() {
	windows.TerminateJobObject(p.job, 1)
	p.proc.Kill()
}

// release closes Keystone's ends of the pipe and its handle to the job,
// which ends anything of the browser's still running.
func (p *process) release() {
	p.in.Close()
	p.out.Close()
	windows.CloseHandle(p.job)
	if p.desktop != 0 {
		procCloseDesktop.Call(p.desktop)
		p.desktop = 0
	}
}
