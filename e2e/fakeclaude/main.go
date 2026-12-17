// Command fakeclaude stands in for Claude Code in the end-to-end tests.
// Tests build it as "claude" and put it first on the PATH, so sliceflow
// starts it instead of the real one.
//
// It acts like claude -p with stream-json input and output: it reads one
// JSON line per message on its standard input, and for each one writes
// an init line, then a result line, on its standard output. When its
// standard input ends, it exits with code 0. It ignores its arguments.
//
// The environment variable FAKECLAUDE makes it act otherwise:
//
//	fail-at-start      writes two lines on standard error, and exits
//	                   with code 1 before it reads anything
//	end-after-init     writes the init line, then a line on standard
//	                   error, and exits with code 1
//	keep-output-open   as usual, but before it exits it starts a
//	                   process that keeps its standard output open for
//	                   5 seconds
//	slow-answer        as usual, but waits 3 seconds between the init
//	                   line and the result line
//	late-idle          as usual, but writes the idle state line 1
//	                   second after the result line; if its standard
//	                   input ends before that, it exits with code 1
//
// When CLAUDE_CODE_SDK_READS_SESSION_STATE is 1, as with the real claude,
// it writes a session_state_changed line with the state running before
// each init line, and one with the state idle after each result line.
//
// When the environment variable FAKECLAUDE_DONE names a file, it writes
// each message it got to that file, one per line, just before it exits
// with code 0, so a test can see that it ran to the end, and what it
// was given.
//
// When the environment variable FAKECLAUDE_ENV names a file, it writes
// the names of its environment variables to that file, one per line, as
// soon as it starts, so a test can see what reached it.
//
// When the environment variable FAKECLAUDE_PARENT names a file, it writes
// the process id of its parent, the supervisor, to that file as soon as
// it starts, so a test can wait for the supervisor to end.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// message is the part of an input line that fakeclaude reads.
type message struct {
	Type    string `json:"type"`
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
}

const initLine = `{"type":"system","subtype":"init","session_id":"00000000-0000-4000-8000-000000000001"}`

func main() {
	if len(os.Args) == 2 && os.Args[1] == "hold-output" {
		time.Sleep(5 * time.Second)
		return
	}
	if path := os.Getenv("FAKECLAUDE_PARENT"); path != "" {
		if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getppid())), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude:", err)
			os.Exit(1)
		}
	}
	if path := os.Getenv("FAKECLAUDE_ENV"); path != "" {
		var names []string
		for _, entry := range os.Environ() {
			name, _, _ := strings.Cut(entry, "=")
			names = append(names, name)
		}
		if err := os.WriteFile(path, []byte(strings.Join(names, "\n")+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude:", err)
			os.Exit(1)
		}
	}
	mode := os.Getenv("FAKECLAUDE")
	if mode == "fail-at-start" {
		fmt.Fprintln(os.Stderr, "Error: something went wrong")
		fmt.Fprintln(os.Stderr, "Run claude --help for usage.")
		os.Exit(1)
	}

	reportsState := os.Getenv("CLAUDE_CODE_SDK_READS_SESSION_STATE") == "1"
	// idleSent is closed once the last idle line is written.
	idleSent := make(chan struct{})
	close(idleSent)

	var got []string
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for in.Scan() {
		var m message
		if err := json.Unmarshal(in.Bytes(), &m); err != nil || m.Type != "user" {
			fmt.Fprintf(os.Stderr, "fakeclaude: not a user message: %s\n", in.Text())
			os.Exit(1)
		}
		got = append(got, m.Message.Content)
		if reportsState {
			fmt.Println(stateLine("running"))
		}
		fmt.Println(initLine)
		if mode == "end-after-init" {
			fmt.Fprintln(os.Stderr, "fakeclaude: lost the connection")
			os.Exit(1)
		}
		if mode == "slow-answer" {
			time.Sleep(3 * time.Second)
		}
		answer, _ := json.Marshal("done: " + m.Message.Content) // a string always encodes
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"result":%s}`+"\n", answer)
		switch {
		case reportsState && mode == "late-idle":
			sent := make(chan struct{})
			idleSent = sent
			go func() {
				time.Sleep(time.Second)
				fmt.Println(stateLine("idle"))
				close(sent)
			}()
		case reportsState:
			fmt.Println(stateLine("idle"))
		}
	}
	select {
	case <-idleSent:
	default:
		fmt.Fprintln(os.Stderr, "fakeclaude: the input ended before the idle line")
		os.Exit(1)
	}
	if err := in.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeclaude:", err)
		os.Exit(1)
	}
	if done := os.Getenv("FAKECLAUDE_DONE"); done != "" {
		if err := os.WriteFile(done, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude:", err)
			os.Exit(1)
		}
	}
	if mode == "keep-output-open" {
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude:", err)
			os.Exit(1)
		}
		hold := exec.Command(self, "hold-output")
		hold.Stdout = os.Stdout
		if err := hold.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude:", err)
			os.Exit(1)
		}
	}
}

// stateLine returns a session_state_changed line with the given state.
func stateLine(state string) string {
	return `{"type":"system","subtype":"session_state_changed","state":"` + state + `"}`
}
