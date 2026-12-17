// Package harness says what sliceflow needs from an agent tool, e.g.
// Claude Code: how to start a session with it, how to send it a message,
// and what it reports back, in sliceflow's own normalized events. Each
// tool has its own package that implements Harness; nothing outside
// those packages knows a tool's own formats.
package harness

import (
	"context"
	"errors"
)

// Harness is one agent tool.
type Harness interface {
	// Name is the tool's name as users see it, e.g. "Claude Code".
	Name() string
	// Start starts the tool in a new session, in its own way, and
	// returns the running session. It returns once the tool's process
	// runs, not once the tool has started its work: that is the Started
	// event. Its error says why the tool could not be run, e.g. that it
	// is not installed.
	Start(ctx context.Context, opts StartOptions) (Session, error)
}

// StartOptions says how to start a tool's session. New fields are added
// here, so that Start keeps its signature.
type StartOptions struct {
	// SessionID is the id the new session should have: a version 4
	// UUID, new for each session. A tool that cannot take an id of
	// ours chooses its own.
	SessionID string
	// Env holds environment variables to add for the tool, each as
	// NAME=value, e.g. to tell an agent who started it. The tool also
	// gets the caller's own environment, without what the harness takes
	// out; a name in Env replaces the caller's value.
	Env []string
}

// Session is one running process of a tool.
type Session interface {
	// Send gives the tool one message from the user.
	Send(msg Message) error
	// Events gives what the tool reports, in order. The channel is
	// closed after the last event, once the tool's output has ended.
	Events() <-chan Event
	// Finish tells the tool that no more messages will come, so it ends
	// by itself, in its own way, once its work is done.
	Finish() error
	// Wait waits until the tool's process has ended, and returns how it
	// ended: nil for a normal end. It may be called more than once.
	Wait() error
	// ErrorOutput is the tool's own error output, word for word, at
	// most its last 64 KB. It is complete once the channel from Events
	// is closed.
	ErrorOutput() string
}

// ErrNotFound is the error of Start when the tool is not installed, or
// not on the path. Start wraps it with the system's own error.
var ErrNotFound = errors.New("not found")

// Message is one message from the user to a tool. New fields are added
// here, so that Send keeps its signature.
type Message struct {
	// Text is what the user wrote.
	Text string
}

// Kind is the kind of an Event.
type Kind int

const (
	// Started: the tool has started its work on a message.
	Started Kind = iota + 1
	// Answered: the tool has given its answer to a message.
	Answered
	// Surprise: the tool wrote something its harness did not expect,
	// e.g. a line of a type it does not know. It is not an error: the
	// session goes on. It is for the developers of sliceflow, to update
	// the harness.
	Surprise
	// Idle: the tool has answered, and owes no further turn: it waits
	// for a new message. Work it started may still run, e.g. a command
	// in the background that it does not wait for.
	Idle
)

// Event is one thing a tool reports, in sliceflow's normalized form.
type Event struct {
	Kind Kind
	// Reason and Line are set only for a Surprise: what the harness did
	// not expect, and the tool's own line, word for word.
	Reason string
	Line   string
}
