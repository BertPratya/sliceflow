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
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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
	mode := os.Getenv("FAKECLAUDE")
	if mode == "fail-at-start" {
		fmt.Fprintln(os.Stderr, "Error: something went wrong")
		fmt.Fprintln(os.Stderr, "Run claude --help for usage.")
		os.Exit(1)
	}

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for in.Scan() {
		var m message
		if err := json.Unmarshal(in.Bytes(), &m); err != nil || m.Type != "user" {
			fmt.Fprintf(os.Stderr, "fakeclaude: not a user message: %s\n", in.Text())
			os.Exit(1)
		}
		fmt.Println(initLine)
		if mode == "end-after-init" {
			fmt.Fprintln(os.Stderr, "fakeclaude: lost the connection")
			os.Exit(1)
		}
		answer, _ := json.Marshal("done: " + m.Message.Content) // a string always encodes
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"result":%s}`+"\n", answer)
	}
	if err := in.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeclaude:", err)
		os.Exit(1)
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
