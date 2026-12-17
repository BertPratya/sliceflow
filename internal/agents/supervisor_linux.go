package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// supervisorCommand returns the command that runs sliceflow's own
// program with args, in a new session of its own: it has no terminal,
// so closing the terminal, Ctrl+C, and a hangup do not reach it.
//
// The program is /proc/self/exe, the file this process runs, even if
// sliceflow was upgraded or moved since it started, so the supervisor
// is always the same version as its caller. The error is always nil on
// Linux.
func supervisorCommand(args ...string) (*exec.Cmd, error) {
	cmd := exec.Command("/proc/self/exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, nil
}

// SendOutputTo makes the file at path this program's standard output
// and standard error, from now on: every write to them is appended to
// it, also the ones Go itself makes, e.g. for a panic. The file and its
// folder are made if needed. The error says why the file could not be
// opened, or the output not moved; the output may then be moved only in
// part.
func SendOutputTo(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	// Dup2 makes descriptors 1 and 2 point at the file too, so closing
	// f's own descriptor afterwards leaves them open.
	defer f.Close()
	if err := unix.Dup2(int(f.Fd()), 1); err != nil {
		return err
	}
	return unix.Dup2(int(f.Fd()), 2)
}
