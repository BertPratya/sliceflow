package claude

import "strings"

// sessionVariables are the variables that a running Claude Code session
// sets for the commands it runs. They describe that one session: its
// ids, its process, and a token to talk to it. When an agent is started
// from inside a session, e.g. by its Bash tool, they would reach the
// new claude with the parent's values. Found with Claude Code 2.1.351;
// see docs/research/claude-code-headless.md.
var sessionVariables = map[string]bool{
	"AI_AGENT":                                  true,
	"CLAUDECODE":                                true,
	"CLAUDE_CODE_BRIDGE_SESSION_ID":             true,
	"CLAUDE_CODE_CHILD_NOTES_DIR":               true,
	"CLAUDE_CODE_CHILD_SESSION":                 true,
	"CLAUDE_CODE_ENTRYPOINT":                    true,
	"CLAUDE_CODE_EXECPATH":                      true,
	"CLAUDE_CODE_MESSAGING_SOCKET":              true,
	"CLAUDE_CODE_MESSAGING_TOKEN":               true,
	"CLAUDE_CODE_PERSONS_COREDUMP_FILTER":       true,
	"CLAUDE_CODE_SESSION_ATTENDED":              true,
	"CLAUDE_CODE_SESSION_ID":                    true,
	"CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS": true,
	"CLAUDE_EFFORT":                             true,
	"CLAUDE_PID":                                true,
	"CLAUDE_PLUGIN_DATA":                        true,
}

// readSessionState makes claude write a session_state_changed line each
// time its state changes: "running" before a turn, and "idle" once it
// has answered and owes no further turn. Anthropic's Agent SDK reads the
// same lines to know when a run is over; see
// docs/research/claude-code-headless.md.
const readSessionState = "CLAUDE_CODE_SDK_READS_SESSION_STATE=1"

// toolEnv returns the environment to start claude with: base, each entry
// NAME=value, without the session variables, then added. So claude starts
// as it would from a terminal, and makes its own session variables. Every
// other variable, e.g. a key, a proxy, or a Claude Code setting, is kept.
// A name in added replaces the one in base, as exec.Cmd uses the last
// value of a name.
func toolEnv(base, added []string) []string {
	env := make([]string, 0, len(base)+len(added))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if !sessionVariables[name] {
			env = append(env, entry)
		}
	}
	return append(env, added...)
}
