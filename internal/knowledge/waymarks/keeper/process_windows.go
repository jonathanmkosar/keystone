package keeper

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// apart keeps an instance from opening a console window of its own.
func apart(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// interrupt fails: Windows has no such signal for a program with no console,
// so the caller ends the instance. SQLite's journal keeps its database whole.
func interrupt(*os.Process) error { return errors.ErrUnsupported }

// endLeftover does nothing yet on Windows, where an instance a killed server
// left has to be ended by hand.
func endLeftover(string, string) error { return nil }
