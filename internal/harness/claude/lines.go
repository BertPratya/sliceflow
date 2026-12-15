package claude

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
)

const (
	// maxLine is the longest line readLines gives whole, without its
	// line break.
	maxLine = 1024 * 1024
	// keptOfLongLine is how much of a longer line readLines keeps, so a
	// Surprise can show how it started.
	keptOfLongLine = 1024
	// maxErrorOutput is how much of claude's error output is kept: the
	// last 64 KB.
	maxErrorOutput = 64 * 1024
)

// line is one line of claude's output, without its line break.
type line struct {
	pipe pipeType
	text string
	// tooLong says the line was over maxLine; text then holds only its
	// first keptOfLongLine bytes.
	tooLong bool
}

// pipeType says where a line came from.
type pipeType int

const (
	pipeStdout pipeType = iota
	pipeStderr
	// fromHarness: not claude's own line, but a note from this package
	// that normalize reports as a Surprise, e.g. that the output stayed
	// open after claude ended.
	fromHarness
)

// String returns "standard output", "standard error", or "sliceflow".
func (p pipeType) String() string {
	switch p {
	case pipeStdout:
		return "standard output"
	case pipeStderr:
		return "standard error"
	}
	return "sliceflow"
}

// readLines reads r line by line, and sends each line, marked with pipe,
// into lines, until r ends or ctx is done. A line ends at "\n", and is
// sent without it, and without a "\r" before it. A line over maxLine is
// not kept whole: it is sent with tooLong set and only its first
// keptOfLongLine bytes, and reading goes on with the next line. It
// returns nil at the end of r, or the error that stopped it.
func readLines(ctx context.Context, r io.Reader, pipe pipeType, lines chan<- line) error {
	in := bufio.NewReaderSize(r, 64*1024)
	var text []byte
	tooLong := false
	for {
		chunk, err := in.ReadSlice('\n')
		if !tooLong {
			text = append(text, chunk...)
			if len(text) > maxLine+len("\r\n") {
				tooLong = true
				text = text[:keptOfLongLine]
			}
		}
		if err == bufio.ErrBufferFull {
			continue // the same line goes on
		}
		if len(text) > 0 {
			l := line{pipe: pipe, text: string(trimLineEnd(text))}
			if tooLong || len(l.text) > maxLine {
				l.tooLong = true
				l.text = string(text[:keptOfLongLine])
			}
			select {
			case lines <- l:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		text, tooLong = text[:0], false
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// trimLineEnd returns b without its "\n" or "\r\n" at the end.
func trimLineEnd(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte("\n"))
	return bytes.TrimSuffix(b, []byte("\r"))
}

// tail keeps the last max bytes of the lines written to it, cut at a
// line start. It is safe to use from more than one goroutine.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

// AddLine adds text and a line break.
func (t *tail) AddLine(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, text...)
	t.buf = append(t.buf, '\n')
	if len(t.buf) > t.max {
		cut := t.buf[len(t.buf)-t.max:]
		// Drop the part of a line left at the start, unless the cut is
		// one single line.
		if i := bytes.IndexByte(cut, '\n'); i >= 0 && i < len(cut)-1 {
			cut = cut[i+1:]
		}
		t.buf = append(t.buf[:0], cut...)
	}
}

// String returns the kept lines, without the last line break.
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSuffix(string(t.buf), "\n")
}
