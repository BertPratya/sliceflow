package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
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

func TestAgentSendMakesANewAgent(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t)}, "agent", "send", "Fix the login bug")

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

// Once Claude has started, how it ends is not the command's result.
func TestAgentSendWhenClaudeEndsAfterStarting(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), "FAKECLAUDE=end-after-init"}, "agent", "send", "Fix the login bug")

	want := "Sent to new agent 1 (Claude Code).\nSee it with: sliceflow agent show 1\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant stdout %q, no stderr, exit code 0", got.stdout, got.stderr, got.code, want)
	}
}

// A process that Claude started keeps Claude's output open for 5
// seconds after Claude has ended; sliceflow stops waiting for it after
// 2 seconds.
func TestAgentSendDoesNotWaitForOutputHeldOpen(t *testing.T) {
	home := newHome(t)
	repo := newProject(t, home)

	start := time.Now()
	got := runSliceflowWith(t, repo, home, []string{fakeClaudePath(t), "FAKECLAUDE=keep-output-open"}, "agent", "send", "Fix the login bug")
	took := time.Since(start)

	want := "Sent to new agent 1 (Claude Code).\nSee it with: sliceflow agent show 1\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("agent send printed\nstdout: %q\nstderr: %q\nexit code: %d\nwant stdout %q, no stderr, exit code 0", got.stdout, got.stderr, got.code, want)
	}
	if took < 2*time.Second || took > 4*time.Second {
		t.Errorf("agent send took %s, want about 2 seconds", took.Round(time.Millisecond))
	}
}
