// Package agents runs coding agents: it starts an agent tool through its
// harness, gives it the user's messages, and follows what it reports.
// It knows no tool by name: it only uses the harness interface.
package agents

import (
	"context"
	"errors"

	"github.com/BertPratya/sliceflow/internal/harness"
)

// Agent is an agent whose tool has started its work.
type Agent struct {
	// Number is the agent's number in its repository.
	Number int
	// Tool is the name of the agent's tool, as users see it.
	Tool    string
	session harness.Session
}

// StartNew makes a new agent with the tool h, started with opts, gives
// it message, and returns once the tool has started its work on it.
//
// When the tool cannot be run, its error is the one from h.Start, e.g.
// one that wraps harness.ErrNotFound. When the tool ends before it has
// started, the error is a *StartError, with the tool's own error
// output; the tool's process has then ended.
func StartNew(ctx context.Context, h harness.Harness, opts harness.StartOptions, message string) (*Agent, error) {
	session, err := h.Start(ctx, opts)
	if err != nil {
		return nil, err
	}
	sendErr := session.Send(harness.Message{Text: message})
	if sendErr != nil {
		// The tool most likely ended already. If not, with its input
		// closed it ends by itself, so the loop below ends too.
		session.Finish()
	}
	for event := range session.Events() {
		if event.Kind == harness.Started && sendErr == nil {
			// Not yet a real number: every agent is 1 until agents
			// are recorded, and the records count them.
			return &Agent{Number: 1, Tool: h.Name(), session: session}, nil
		}
	}
	return nil, &StartError{
		Output: session.ErrorOutput(),
		Err:    errors.Join(sendErr, session.Wait()),
	}
}

// StartError says that a tool ended before it started its work.
type StartError struct {
	// Output is the tool's own error output, word for word; it may be
	// empty.
	Output string
	// Err is how the tool's process ended, and why the message could
	// not be written, if it could not; nil when the tool ended normally
	// without starting.
	Err error
}

func (e *StartError) Error() string {
	if e.Err == nil {
		return "the tool ended before it started"
	}
	return "the tool ended before it started: " + e.Err.Error()
}

func (e *StartError) Unwrap() error { return e.Err }

// Finish waits until the agent is idle: it has answered, and owes no
// further turn. Then it lets the tool end in its own way, and waits
// until the tool's process has ended. It returns how the process ended:
// nil for a normal end.
func (a *Agent) Finish() error {
	for event := range a.session.Events() {
		if event.Kind == harness.Idle {
			if err := a.session.Finish(); err != nil {
				return err
			}
		}
	}
	return a.session.Wait()
}
