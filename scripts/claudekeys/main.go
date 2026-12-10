// Command claudekeys lists every key path in the output of Claude Code
// (claude -p --output-format stream-json), to find what a new version
// added or removed. It is a tool for development, not a part of
// sliceflow.
//
// Usage:
//
//	go run ./scripts/claudekeys run1.jsonl run2.jsonl > keys.txt
//	go run ./scripts/claudekeys -compare docs/research/claude-keys.txt new.jsonl
//
// Each path starts with the line's type (and subtype, for system lines),
// e.g. "assistant: message.content[].input.command". A list is "[]". Keys
// that are ids or model names, e.g. "toolu_01P8..." or "claude-haiku-5-5",
// are written as <id> and <model>, so that each run gives the same paths.
// Lines that are not JSON are skipped. With -compare, it prints the paths
// that are new ("+") or gone ("-") compared with the saved list.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
)

func main() {
	compare := flag.String("compare", "", "a saved list of paths to compare with")
	flag.Parse()

	paths := map[string]bool{}
	for _, name := range flag.Args() {
		if err := readFile(name, paths); err != nil {
			fmt.Fprintln(os.Stderr, "claudekeys:", err)
			os.Exit(1)
		}
	}

	if *compare == "" {
		for _, p := range sorted(paths) {
			fmt.Println(p)
		}
		return
	}

	data, err := os.ReadFile(*compare)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claudekeys:", err)
		os.Exit(1)
	}
	saved := map[string]bool{}
	for _, p := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		saved[p] = true
	}
	for _, p := range sorted(paths) {
		if !saved[p] {
			fmt.Println("+", p)
		}
	}
	for _, p := range sorted(saved) {
		if !paths[p] {
			fmt.Println("-", p)
		}
	}
}

// readFile adds the paths of every JSON line of the file to paths.
func readFile(name string, paths map[string]bool) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var line map[string]any
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		prefix, _ := line["type"].(string)
		if sub, ok := line["subtype"].(string); ok && prefix == "system" {
			prefix += "/" + sub
		}
		walk(prefix+": ", "", line, paths)
	}
	return sc.Err()
}

// walk adds the path of v, and of everything inside it, to paths.
func walk(prefix, path string, v any, paths map[string]bool) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			p := k
			switch {
			case strings.HasPrefix(k, "toolu_"):
				p = "<id>"
			case strings.HasPrefix(k, "claude-"):
				p = "<model>"
			}
			if path != "" {
				p = path + "." + p
			}
			paths[prefix+p] = true
			walk(prefix, p, child, paths)
		}
	case []any:
		for _, child := range v {
			walk(prefix, path+"[]", child, paths)
		}
	}
}

func sorted(set map[string]bool) []string {
	var list []string
	for p := range set {
		list = append(list, p)
	}
	slices.Sort(list)
	return list
}
