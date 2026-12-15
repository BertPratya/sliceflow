package claude

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestReadLines(t *testing.T) {
	exact := strings.Repeat("a", maxLine)
	over := strings.Repeat("b", maxLine+1)
	tests := []struct {
		name string
		in   string
		want []line
	}{
		{
			name: "lines without their line breaks",
			in:   "one\ntwo\r\n\nlast without a break",
			want: []line{out("one"), out("two"), out(""), out("last without a break")},
		},
		{
			name: "a line of exactly the limit is whole",
			in:   exact + "\r\nnext\n",
			want: []line{out(exact), out("next")},
		},
		{
			name: "a line over the limit is cut, and reading goes on",
			in:   over + "\nnext\n",
			want: []line{
				{pipe: pipeStdout, text: over[:keptOfLongLine], tooLong: true},
				out("next"),
			},
		},
		{
			name: "a long line at the end, with no line break",
			in:   "first\n" + over,
			want: []line{
				out("first"),
				{pipe: pipeStdout, text: over[:keptOfLongLine], tooLong: true},
			},
		},
		{
			name: "nothing",
			in:   "",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := make(chan line, 10)
			if err := readLines(context.Background(), strings.NewReader(tt.in), pipeStdout, lines); err != nil {
				t.Fatalf("readLines: %v", err)
			}
			close(lines)
			var got []line
			for l := range lines {
				got = append(got, l)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %d lines, want %d", len(got), len(tt.want))
				for i := range max(len(got), len(tt.want)) {
					var g, w line
					if i < len(got) {
						g = got[i]
					}
					if i < len(tt.want) {
						w = tt.want[i]
					}
					if !reflect.DeepEqual(g, w) {
						t.Errorf("line %d: got %s, want %s", i, short(g), short(w))
					}
				}
			}
		})
	}
}

// short describes l in a few words, for a failure message.
func short(l line) string {
	text := l.text
	if len(text) > 20 {
		text = text[:20] + "..."
	}
	return strings.Join([]string{l.pipe.String(), text, map[bool]string{true: "too long", false: ""}[l.tooLong]}, " | ")
}

func TestTail(t *testing.T) {
	tl := &tail{max: 10}
	tl.AddLine("12345")
	tl.AddLine("678")
	if got := tl.String(); got != "12345\n678" {
		t.Errorf("under the limit: got %q", got)
	}
	tl.AddLine("abcd") // 15 bytes in all: the first line goes
	if got := tl.String(); got != "678\nabcd" {
		t.Errorf("over the limit: got %q, want the last whole lines", got)
	}
	tl.AddLine("0123456789xyz")                 // one line longer than the limit
	if got := tl.String(); got != "456789xyz" { // 10 bytes with its line break
		t.Errorf("one long line: got %q, want its end", got)
	}
}
