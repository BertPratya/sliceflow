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
// starts the agent's supervisor, which works on the message in the
// background, and prints that the message was sent, without waiting
// for the agent's work.
func runSend(ctx context.Context, in command.Input, stdout, stderr io.Writer) int {
	sessionID := uuid.NewV4().String()
	err := agents.StartSupervisor(sessionID, in.Args["message"])
	var supervisorErr *agents.SupervisorError
	switch {
	case errors.As(err, &supervisorErr):
		printSupervisorError(stderr, supervisorErr)
		return 1
	case err != nil:
		// The supervisor reported why the tool did not start.
		printStartError(stderr, agents.Harnesses()[0].Name(), err)
		return 1
	}

	// Not yet real: the number is always 1, and the tool always the
	// first harness, until the supervisor reports them.
	fmt.Fprintf(stdout, "Sent to new agent %d (%s).\n", 1, agents.Harnesses()[0].Name())
	fmt.Fprintf(stdout, "See it with: sliceflow agent show %d\n", 1)
	return 0
}

// printSupervisorError prints that the agent's supervisor did not
// start, then its own error output, if it wrote any; else the system's
// own words, e.g. when it could not be run.
func printSupervisorError(stderr io.Writer, err *agents.SupervisorError) {
	fmt.Fprintln(stderr, "Error: the agent's supervisor could not start. Nothing was sent.")
	if output := strings.TrimRight(err.Output, "\n"); output != "" {
		fmt.Fprintln(stderr, "It said:")
		printIndented(stderr, output)
		return
	}
	printIndented(stderr, err.Err.Error())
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
