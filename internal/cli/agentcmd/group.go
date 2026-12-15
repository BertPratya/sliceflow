// Package agentcmd holds the agent commands of sliceflow: send, which
// gives a message to a coding agent.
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
	},
}
