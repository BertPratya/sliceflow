package claude

import (
	"reflect"
	"strings"
	"testing"

	"github.com/BertPratya/sliceflow/internal/harness"
)

// out and errLine make a standard output line and a standard error line.
func out(text string) line     { return line{pipe: pipeStdout, text: text} }
func errLine(text string) line { return line{pipe: pipeStderr, text: text} }

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		in   []line
		want []harness.Event
	}{
		{
			name: "with state lines, idle comes from the idle line",
			in: []line{
				out(`{"type":"system","subtype":"session_state_changed","state":"running"}`),
				out(`{"type":"system","subtype":"init","session_id":"x"}`),
				out(`{"type":"result","subtype":"success","is_error":false}`),
				out(`{"type":"system","subtype":"session_state_changed","state":"idle"}`),
			},
			want: []harness.Event{
				{Kind: harness.Started},
				{Kind: harness.Answered},
				{Kind: harness.Idle},
			},
		},
		{
			name: "with state lines, a result while running is not idle",
			in: []line{
				out(`{"type":"system","subtype":"session_state_changed","state":"running"}`),
				out(`{"type":"system","subtype":"init","session_id":"x"}`),
				out(`{"type":"result","subtype":"success","is_error":false}`),
				out(`{"type":"system","subtype":"init","session_id":"x"}`),
				out(`{"type":"result","subtype":"success","is_error":false}`),
				out(`{"type":"system","subtype":"session_state_changed","state":"idle"}`),
			},
			want: []harness.Event{
				{Kind: harness.Started},
				{Kind: harness.Answered},
				{Kind: harness.Started},
				{Kind: harness.Answered},
				{Kind: harness.Idle},
			},
		},
		{
			name: "init starts, result answers",
			in: []line{
				out(`{"type":"system","subtype":"init","session_id":"x"}`),
				out(`{"type":"assistant","message":{"content":[]}}`),
				out(`{"type":"result","subtype":"success","is_error":false}`),
			},
			want: []harness.Event{
				{Kind: harness.Started},
				{Kind: harness.Answered},
				{Kind: harness.Idle},
			},
		},
		{
			name: "known lines that make no event",
			in: []line{
				out(`{"type":"system","subtype":"hook_started"}`),
				out(`{"type":"user","message":{"content":[]}}`),
				out(`{"type":"rate_limit_event"}`),
				out(`{"type":"system","subtype":"background_tasks_changed","tasks":[]}`),
				out(``),
			},
			want: nil,
		},
		{
			name: "standard error lines make no event, even when they look like events",
			in: []line{
				errLine(`{"type":"result"}`),
				errLine(`not json`),
			},
			want: nil,
		},
		{
			name: "an unknown type is a surprise, and reading goes on",
			in: []line{
				out(`{"type":"new_thing","x":1}`),
				out(`{"type":"result"}`),
			},
			want: []harness.Event{
				{Kind: harness.Surprise, Reason: "unknown type new_thing", Line: `{"type":"new_thing","x":1}`},
				{Kind: harness.Answered},
				{Kind: harness.Idle},
			},
		},
		{
			name: "an unknown system subtype is a surprise",
			in: []line{
				out(`{"type":"system","subtype":"new_thing"}`),
			},
			want: []harness.Event{
				{Kind: harness.Surprise, Reason: "unknown system subtype new_thing", Line: `{"type":"system","subtype":"new_thing"}`},
			},
		},
		{
			name: "a line with no type is a surprise",
			in: []line{
				out(`{"subtype":"init"}`),
			},
			want: []harness.Event{
				{Kind: harness.Surprise, Reason: "no type", Line: `{"subtype":"init"}`},
			},
		},
		{
			name: "a line over the limit is a surprise with its start, on either pipe",
			in: []line{
				{pipe: pipeStdout, text: `{"type":"assist`, tooLong: true},
				{pipe: pipeStderr, text: `aaaa`, tooLong: true},
				out(`{"type":"result"}`),
			},
			want: []harness.Event{
				{Kind: harness.Surprise, Reason: "standard output line over 1048576 bytes, skipped; its start is kept", Line: `{"type":"assist`},
				{Kind: harness.Surprise, Reason: "standard error line over 1048576 bytes, skipped; its start is kept", Line: `aaaa`},
				{Kind: harness.Answered},
				{Kind: harness.Idle},
			},
		},
		{
			name: "a note from the harness is a surprise",
			in: []line{
				{pipe: fromHarness, text: "output still open"},
			},
			want: []harness.Event{
				{Kind: harness.Surprise, Reason: "output still open"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := runNormalize(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("normalize gave\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

// A line that cannot be decoded is a surprise: not JSON, not an object,
// or a type that is not a string. The reason holds the decoder's own
// error, so only its start is checked here.
func TestNormalizeNotJSON(t *testing.T) {
	for _, text := range []string{`hello`, `[1,2]`, `{"type":5}`} {
		got, _ := runNormalize([]line{out(text)})
		if len(got) != 1 || got[0].Kind != harness.Surprise || got[0].Line != text {
			t.Errorf("%s: got %+v, want one Surprise with the line", text, got)
			continue
		}
		const start = "cannot decode: "
		if !strings.HasPrefix(got[0].Reason, start) {
			t.Errorf("%s: reason %q, want it to start with %q", text, got[0].Reason, start)
		}
	}
}

// The error output holds every standard error line, and the standard
// output lines before init that could not be decoded, in order; not the
// ones after init.
func TestNormalizeErrorOutput(t *testing.T) {
	_, errOut := runNormalize([]line{
		errLine("Warning: something"),
		out("Error: bad flag --x"),
		out(`{"type":"system","subtype":"init"}`),
		out("not json after init"),
		errLine("later"),
	})
	want := "Warning: something\nError: bad flag --x\nlater"
	if errOut != want {
		t.Errorf("error output %q, want %q", errOut, want)
	}
}

// runNormalize gives lines to normalize, and returns all its events and
// the error output it kept.
func runNormalize(in []line) ([]harness.Event, string) {
	lines := make(chan line, len(in))
	for _, l := range in {
		lines <- l
	}
	close(lines)
	events := make(chan harness.Event)
	errOut := &tail{max: maxErrorOutput}
	go normalize(lines, events, errOut)
	var got []harness.Event
	for e := range events {
		got = append(got, e)
	}
	return got, errOut.String()
}
