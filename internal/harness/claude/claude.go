// Package claude is the harness for Claude Code. It runs claude in its
// headless mode, with one JSON line per message on its standard input
// and one JSON line per event on its standard output, and turns those
// lines into the harness package's normalized events.
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/BertPratya/sliceflow/internal/harness"
	"github.com/BertPratya/sliceflow/internal/harness/proc"
)

// drainTime is how long the output may stay open after claude's process
// has ended, e.g. held by a command that claude started. After it, the
// session closes its read ends itself.
const drainTime = 2 * time.Second

// Claude is the Claude Code harness.
type Claude struct{}

// New returns the Claude Code harness.
func New() Claude {
	return Claude{}
}

// Name returns "Claude Code".
func (Claude) Name() string {
	return "Claude Code"
}

// Start runs claude -p with stream-json input and output
// (claude -p --input-format stream-json --output-format stream-json
// --verbose), with the session id from opts (--session-id), and
// returns its session once the process runs.
//
// Claude's standard input is a pipe from cmd.StdinPipe. Its standard
// output and standard error are pipes made with os.Pipe; right after
// the process starts, Start closes its own copy of each write end. Two
// goroutines then read the two pipes line by line, and send every line,
// marked with the pipe it came from, into one channel, which normalize
// turns into the session's events.
//
// The output usually ends when the process ends. If it is still open
// drainTime after the process has ended, the session closes its read
// ends itself, and reports a Surprise.
//
// Claude starts with this program's environment, without the variables
// a running Claude Code session sets for its own commands (see
// toolEnv), with the variable that makes it report its state (see
// readSessionState), and with opts.Env added.
//
// Claude cannot outlive this program: when the program dies, claude
// gets SIGTERM. When ctx ends, claude gets SIGTERM, and SIGKILL if it
// is still running 10 seconds later.
//
// Its error wraps harness.ErrNotFound when claude is not installed, or
// not on the path; otherwise it says why claude could not be run.
func (Claude) Start(ctx context.Context, opts harness.StartOptions) (harness.Session, error) {
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}
	if opts.SessionID != "" {
		args = append(args, "--session-id", opts.SessionID)
	}
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Env = toolEnv(os.Environ(), append([]string{readSessionState}, opts.Env...))

	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		closeAllPipes(outW, outR)
		return nil, err
	}
	cmd.Stdout = outW
	cmd.Stderr = errW

	agentStdin, err := cmd.StdinPipe()
	if err != nil {
		closeAllPipes(outW, outR, errW, errR)
		return nil, err
	}

	done, err := proc.Start(cmd)
	if err != nil {
		closeAllPipes(errW, errR, agentStdin, outW, outR)
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("%w: %w", harness.ErrNotFound, err)
		}
		return nil, err
	}
	closeAllPipes(outW, errW)

	s := &session{
		stdin:  agentStdin,
		exited: make(chan struct{}),
		errOut: &tail{max: maxErrorOutput},
	}
	go func() {
		s.exitErr = <-done
		close(s.exited)
	}()

	lines := make(chan line)
	var readers sync.WaitGroup
	readers.Go(func() { readLines(ctx, outR, pipeStdout, lines) })
	readers.Go(func() { readLines(ctx, errR, pipeStderr, lines) })
	readersDone := make(chan struct{})
	go func() {
		readers.Wait()
		close(readersDone)
	}()
	go s.drain(lines, readersDone, outR, errR)

	events := make(chan harness.Event)
	s.events = events
	go normalize(lines, events, s.errOut)

	return s, nil
}

// session is one running claude process.
type session struct {
	stdin  io.WriteCloser
	events <-chan harness.Event
	errOut *tail

	// exited is closed when the process has ended; exitErr is how it
	// ended, and is read only after exited is closed.
	exited  chan struct{}
	exitErr error
}

// drain is the only one that closes lines, and the read ends outR and
// errR. It waits until both readers are done, which is when claude's
// output has ended. If the process ends first, it gives the output
// drainTime more; after that, it sends a line that normalize reports as
// a Surprise, and closes the read ends, so the readers end.
func (s *session) drain(lines chan<- line, readersDone <-chan struct{}, outR, errR *os.File) {
	defer close(lines)
	defer closeAllPipes(outR, errR)

	select {
	case <-readersDone:
		return
	case <-s.exited:
	}

	timer := time.NewTimer(drainTime)
	defer timer.Stop()
	select {
	case <-readersDone:
	case <-timer.C:
		lines <- line{pipe: fromHarness, text: fmt.Sprintf("output still open %s after claude ended; closed by sliceflow", drainTime)}
		closeAllPipes(outR, errR)
		<-readersDone
	}
}

// closeAllPipes closes each of closers, and ignores their errors: they
// are pipe ends that this package never writes to.
func closeAllPipes(closers ...io.Closer) {
	for _, c := range closers {
		c.Close()
	}
}

// inputLine is one line on claude's standard input: one message from
// the user.
type inputLine struct {
	Type    string       `json:"type"`
	Message inputMessage `json:"message"`
}

type inputMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Send writes msg to claude's standard input as one user message, a
// JSON line. Both the type and the role are always "user": claude
// refuses another role, and skips a line of another type without a word.
func (s *session) Send(msg harness.Message) error {
	return json.NewEncoder(s.stdin).Encode(inputLine{
		Type:    "user",
		Message: inputMessage{Role: "user", Content: msg.Text},
	})
}

// Events returns the channel of claude's normalized events. Every call
// returns the same channel; it is closed once claude's output has ended.
func (s *session) Events() <-chan harness.Event {
	return s.events
}

// Finish closes claude's standard input, so claude ends once its work
// is done; it first waits for background work, for up to 10 minutes.
func (s *session) Finish() error {
	return s.stdin.Close()
}

// Wait waits until claude's process has ended, and returns how it
// ended. Every call returns the same result.
func (s *session) Wait() error {
	<-s.exited
	return s.exitErr
}

// ErrorOutput returns claude's error output: its standard error, and
// the standard output lines before init that could not be read as
// events, at most the last 64 KB.
func (s *session) ErrorOutput() string {
	return s.errOut.String()
}
