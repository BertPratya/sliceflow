package agentcmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"uuid"

	"github.com/BertPratya/sliceflow/internal/agents"
	"github.com/BertPratya/sliceflow/internal/cli/command"
	"github.com/BertPratya/sliceflow/internal/git"
	"github.com/BertPratya/sliceflow/internal/harness"
)

// runSupervise owns one agent's process. agent send starts it, detached
// from the terminal, and writes the message to its standard input, then
// closes it. It starts the agent tool with the session id, gives it the
// message, and writes its start report to its standard output: one line
// that says the tool started its work, or why it did not. When the tool
// did not start, it exits with code 1. Otherwise it waits until the
// agent has answered and its tool has ended, and exits with code 0. Its
// own failures before the report go to its standard error; after it,
// its standard output and standard error go to the log (see
// sendOutputToLog).
func runSupervise(ctx context.Context, in command.Input, stdout, stderr io.Writer) int {
	message, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(stderr, "Error: could not read the message: %v\n", err)
		return 1
	}
	sessionID, err := uuid.Parse(in.Options["session-id"])
	if err != nil {
		fmt.Fprintf(stderr, "Error: not a session id: %v\n", err)
		return 1
	}

	// Not yet the user's choice: always the first harness, until send
	// lets the user pick one.
	tool := agents.Harnesses()[0]
	opts := harness.StartOptions{SessionID: sessionID.String()}
	agent, err := agents.StartNew(ctx, tool, opts, string(message))
	if reportErr := agents.WriteStartReport(stdout, err); reportErr != nil {
		fmt.Fprintf(stderr, "Error: could not write the start report: %v\n", reportErr)
		return 1
	}
	if err != nil {
		return 1
	}
	sendOutputToLog(ctx)

	// How the tool ends is not this command's result: later it is
	// recorded as the agent's last error.
	_ = agent.Finish()
	return 0
}

// sendOutputToLog sends this program's standard output and standard
// error to .git/sliceflow/supervisor.log, appended to, from now on.
// After the start report nobody reads the pipes from agent send any
// more, so a write to them would end this program with SIGPIPE, and a
// crash would leave no trace.
//
// Outside a git repo there is no log: the output is thrown away, so
// that it still cannot end this program. If even that fails, the output
// stays where it is, since nobody is left to tell.
func sendOutputToLog(ctx context.Context) {
	path := os.DevNull
	if gitDir, err := git.CommonDir(ctx, ""); err == nil {
		path = filepath.Join(gitDir, "sliceflow", "supervisor.log")
	}
	_ = agents.SendOutputTo(path)
}
