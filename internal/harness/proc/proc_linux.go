package proc

import (
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// Start starts cmd so that the process cannot outlive the program that
// started it, and, if cmd has a context, stops gently when it ends.
//
// It changes cmd before starting it:
//   - the process gets SIGTERM when the program that started it dies,
//     even by SIGKILL or a crash. Start keeps the other fields of
//     cmd.SysProcAttr.
//   - if cmd was made with exec.CommandContext, the process gets
//     SIGTERM, not SIGKILL, when the context ends, and is killed if it
//     has not exited 10 seconds later. Start replaces cmd.Cancel and
//     cmd.WaitDelay for this. A cmd made with exec.Command has no
//     context, so nothing stops it but its own end, or its starter's
//     death.
//
// Start returns cmd.Start's error right away. When the process has
// started, the returned channel gets cmd.Wait's result, once, when the
// process ends. The caller must not call cmd.Wait itself.
func Start(cmd *exec.Cmd) (<-chan error, error) {
	attrs := syscall.SysProcAttr{}
	if cmd.SysProcAttr != nil {
		attrs = *cmd.SysProcAttr
	}
	attrs.Pdeathsig = syscall.SIGTERM
	cmd.SysProcAttr = &attrs

	if cmd.Cancel != nil {
		cmd.Cancel = func() error {
			return cmd.Process.Signal(syscall.SIGTERM)
		}
		cmd.WaitDelay = 10 * time.Second
	}

	started := make(chan error, 1)
	done := make(chan error, 1)

	go func() {
		// Pdeathsig watches the thread that starts the process, not the
		// program. Keep this thread alive until Wait returns, so the
		// process gets SIGTERM only when the program really dies.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		err := cmd.Start()
		started <- err
		if err != nil {
			return
		}

		done <- cmd.Wait()
	}()

	if err := <-started; err != nil {
		return nil, err
	}
	return done, nil
}
