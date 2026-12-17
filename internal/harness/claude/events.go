package claude

import (
	"encoding/json"
	"fmt"

	"github.com/BertPratya/sliceflow/internal/harness"
)

// outputLine holds the fields of one of claude's output lines that
// normalize looks at. json.Unmarshal fills only these, and skips all
// other keys, so new keys in a new claude version change nothing.
type outputLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	// State is set on a system line of subtype session_state_changed.
	State string `json:"state"`
}

// knownTypes are the types of claude's output lines that this harness
// expects. Each was seen in a real run; a type that only the docs name
// is not here, so the first real one shows up as a surprise.
var knownTypes = map[string]bool{
	"system":           true,
	"assistant":        true,
	"user":             true,
	"rate_limit_event": true,
	"result":           true,
	"control_request":  true,
	"control_response": true,
}

// knownSystemSubtypes are the subtypes of claude's system lines that
// this harness expects, each seen in a real run.
var knownSystemSubtypes = map[string]bool{
	"init":                     true,
	"hook_started":             true,
	"hook_response":            true,
	"thinking_tokens":          true,
	"permission_denied":        true,
	"task_started":             true,
	"task_updated":             true,
	"task_notification":        true,
	"background_tasks_changed": true,
	"status":                   true,
	"session_state_changed":    true,
}

// normalize turns claude's output lines into normalized events, in
// order, and closes events once lines is closed.
//
// A standard output line of type system and subtype init becomes
// Started; a line of type result becomes Answered. A system line of
// subtype session_state_changed with the state idle becomes Idle. A
// claude that writes no such line, e.g. an older one, writes its first
// one before the first init, if at all: when none came before a result,
// that result also becomes Idle, after Answered. A line this harness
// does not expect becomes a Surprise, with the line itself: a line that
// cannot be decoded (not JSON, not an object, or a type that is not a
// string), one with no type, one whose type, or system subtype, is not
// known, and a line over the length limit, on either pipe. A note from
// this package (fromHarness) is a Surprise too. Every other line is
// skipped; so is an empty standard output line.
//
// Every standard error line goes to errOut, and so does every standard
// output line before the first init that could not be decoded: that is
// claude's error output when it cannot start.
func normalize(lines <-chan line, events chan<- harness.Event, errOut *tail) {
	defer close(events)
	started := false
	reportsState := false
	for l := range lines {
		switch {
		case l.pipe == fromHarness:
			events <- surprise(l.text, "")
			continue
		case l.tooLong:
			events <- surprise(fmt.Sprintf("%s line over %d bytes, skipped; its start is kept", l.pipe, maxLine), l.text)
			continue
		case l.pipe == pipeStderr:
			errOut.AddLine(l.text)
			continue
		case l.text == "":
			continue
		}
		var out outputLine
		if err := json.Unmarshal([]byte(l.text), &out); err != nil {
			if !started {
				errOut.AddLine(l.text)
			}
			events <- surprise("cannot decode: "+err.Error(), l.text)
			continue
		}
		switch {
		case out.Type == "":
			events <- surprise("no type", l.text)
		case !knownTypes[out.Type]:
			events <- surprise("unknown type "+out.Type, l.text)
		case out.Type == "system" && !knownSystemSubtypes[out.Subtype]:
			events <- surprise("unknown system subtype "+out.Subtype, l.text)
		case out.Type == "system" && out.Subtype == "init":
			started = true
			events <- harness.Event{Kind: harness.Started}
		case out.Type == "system" && out.Subtype == "session_state_changed":
			reportsState = true
			if out.State == "idle" {
				events <- harness.Event{Kind: harness.Idle}
			}
		case out.Type == "result":
			events <- harness.Event{Kind: harness.Answered}
			if !reportsState {
				events <- harness.Event{Kind: harness.Idle}
			}
		}
	}
}

// surprise returns a Surprise event for the output line text.
func surprise(reason, text string) harness.Event {
	return harness.Event{Kind: harness.Surprise, Reason: reason, Line: text}
}
