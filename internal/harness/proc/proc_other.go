//go:build !linux

package proc

import "os/exec"

// Start starts cmd, and nothing more on this system for now: the
// process may outlive the program that started it, and when cmd's
// context ends it is killed at once, as exec.CommandContext does.
// Owed, see docs/other-systems.md.
//
// Start returns cmd.Start's error right away. When the process has
// started, the returned channel gets cmd.Wait's result, once, when the
// process ends. The caller must not call cmd.Wait itself.
func Start(cmd *exec.Cmd) (<-chan error, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	return done, nil
}
