package e2e

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeClaudeDir is the folder that holds the fake claude program, built
// once by fakeClaudePath.
var (
	fakeClaudeOnce sync.Once
	fakeClaudeDir  string
	fakeClaudeErr  error
)

// fakeClaudePath builds e2e/fakeclaude once, as "claude" in a folder of
// its own, and returns a PATH that starts with that folder, so sliceflow
// finds the fake before any real claude. The folder is deleted with the
// program's folder by TestMain.
func fakeClaudePath(t *testing.T) string {
	t.Helper()
	fakeClaudeOnce.Do(func() {
		fakeClaudeDir = filepath.Join(filepath.Dir(program), "fakeclaude")
		name := "claude"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		build := exec.Command("go", "build", "-o", filepath.Join(fakeClaudeDir, name), "github.com/BertPratya/sliceflow/e2e/fakeclaude")
		if out, err := build.CombinedOutput(); err != nil {
			fakeClaudeErr = fmt.Errorf("could not build the fake claude: %v\n%s", err, out)
		}
	})
	if fakeClaudeErr != nil {
		t.Fatal(fakeClaudeErr)
	}
	return "PATH=" + fakeClaudeDir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// waitForSupervisor returns an environment entry that makes the fake
// claude write the process id of its supervisor to a file. When the test
// ends, before its temp folders are deleted, it waits up to 15 seconds
// for that supervisor to end, so the supervisor cannot write into a
// folder while it is deleted, and does not outlive the test. Call it
// after the test's folders are made: cleanups run in reverse order.
//
// If the fake never started, there is no supervisor left to wait for:
// agent send waits for a supervisor that fails before its report.
func waitForSupervisor(t *testing.T) string {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "supervisor-pid")
	t.Cleanup(func() {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return
		}
		pid, err := strconv.Atoi(string(data))
		if err != nil {
			t.Errorf("the fake claude wrote %q as its parent's pid", data)
			return
		}
		deadline := time.Now().Add(15 * time.Second)
		for processRuns(pid) {
			if time.Now().After(deadline) {
				t.Errorf("the supervisor (pid %d) still runs 15 s after the test", pid)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return "FAKECLAUDE_PARENT=" + pidFile
}

// processRuns reports whether the process pid runs. An ended process that
// is not yet waited for counts as ended. Only Linux can tell for now; on
// other systems it reports false at once.
func processRuns(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	// The state follows the program's name, which is in parentheses.
	text := string(data)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	return len(fields) > 0 && fields[0] != "Z"
}

func TestAgentSendMakesANewAgent(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), waitForSupervisor(t)}, "agent", "send", "Fix the login bug")

	want := "Sent to new agent 1 (Claude Code).\nSee it with: sliceflow agent show 1\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant stdout %q, no stderr, exit code 0", got.stdout, got.stderr, got.code, want)
	}
}

func TestAgentSendWithoutClaude(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{"PATH=" + t.TempDir()}, "agent", "send", "Fix the login bug")

	want := "Error: Claude Code was not found. Nothing was sent.\nInstall Claude Code, then try again.\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant no stdout, stderr %q, exit code 1", got.stdout, got.stderr, got.code, want)
	}
}

func TestAgentSendWhenClaudeCannotStart(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), "FAKECLAUDE=fail-at-start"}, "agent", "send", "Fix the login bug")

	want := "Error: Claude Code could not start. Nothing was sent.\n" +
		"Claude Code said:\n" +
		"  Error: something went wrong\n" +
		"  Run claude --help for usage.\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant no stdout, stderr %q, exit code 1", got.stdout, got.stderr, got.code, want)
	}
}

// send returns once Claude has started; Claude gets the message,
// answers after send has returned, and runs to its end, with no
// terminal and no sliceflow waiting for it in front.
func TestAgentSendReturnsWhileTheAgentWorks(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)
	done := filepath.Join(t.TempDir(), "done")

	start := time.Now()
	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), waitForSupervisor(t), "FAKECLAUDE=slow-answer", "FAKECLAUDE_DONE=" + done}, "agent", "send", "Fix the login bug")
	took := time.Since(start)

	want := "Sent to new agent 1 (Claude Code).\nSee it with: sliceflow agent show 1\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant stdout %q, no stderr, exit code 0", got.stdout, got.stderr, got.code, want)
	}
	if took > 2*time.Second {
		t.Errorf("agent send took %s, want it to return before Claude answers (3 seconds)", took.Round(time.Millisecond))
	}
	var gotMessages []byte
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var err error
		if gotMessages, err = os.ReadFile(done); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Claude did not run to its end within 10 seconds after send returned")
		}
	}
	if want := "Fix the login bug\n"; string(gotMessages) != want {
		t.Errorf("Claude got the messages %q, want %q", gotMessages, want)
	}
}

// Once Claude has started, how it ends is not the command's result.
func TestAgentSendWhenClaudeEndsAfterStarting(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), waitForSupervisor(t), "FAKECLAUDE=end-after-init"}, "agent", "send", "Fix the login bug")

	want := "Sent to new agent 1 (Claude Code).\nSee it with: sliceflow agent show 1\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant stdout %q, no stderr, exit code 0", got.stdout, got.stderr, got.code, want)
	}
}

