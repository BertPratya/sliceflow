package proc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// parentEnv marks the test binary when it runs as the helper parent of
// TestStartStopsTheProcessWhenItsStarterDies.
const parentEnv = "PROC_TEST_PARENT"

// TestHelperParent is not a test on its own. Run with parentEnv set, it
// starts sleep with Start, prints the pid of sleep, and waits to be
// killed.
func TestHelperParent(t *testing.T) {
	if os.Getenv(parentEnv) == "" {
		t.Skip("only runs as the helper parent of another test")
	}
	sleep := exec.Command("sleep", "60")
	if _, err := Start(sleep); err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	fmt.Println(sleep.Process.Pid)
	select {}
}

func TestStartStopsTheProcessWhenItsStarterDies(t *testing.T) {
	parent := exec.Command(os.Args[0], "-test.run=^TestHelperParent$")
	parent.Env = append(os.Environ(), parentEnv+"=1")
	out, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = parent.Process.Kill()
		_ = parent.Wait()
	})

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("reading the helper's output: %v", err)
	}
	if strings.HasPrefix(line, "error:") {
		t.Fatalf("the helper could not start sleep: %s", line)
	}
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("the helper printed %q, want a pid", line)
	}

	if err := parent.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for running(child) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(child, syscall.SIGKILL)
			t.Fatalf("sleep (pid %d) still runs 2 s after its parent was killed", child)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStartStopsGentlyWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done, err := Start(exec.CommandContext(ctx, "sleep", "60"))
	if err != nil {
		t.Fatal(err)
	}
	cancel()

	select {
	case err := <-done:
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("Wait's result = %v, want an exit error", err)
		}
		status := exitErr.Sys().(syscall.WaitStatus)
		if !status.Signaled() || status.Signal() != syscall.SIGTERM {
			t.Errorf("sleep ended with %v, want signal SIGTERM", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sleep still runs 2 s after the context ended")
	}
}

func TestStartReturnsTheStartError(t *testing.T) {
	done, err := Start(exec.Command("no-such-program-for-proc-test"))
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("err = %v, want exec.ErrNotFound", err)
	}
	if done != nil {
		t.Error("the channel is not nil after a failed start")
	}
}

// running reports whether pid is a process that has not ended. A zombie,
// ended but not yet waited for, counts as ended.
func running(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	// The state follows the command name, which is in parentheses.
	end := strings.LastIndexByte(string(data), ')')
	fields := strings.Fields(string(data)[end+1:])
	return len(fields) > 0 && fields[0] != "Z"
}
