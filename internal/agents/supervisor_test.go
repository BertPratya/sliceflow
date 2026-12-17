package agents

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/BertPratya/sliceflow/internal/harness"
)

// Each error the supervisor reports comes back from the report as an
// error of the same kind, so send prints the same message as before.
func TestStartReportKeepsTheKindOfError(t *testing.T) {
	tests := []struct {
		about string
		err   error
		check func(t *testing.T, got error)
	}{
		{"started", nil, func(t *testing.T, got error) {
			if got != nil {
				t.Errorf("got %v, want no error", got)
			}
		}},
		{"tool not found", fmt.Errorf("%w: %w", harness.ErrNotFound, errors.New(`exec: "claude": executable file not found in $PATH`)), func(t *testing.T, got error) {
			if !errors.Is(got, harness.ErrNotFound) {
				t.Errorf("got %v, want an error that wraps harness.ErrNotFound", got)
			}
		}},
		{"tool ended, with output", &StartError{Output: "Error: bad flag\nRun claude --help.", Err: errors.New("exit status 1")}, func(t *testing.T, got error) {
			var startErr *StartError
			if !errors.As(got, &startErr) || startErr.Output != "Error: bad flag\nRun claude --help." || startErr.Err == nil || startErr.Err.Error() != "exit status 1" {
				t.Errorf("got %#v, want the same *StartError", got)
			}
		}},
		{"tool ended normally, no output", &StartError{}, func(t *testing.T, got error) {
			var startErr *StartError
			if !errors.As(got, &startErr) || startErr.Output != "" || startErr.Err != nil {
				t.Errorf("got %#v, want a *StartError with no output and no error", got)
			}
		}},
		{"tool cannot be run", errors.New("fork/exec /usr/bin/claude: permission denied"), func(t *testing.T, got error) {
			if got == nil || got.Error() != "fork/exec /usr/bin/claude: permission denied" {
				t.Errorf("got %v, want the same words", got)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.about, func(t *testing.T) {
			var line bytes.Buffer
			if err := WriteStartReport(&line, tt.err); err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(line.String(), "\n"); n != 1 || !strings.HasSuffix(line.String(), "\n") {
				t.Fatalf("the report is %q, want one line", line.String())
			}
			report, err := readStartReport(&line)
			if err != nil {
				t.Fatalf("readStartReport: %v", err)
			}
			var got error
			if !report.Started {
				got = report.toolError()
			}
			tt.check(t, got)
		})
	}
}

// What is not one whole report line is an error, never a start.
func TestReadStartReportRefusesOtherOutput(t *testing.T) {
	for _, output := range []string{
		"",                   // the supervisor ended first
		`{"started":true}`,   // no line end: the line was cut
		"panic: oops\n",      // not JSON
		"{}\n",               // JSON, but says nothing
		`{"other":1}` + "\n", // JSON of another shape
	} {
		if report, err := readStartReport(strings.NewReader(output)); err == nil {
			t.Errorf("readStartReport(%q) = %+v, want an error", output, report)
		}
	}
}

func TestHeadBufferKeepsTheStart(t *testing.T) {
	b := headBuffer{max: 5}
	for _, part := range []string{"abc", "defg", "hij"} {
		if n, err := b.Write([]byte(part)); n != len(part) || err != nil {
			t.Errorf("Write(%q) = %d, %v, want %d, nil", part, n, err, len(part))
		}
	}
	if got := b.String(); got != "abcde" {
		t.Errorf("kept %q, want %q", got, "abcde")
	}
}