// A process that Claude started keeps Claude's output open for 5
// seconds after Claude has ended; the supervisor stops waiting for it
// after 2 seconds, and ends. agent send does not wait for the
// supervisor, so the supervisor is run here directly, as send runs it.
func TestAgentSuperviseDoesNotWaitForOutputHeldOpen(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	cmd := exec.Command(program, "agent", "supervise", "--session-id", "0b7c4a2e-1f3d-4c5b-9a8e-123456789abc")
	cmd.Dir = repo
	cmd.Env = append(testEnv(home), fakeClaudePath(t), "FAKECLAUDE=keep-output-open")
	cmd.Stdin = strings.NewReader("Fix the login bug")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	took := time.Since(start)

	want := `{"started":true}` + "\n"
	if err != nil || stdout.String() != want || stderr.String() != "" {
		t.Errorf("agent supervise printed\nstdout: %q\nstderr: %q\nerror: %v\nwant stdout %q, no stderr, no error", stdout.String(), stderr.String(), err, want)
	}
	if took < 2*time.Second || took > 4*time.Second {
		t.Errorf("agent supervise took %s, want about 2 seconds", took.Round(time.Millisecond))
	}
}

// After the start report, the supervisor's output goes to the log: Go's
// own crash report, here from SIGQUIT, is written there, not to the
// pipes that agent send has stopped reading.
func TestAgentSuperviseLogsACrash(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the log is built for Linux only, for now: see docs/other-systems.md")
	}
	home := newHome(t)
	repo := newProject(t, home)

	cmd := exec.Command(program, "agent", "supervise", "--session-id", "0b7c4a2e-1f3d-4c5b-9a8e-123456789abc")
	cmd.Dir = repo
	cmd.Env = append(testEnv(home), fakeClaudePath(t), "FAKECLAUDE=slow-answer")
	cmd.Stdin = strings.NewReader("Fix the login bug")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	report, err := bufio.NewReader(stdout).ReadString('\n')
	if report != `{"started":true}`+"\n" {
		t.Fatalf("the start report is %q (error %v), want started", report, err)
	}
	logPath := filepath.Join(repo, ".git", "sliceflow", "supervisor.log")
	waitForStderrAt(t, cmd.Process.Pid, logPath)

	if err := cmd.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("could not read the log: %v", err)
	}
	if !strings.Contains(string(log), "SIGQUIT: quit") {
		t.Errorf("the log holds %q, want Go's crash report for SIGQUIT", firstLines(string(log), 3))
	}
	if stderr.String() != "" {
		t.Errorf("the supervisor wrote %q to its standard error after the report, want nothing", stderr.String())
	}
}

// waitForStderrAt waits up to 2 seconds until the standard error of the
// process pid is the file path.
func waitForStderrAt(t *testing.T, pid int, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		target, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/2", pid))
		if target == path {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the standard error of process %d is %q after 2 s, want %s", pid, target, path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// An agent started from inside a Claude Code session does not get that
// session's own variables, e.g. its id and its messaging token; a Claude
// Code setting still reaches it.
func TestAgentSendLeavesOutTheCallersSession(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)
	envFile := filepath.Join(t.TempDir(), "env")

	got := runSliceflowWith(t, repo, home, []string{
		fakeClaudePath(t),
		waitForSupervisor(t),
		"FAKECLAUDE_ENV=" + envFile,
		"CLAUDECODE=1",
		"CLAUDE_CODE_SESSION_ID=0b7c4a2e-1f3d-4c5b-9a8e-000000000000",
		"CLAUDE_CODE_MESSAGING_TOKEN=not-a-real-token",
		"CLAUDE_CODE_USE_BEDROCK=1",
	}, "agent", "send", "Fix the login bug")
	if got.code != 0 {
		t.Fatalf("agent send failed with exit code %d: %s", got.code, got.stderr)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("could not read what reached Claude: %v", err)
	}
	names := strings.Fields(string(data))
	for _, name := range []string{"CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_MESSAGING_TOKEN"} {
		if slices.Contains(names, name) {
			t.Errorf("%s reached Claude, want it left out", name)
		}
	}
	if !slices.Contains(names, "CLAUDE_CODE_USE_BEDROCK") {
		t.Error("CLAUDE_CODE_USE_BEDROCK did not reach Claude, want it kept")
	}
}

// The supervisor lets Claude end only once Claude says it is idle, not at
// its answer: the fake fails if its input ends in between.
func TestAgentSendWaitsUntilClaudeIsIdle(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)
	done := filepath.Join(t.TempDir(), "done")

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), waitForSupervisor(t), "FAKECLAUDE=late-idle", "FAKECLAUDE_DONE=" + done}, "agent", "send", "Fix the login bug")
	if got.code != 0 {
		t.Fatalf("agent send failed with exit code %d: %s", got.code, got.stderr)
	}

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if _, err := os.Stat(done); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("Claude did not run to its end within 10 seconds: its input was closed before it was idle")
		}
	}
}
