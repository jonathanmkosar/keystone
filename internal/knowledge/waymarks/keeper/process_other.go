//go:build !windows

package keeper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// apart puts an instance in a process group of its own, so Ctrl+C on the
// server reaches it once, from the keeper, after the server's own work ended.
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }

// endLeftover ends the instance a pid file names when it still runs on the
// folder. A process that took the number since is not on it, and is let be.
func endLeftover(pidFile, data string) error {
	raw, err := os.ReadFile(pidFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 || !runsOn(pid, data) {
		return os.Remove(pidFile)
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGKILL} {
		_ = syscall.Kill(pid, sig)
		for end := time.Now().Add(stopGrace); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if !runsOn(pid, data) {
				return os.Remove(pidFile)
			}
		}
	}
	return fmt.Errorf("an instance from before, process %d, does not end", pid)
}

func runsOn(pid int, data string) bool {
	out, err := exec.Command("ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.Contains(string(out), " serve --data "+data+" ")
}
