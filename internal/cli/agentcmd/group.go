// Package agentcmd holds the agent commands of sliceflow: send, which
// gives a message to a coding agent, and the hidden supervise, which
// owns one agent's process.
package agentcmd

import "github.com/BertPratya/sliceflow/internal/cli/command"

// Group holds the commands that send messages to agents.
var Group = command.Group{
	Description: "Send messages to coding agents, and show them",
	Actions: map[string]command.Action{
		"send": {
			Description:     "Send a message to an agent",
			LongDescription: "Send a message to a new coding agent, which works on it in the background.",
			Args:            []command.Arg{{Name: "message", Description: "The message to send.", Required: true, Missing: "message"}},
			Run:             runSend,
		},
		"supervise": {
			Description:     "Own one agent's process (run by send)",
			LongDescription: "Start the agent tool and own its process, detached from the terminal. sliceflow agent send runs it; people do not.",
			Hidden:          true,
			Options: map[string]command.Option{
				"session-id": {Description: "The agent's session id.", ValueName: "id", Type: "string", Required: true},
			},
			Run: runSupervise,
		},
	},
}
