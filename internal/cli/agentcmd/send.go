package agentcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"uuid"

	"github.com/BertPratya/sliceflow/internal/agents"
	"github.com/BertPratya/sliceflow/internal/cli/command"
	"github.com/BertPratya/sliceflow/internal/harness"
)

// runSend gives the message to a new agent, with the default tool. It
// prints that the message was sent once the tool has started its work,
// then waits until the agent has answered and its tool has ended.
func runSend(ctx context.Context, in command.Input, stdout, stderr io.Writer) int {
	tool := agents.Harnesses()[0]
	opts := harness.StartOptions{SessionID: uuid.NewV4().String()}
	agent, err := agents.StartNew(ctx, tool, opts, in.Args["message"])
	if err != nil {
		printStartError(stderr, tool.Name(), err)
		return 1
	}
	fmt.Fprintf(stdout, "Sent to new agent %d (%s).\n", agent.Number, agent.Tool)
	fmt.Fprintf(stdout, "See it with: sliceflow agent show %d\n", agent.Number)

	// For now sliceflow itself waits for the agent's work. Later its
	// supervisor waits, and send returns here. Once the tool has
	// started, how it ends is not this command's result: agent show
	// reports it, as the agent's last error.
	_ = agent.Finish()
	return 0
}

// printStartError prints why the tool named tool did not start.
func printStartError(stderr io.Writer, tool string, err error) {
	if errors.Is(err, harness.ErrNotFound) {
		fmt.Fprintf(stderr, "Error: %s was not found. Nothing was sent.\n", tool)
		fmt.Fprintf(stderr, "Install %s, then try again.\n", tool)
		return
	}
	fmt.Fprintf(stderr, "Error: %s could not start. Nothing was sent.\n", tool)
	var startErr *agents.StartError
	if errors.As(err, &startErr) {
		if startErr.Output != "" {
			fmt.Fprintf(stderr, "%s said:\n", tool)
			printIndented(stderr, startErr.Output)
		}
		return
	}
	// The tool could not be run at all, e.g. no permission to run it:
	// the system's own words.
	printIndented(stderr, err.Error())
}

// printIndented prints text, each line indented two spaces.
func printIndented(w io.Writer, text string) {
	for line := range strings.SplitSeq(text, "\n") {
		fmt.Fprintf(w, "  %s\n", line)
	}
}
