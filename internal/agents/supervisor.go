package agents

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/BertPratya/sliceflow/internal/harness"
)

// maxSupervisorOutput is how much of a supervisor's own error output is
// kept, from its start, to show when it fails before it reports.
const maxSupervisorOutput = 64 * 1024

// StartSupervisor starts a new agent's supervisor: sliceflow's own
// program, as "agent supervise --session-id <sessionID>", detached from
// the terminal, so closing the terminal does not end it (on Linux only,
// for now: see supervisorCommand). It writes
// message to the supervisor's standard input, and closes it. Then it
// waits for the supervisor's start report (see WriteStartReport), and
// returns once the agent tool has started its work, without waiting for
// the supervisor to end.
//
// When the tool did not start, the error is the tool's, as StartNew
// would return it: one that wraps harness.ErrNotFound, a *StartError,
// or the system's own error. When the supervisor cannot be run, or
// fails before it reports, the error is a *SupervisorError.
func StartSupervisor(sessionID, message string) error {
	cmd, err := supervisorCommand("agent", "supervise", "--session-id", sessionID)
	if err != nil {
		return &SupervisorError{Err: err}
	}
	var errOut headBuffer
	errOut.max = maxSupervisorOutput
	cmd.Stderr = &errOut

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &SupervisorError{Err: err}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return &SupervisorError{Err: err}
	}

	if err := cmd.Start(); err != nil {
		return &SupervisorError{Err: err}
	}

	// A failed write most likely means the supervisor ended already:
	// its report, or its error output, then says why.
	_, writeErr := stdin.Write([]byte(message))
	writeErr = errors.Join(writeErr, stdin.Close())

	report, readErr := readStartReport(stdout)
	if readErr == nil && report.Started && writeErr == nil {
		// The supervisor goes on alone; it is not waited for.
		return nil
	}
	// Something went wrong. The supervisor has most likely ended, or
	// ends now; if it still runs (e.g. it wrote a line that is not a
	// report), it is stopped, so Wait cannot hang. Wait makes its error
	// output complete.
	_ = cmd.Process.Kill()
	waitErr := cmd.Wait()
	if readErr != nil || report.Started {
		return &SupervisorError{
			Output: errOut.String(),
			Err:    errors.Join(writeErr, readErr, waitErr),
		}
	}
	return report.toolError()
}

// SupervisorError says that an agent's supervisor could not be run, or
// failed before it reported whether the agent tool started.
type SupervisorError struct {
	// Output is the supervisor's own error output, word for word; it
	// may be empty.
	Output string
	// Err is how the supervisor ended, and what went wrong while
	// talking to it.
	Err error
}

func (e *SupervisorError) Error() string {
	return "the supervisor did not report the start: " + e.Err.Error()
}

func (e *SupervisorError) Unwrap() error { return e.Err }

// startReport is the one line a supervisor writes on its standard
// output, as JSON: either that the tool started, or why it did not.
type startReport struct {
	Started bool `json:"started,omitempty"`
	// NotFound is set when the tool is not installed.
	NotFound bool `json:"notFound,omitempty"`
	// ToolEnded is set when the tool ended before it started; Output
	// is then its own error output.
	ToolEnded bool   `json:"toolEnded,omitempty"`
	Output    string `json:"output,omitempty"`
	// Error is the error's own words.
	Error string `json:"error,omitempty"`
}

// WriteStartReport writes the supervisor's start report to w: one JSON
// line, which says that the tool started when err is nil, and otherwise
// why it did not, as StartNew reported it. StartSupervisor reads it, and
// returns an error of the same kind.
func WriteStartReport(w io.Writer, err error) error {
	var report startReport
	var startErr *StartError
	switch {
	case err == nil:
		report.Started = true
	case errors.Is(err, harness.ErrNotFound):
		report.NotFound = true
		report.Error = err.Error()
	case errors.As(err, &startErr):
		report.ToolEnded = true
		report.Output = startErr.Output
		if startErr.Err != nil {
			report.Error = startErr.Err.Error()
		}
	default:
		report.Error = err.Error()
	}
	line, jsonErr := json.Marshal(report)
	if jsonErr != nil {
		return jsonErr
	}
	_, writeErr := fmt.Fprintf(w, "%s\n", line)
	return writeErr
}

// readStartReport reads the first line from r, the supervisor's
// standard output, and decodes it as the start report.
//
// It returns an error, and no report, in three cases:
//   - r ends before a whole line, e.g. the supervisor crashed first;
//   - the line is not JSON, e.g. a panic message;
//   - the line is JSON, but has none of the report's fields.
func readStartReport(r io.Reader) (startReport, error) {
	line, err := bufio.NewReader(r).ReadBytes('\n')
	if err != nil {
		if err == io.EOF {
			return startReport{}, errors.New("the supervisor wrote no start report")
		}
		return startReport{}, err
	}
	var report startReport
	if err := json.Unmarshal(line, &report); err != nil {
		return startReport{}, fmt.Errorf("not a start report: %q", line)
	}
	if !report.Started && !report.NotFound && !report.ToolEnded && report.Error == "" {
		return startReport{}, fmt.Errorf("not a start report: %q", line)
	}
	return report, nil
}

// toolError returns the error that a report of a tool that did not
// start stands for, of the same kind StartNew returned in the
// supervisor.
func (r startReport) toolError() error {
	switch {
	case r.NotFound:
		return fmt.Errorf("%w: %s", harness.ErrNotFound, r.Error)
	case r.ToolEnded:
		startErr := &StartError{Output: r.Output}
		if r.Error != "" {
			startErr.Err = errors.New(r.Error)
		}
		return startErr
	default:
		return errors.New(r.Error)
	}
}

// headBuffer keeps the first max bytes written to it, and drops the
// rest. Writes never fail, so the program writing is never blocked.
type headBuffer struct {
	max int
	buf []byte
}

func (b *headBuffer) Write(p []byte) (int, error) {
	if room := b.max - len(b.buf); room > 0 {
		b.buf = append(b.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (b *headBuffer) String() string { return string(b.buf) }
