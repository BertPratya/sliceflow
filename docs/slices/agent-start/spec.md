---
slice: agent-start
created: 2026-12-11
---

# Spec

## Summary

A user sends a message to a coding agent (Claude Code first): to a new
agent, or to an existing one by its id. An agent is one session, the
conversation the tool keeps, and has at most one process at a time. A
supervisor per agent owns that process: it starts it, or resumes the
session in a new one, and every client sends through it, so messages
from the CLI, the browser, a lead agent, or sliceflow itself all reach
the same process and never fork the conversation. sliceflow records each
agent in the repository's own database, with each message and where it
came from, and the tokens of each model call. Each agent
tool has an adapter that gives these in one shape, so the rest of
sliceflow never sees a tool's own format. 0003a builds the sending; the
CLI is its first client.

## Shared rules

### Rule `agent-command-line`: a wrong command line, as in every command

`agent send` and `agent show` treat a wrong command line as the other
commands do (slice-and-events R72 to R76), and exit with code 2. An
unknown option prints "Error: unknown option "<option>". <closing>"
and "To see the options, run: sliceflow agent <command> --help". An
unexpected argument prints "Error: unexpected argument "<word>".
<closing>" and the command's usage line: "Usage: sliceflow agent send
[options] [--] [<message>]" or "Usage: sliceflow agent show <n>". The
closing is "Nothing was sent." for `agent send`, and "Nothing was
changed." for `agent show`. In `agent send`, the message is one
argument: a second word that is not quoted with the first is an
unexpected argument, and `--` ends the options, so a message may start
with `-`. Outside a git repository, both print the same lines as `slice
list`, with git's own message, and exit with code 1. A repository with
no commits yet is fine for agents.
Check: e2e

- **Example:** **When** I run `sliceflow agent send --modle opus "hi"`,
  **Then** sliceflow prints to the error output:
  ```
  Error: unknown option "--modle". Nothing was sent.
  To see the options, run: sliceflow agent send --help
  ```
  and exits with code 2.
- **Example:** **When** I run `sliceflow agent send fix the bug`,
  **Then** sliceflow prints to the error output:
  ```
  Error: unexpected argument "the". Nothing was sent.
  Usage: sliceflow agent send [options] [--] [<message>]
  ```
  and exits with code 2.
- **Example:** **When** I run `sliceflow agent send -- "-v is broken"`,
  **Then** the agent gets the message "-v is broken".

### Rule `agent-help`: the help of the agent commands

`sliceflow --help` lists the group `agent` with the line "  agent  Send
messages to coding agents, and show them". `sliceflow agent --help`
lists the commands `send` and `show`, in alphabetical order, each with
one line. `sliceflow agent send --help` and `sliceflow agent show
--help` show the command's usage line and each of its options with one
line. Each exits with code 0.
Check: e2e

- **Example:** **When** I run `sliceflow agent --help`,
  **Then** sliceflow prints:
  ```
  Usage: sliceflow agent <command>

  Commands:
    send   Send a message to a new agent, or to an existing one
    show   Show one agent: its state, settings, messages, and tokens
  ```

### Rule `unknown-agent`: an agent number this repository does not have

If `--agent <n>` (in `agent send`) or `<n>` (in `agent show`) is not
the number of an agent of this repository, sliceflow prints "Error: no
agent <n> in this repository. <closing>" to the error output, with the
closing of rule `agent-command-line`, and exits with code 1. A value
that is not a whole number above 0 is a wrong command line: "Error: the
agent must be a number, e.g. 3. <closing>" and exit code 2.
Check: e2e

- **Example:** **Given** this repository has agents 1 to 3,
  **When** I run `sliceflow agent send --agent 7 "hi"`,
  **Then** sliceflow prints to the error output
  "Error: no agent 7 in this repository. Nothing was sent." and exits
  with code 1.
- **Example:** **When** I run `sliceflow agent show abc`,
  **Then** sliceflow prints to the error output
  "Error: the agent must be a number, e.g. 3. Nothing was changed."
  and exits with code 2.

### Rule `tool-could-not-start`: the agent tool fails before it starts

When sliceflow starts the agent tool, it waits until the tool has
started, at most 30 seconds, before `agent send` returns. If the tool
cannot be run because it is not installed or not on the path,
sliceflow prints "Error: Claude Code was not found. Nothing was sent."
and "Install Claude Code, then try again.", and exits with code 1. If
the tool has not started after 30 seconds, sliceflow stops it, prints
"Error: Claude Code did not start within 30 seconds. Nothing was
sent.", and exits with code 1. If the tool ends before it has started
for any other reason, sliceflow prints "Error: Claude Code could not
start. Nothing was sent.", then "Claude Code said:" and the tool's own
error output, each line indented two spaces, and exits with code 1. If
the agent's supervisor itself cannot start, sliceflow prints "Error:
the agent's supervisor could not start. Nothing was sent.", then "It
said:" and the supervisor's own error output, each line indented two
spaces, if it wrote any, and exits with code 1. In
each case a new agent is not kept, its number is not used up, and the
settings given with the send are not kept.
Check: e2e

- **Example:** **Given** `claude` is not on the path,
  **When** I run `sliceflow agent send "Fix the login bug"`,
  **Then** sliceflow prints to the error output:
  ```
  Error: Claude Code was not found. Nothing was sent.
  Install Claude Code, then try again.
  ```
  and exits with code 1, and no agent was made.

### Rule `message-recorded`: what sliceflow keeps of each message

For each message it sends, sliceflow records the agent, an id of its
own that goes to the tool with the message, where the message came
from (`cli` for `agent send`; later `browser`, `lead`, and `system`),
and when it was sent. It never records the text: the text is only in
the tool's own session file, where the id finds it.
Check: unit

### Rule `agent-database`: where sliceflow keeps its records of agents

sliceflow keeps its records of agents in the file `sliceflow/sliceflow.db`
inside the repository's git folder (`.git/sliceflow/sliceflow.db` in a
plain clone; the same file from every worktree), and makes the folder
and the file when the first agent is made. It writes nothing else into
the user's repository or worktree, and never changes the tool's own
files or settings. If the file cannot be opened or read, sliceflow
prints "Error: sliceflow could not open its records at <path>.
<closing>", with the closing of rule `agent-command-line`, then the
system's own message, indented two spaces, and exits with code 1.
Check: e2e

- **Example:** **Given** a repository with no agents yet,
  **When** I run `sliceflow agent send "hi"`,
  **Then** `.git/sliceflow/sliceflow.db` exists, and `git status`
  shows no change.

## Story 1: Send a first message to a new agent

A developer gives a coding agent its first message, and the agent goes
on working after the terminal is closed.

Uses: agent-command-line, agent-help, tool-could-not-start, message-recorded, agent-database

### Rule `new-agent`: a message with no agent makes a new one

When a user runs `sliceflow agent send <message>` with no `--agent`,
sliceflow makes a new agent, starts its supervisor and the agent tool
in the background, gives it the message, waits until the tool has
started, prints "Sent to new agent <n> (Claude Code)." and "See it
with: sliceflow agent show <n>", and exits with code 0. The agent goes
on working after the terminal is closed.
Check: e2e

- **Example:** **Given** this repository has agents 1 and 2,
  **When** I run `sliceflow agent send "Fix the login bug"`,
  **Then** sliceflow prints:
  ```
  Sent to new agent 3 (Claude Code).
  See it with: sliceflow agent show 3
  ```
  and exits with code 0, while the agent works on.

### Rule `agent-numbers`: agents are numbered 1, 2, 3, per repository

A new agent gets the next number in its repository, starting at 1.
Numbers are never used again, also after an agent's conversation is
deleted. Two agents made at the same moment get two numbers.
Check: unit, e2e

- **Example:** **Given** a repository with no agents,
  **When** I run `sliceflow agent send "hi"`,
  **Then** sliceflow prints "Sent to new agent 1 (Claude Code)."

### Rule `message-from-input`: a long message from the input

When `agent send` gets no message on its command line, and its input is
not a terminal, it reads the message from its input, to the end. When
its input is a terminal, sliceflow prints "Error: missing message.
Nothing was sent." and the usage line of rule `agent-command-line`, and
exits with code 2. If the message is empty, or only spaces and line
ends, sliceflow prints "Error: the message is empty. Nothing was
sent." to the error output, and exits with code 2.
Check: e2e

- **Example:** **Given** a file `prompt.md` with ten lines,
  **When** I run `sliceflow agent send < prompt.md`,
  **Then** the agent gets the ten lines as one message.
- **Example:** **When** I run `sliceflow agent send` in a terminal,
  **Then** sliceflow prints to the error output:
  ```
  Error: missing message. Nothing was sent.
  Usage: sliceflow agent send [options] [--] [<message>]
  ```
  and exits with code 2.
- **Example:** **When** I run `sliceflow agent send ""`,
  **Then** sliceflow prints to the error output
  "Error: the message is empty. Nothing was sent." and exits with
  code 2.

### Rule `agent-in-slice`: a new agent may belong to a slice

With `--slice <name>`, the new agent belongs to that slice. Without
it, the agent belongs to no slice. sliceflow looks for the slice in the
user's own checkout, as `slice status` does. If it is not there,
sliceflow prints the three lines of plan-on-base's rule for a slice
with no log, with "Nothing was sent." in place of "Nothing was
changed.", and exits with code 1.
Check: e2e

- **Example:** **Given** a slice `checkout`,
  **When** I run `sliceflow agent send --slice checkout "Review the spec"`,
  **Then** sliceflow prints "Sent to new agent 3 (Claude Code)." and
  `agent show 3` shows `  Slice:         checkout`.
- **Example:** **Given** no slice `payments`, and my checkout is on
  branch `main`,
  **When** I run `sliceflow agent send --slice payments "hi"`,
  **Then** sliceflow prints to the error output:
  ```
  Error: no slice named payments. Nothing was sent.
  No log was found at docs/slices/payments/.events.jsonl.
  Your checkout is on branch main. Check the name, or switch to the branch the slice is planned on.
  ```
  and exits with code 1.

### Rule `harness-choice`: Claude Code now, Codex later

`--harness` picks the agent tool of a new agent: `claude` (the
default) or `codex`. With `codex`, sliceflow prints "Error: the codex
harness is not built yet. Nothing was sent." and "Use --harness
claude." to the error output, and exits with code 1. Any other value is
a wrong command line: "Error: unknown harness "<value>". Use claude
or codex. Nothing was sent." and exit code 2.
Check: e2e

- **Example:** **When** I run `sliceflow agent send --harness codex "hi"`,
  **Then** sliceflow prints to the error output:
  ```
  Error: the codex harness is not built yet. Nothing was sent.
  Use --harness claude.
  ```
  and exits with code 1, and no agent was made.

### Rule `new-agent-options`: the harness and the slice are set once

`--harness` and `--slice` are only for a new agent. With `--agent`,
either one is a wrong command line: sliceflow changes nothing, prints
"Error: --<option> is only for a new agent. Nothing was sent." to the
error output, and exits with code 2.
Check: e2e

- **Example:** **When** I run `sliceflow agent send --agent 3 --slice checkout "hi"`,
  **Then** sliceflow prints to the error output
  "Error: --slice is only for a new agent. Nothing was sent." and
  exits with code 2.

### Rule `agent-folder`: the folder the agent works in

A new agent works in the folder where `agent send` was run, and every
later process of the agent works in that same folder, whichever folder
the later `agent send` is run from. If that folder no longer exists,
`agent send --agent <n>` prints "Error: the folder of agent <n>,
<path>, no longer exists. Nothing was sent." and exits with code 1.
Check: e2e

- **Example:** **Given** I made agent 3 in `/home/you/shop`,
  **When** I run `sliceflow agent send --agent 3 "Go on"` in
  `/home/you/shop/web`,
  **Then** the agent works on in `/home/you/shop`.

## Story 2: Send a message to an existing agent

A developer goes on with an agent's conversation, whether the agent is
working, idle, or has no process.

Uses: agent-command-line, unknown-agent, tool-could-not-start, message-recorded, agent-database

### Rule `message-to-agent`: the message reaches the agent's one process

When a user runs `sliceflow agent send --agent <n> <message>`,
sliceflow gives the message to agent n, prints "Sent to agent <n>.",
and exits with code 0. If the agent has a process, the message goes to
it: while the agent works, the message joins the work in progress;
while it is idle, it starts new work. If the agent has no process,
sliceflow starts one that goes on with the same conversation.
Check: e2e

- **Example:** **Given** agent 3 was told "Remember the word mango.",
  and has no process,
  **When** I run `sliceflow agent send --agent 3 "What was the word?"`,
  **Then** sliceflow prints "Sent to agent 3.", and the agent's answer
  in its session file is "mango".

### Rule `one-process-per-agent`: never two processes for one agent

An agent has at most one process at a time. Messages sent to it at the
same moment, from any client, all reach that one process, in the order
sliceflow got them, and none is lost. If the agent's process is still
ending after its answer, `agent send` does not wait: the
agent's supervisor
keeps the message, sliceflow prints "Sent to agent <n>. It starts when
the agent's current work ends." and exits with code 0, and when that
process ends, the supervisor starts a new one with the message.
Check: e2e

- **Example:** **Given** agent 3 has no process,
  **When** two terminals run `sliceflow agent send --agent 3` at the
  same moment, with "Remember kiwi." and "Remember plum.",
  **Then** the agent has one process, and both messages are in its
  session file, in one conversation.
- **Example:** **Given** agent 3 answered, and its process is still
  ending,
  **When** I run `sliceflow agent send --agent 3 "Go on"`,
  **Then** sliceflow prints
  "Sent to agent 3. It starts when the agent's current work ends."
  and exits with code 0.

### Rule `agent-without-supervisor`: the tool runs on, but its supervisor died

If the agent's supervisor no longer runs, but the agent tool's process
still does, `agent send --agent <n>` prints "Error: agent <n> is still
running without its supervisor. Nothing was sent." to the error output,
and exits with code 1, so that no second process can start.
Check: e2e

- **Example:** **Given** agent 3 was working, and its supervisor was
  killed, but its Claude Code process runs on,
  **When** I run `sliceflow agent send --agent 3 "Go on"`,
  **Then** sliceflow prints to the error output
  "Error: agent 3 is still running without its supervisor. Nothing was sent."
  and exits with code 1.

### Rule `settings-stick`: model, effort, and permission mode

`agent send` takes `--model <name>`, `--effort <level>`, and
`--permission-mode <mode>`, for a new agent or an existing one. Each
one given changes that setting of the agent, and keeps it for later
messages; the value `default` goes back to the tool's own default. One
not given keeps the agent's current value; a new agent starts with the
tool's own defaults and the user's own settings for the tool. sliceflow
gives the agent's settings to the tool every time it starts a process
for it, and passes each value as typed. A setting is kept only when
the tool has started with it (rule `tool-could-not-start`). If the
tool rejects a value later, its error is shown by `agent show` (rule
`show-last-error`).
Check: e2e

- **Example:** **Given** agent 3 was sent a message with
  `--effort low`, and has no process now,
  **When** I run `sliceflow agent send --agent 3 "Go on"`,
  **Then** the agent works with effort low.
- **Example:** **Given** agent 3 has the model `nosuchmodel`,
  **When** I run `sliceflow agent send --agent 3 --model default "Go on"`,
  **Then** the agent works with the tool's default model, and
  `agent show 3` shows `  Model:         default`.

### Rule `conversation-deleted`: the tool deleted the conversation

If the tool has deleted the agent's conversation, e.g. after its own
cleanup time, and the agent has no process, sliceflow changes nothing,
prints "Error: the conversation of agent <n> was deleted by Claude
Code, so it cannot go on. Nothing was sent." and "Start a new agent
with: sliceflow agent send <message>" to the error output, and exits
with code 1.
Check: e2e

- **Example:** **Given** Claude Code deleted the session file of
  agent 2,
  **When** I run `sliceflow agent send --agent 2 "Go on"`,
  **Then** sliceflow prints to the error output:
  ```
  Error: the conversation of agent 2 was deleted by Claude Code, so it cannot go on. Nothing was sent.
  Start a new agent with: sliceflow agent send <message>
  ```
  and exits with code 1.

## Story 3: The agent finishes and goes idle

A developer's agent ends its process by itself when its work is done,
so no idle process is left behind.

Uses: none

### Rule `process-ends-at-answer`: the process ends by itself

When the agent has answered, and nothing it started still runs in the
background, its process ends by itself, and its supervisor ends after
it. Before it ends, the agent still handles the messages it already
got. While something it started still runs, its process stays, so new
messages reach the agent at once; when that ends, in any way, the
agent goes on by itself, and its process ends after its next answer
with nothing running. Nothing of the conversation is lost: the next
message goes on with it.
Check: e2e

- **Example:** **Given** I ran `sliceflow agent send "Say hi."`, which
  made agent 3,
  **When** the agent has answered,
  **Then** within 10 seconds agent 3 has no process, and
  `agent show 3` shows `  State:         no process`.
- **Example:** **Given** agent 3 started a command in the background
  and answered "Started.", and the command still runs,
  **When** I run `sliceflow agent send --agent 3 "What is running?"`,
  **Then** sliceflow prints "Sent to agent 3.", and the agent answers
  while the command still runs.

### Rule `process-recorded`: what sliceflow knows of a live process

While they live, sliceflow records the process ids of the agent's
supervisor and of the agent tool, and clears them when they end. It
records when the agent last started working and last went idle. An
agent is `working` from a message until its answer, `idle` from its
answer while its process lives, and `no process` otherwise. Work the
agent starts by itself, e.g. when a background command ends, counts as
working too.
Check: unit, e2e

- **Example:** **Given** agent 3 is working on a 10-minute task,
  **When** I run `sliceflow agent show 3`,
  **Then** its state line is `  State:         working since 2026-12-14 10:41 UTC`.

## Story 4: Record the tokens of each model call

A developer can later analyze token use in any way, because sliceflow
keeps every model call's tokens, never only totals.

Uses: none

### Rule `tokens-per-call`: one record for each model call

For each call to the model, sliceflow records the agent, the harness,
the agent's role (none yet), the slice the agent was in at that
moment, the task, the step (the call's own id in the session file),
the model, the time, and its tokens: input, output, cache read, cache
write, and the thinking part of output. It records numbers only, no
text, and each call once, also when the tool writes it more than once,
and also the calls of the agent's subagents. It records no cost in
dollars.
Check: unit

- **Example:** **Given** agent 3 answered "Fix the login bug" with four
  calls to Sonnet,
  **When** the work is done,
  **Then** sliceflow has four records for agent 3, one per call, each
  with its own step and tokens.

### Rule `tokens-after-a-stop`: calls made before a crash are not lost

If the agent's process or its supervisor ends before every call was
recorded, e.g. it was killed, sliceflow records the missing calls from
the session file the next time it handles the agent: the next message,
or `agent show`. Calls that the tool never wrote are not recorded.
Check: e2e

- **Example:** **Given** agent 3 made two calls, and its supervisor was
  killed before it recorded them,
  **When** I run `sliceflow agent show 3`,
  **Then** its tokens include both calls.

## Story 5: See one agent

A developer checks one agent: what it is doing, its settings, where its
messages came from, and how many tokens it used.

Uses: agent-command-line, agent-help, unknown-agent

### Rule `show-agent`: one agent, in one screen

`sliceflow agent show <n>` prints agent n's number and harness, its
slice (or `none`), its folder, its state (rule `process-recorded`) and
since when, in UTC, its settings (`default` for one never set), its
conversation id, its number of messages by where they came from, and
its tokens, all models together and then one line per model. When the
tool refused any of the agent's tool calls, it adds the line
`  Denied:        <n> tool calls`. It exits with code 0.
Check: e2e

- **Example:** **Given** agent 3, in slice `checkout`, sent two
  messages from the CLI, idle since 10:41 UTC, and one of its tool
  calls was refused,
  **When** I run `sliceflow agent show 3`,
  **Then** sliceflow prints:
  ```
  Agent 3 (Claude Code)
    Slice:         checkout
    Folder:        /home/you/shop
    State:         idle since 2026-12-14 10:41 UTC
    Model:         default
    Effort:        low
    Permissions:   acceptEdits
    Conversation:  6a5a9f9f-2f3b-4c07-85ad-9bfa03ed743c
    Messages:      2 (cli 2)
    Denied:        1 tool calls
    Tokens:        input 6, output 540, cache read 46,424, cache write 9,797
      claude-sonnet-5-5  input 4, output 410, cache read 33,403, cache write 8,597
      claude-haiku-5-5   input 2, output 130, cache read 13,021, cache write 1,200
  ```

### Rule `show-supervisor-gone`: a supervisor that died

If sliceflow recorded a live supervisor for the agent, but that
process no longer runs, `agent show` shows `  State:         no process
(the supervisor stopped unexpectedly)` when the agent tool has ended
too, and clears the record; when the tool's process still runs, it
shows `  State:         working (the supervisor stopped unexpectedly)`.
Check: e2e

- **Example:** **Given** agent 3 was working, and its supervisor and
  its Claude Code process were both killed,
  **When** I run `sliceflow agent show 3`,
  **Then** its state line is
  `  State:         no process (the supervisor stopped unexpectedly)`.
- **Example:** **Given** agent 3 was working, and only its supervisor
  was killed,
  **When** I run `sliceflow agent show 3`,
  **Then** its state line is
  `  State:         working (the supervisor stopped unexpectedly)`.

### Rule `show-last-error`: the last error of the agent tool

If the agent tool ended its last work with an error, or rejected a
setting, e.g. a model name, `agent show` adds the line `  Last error:    ` with the
tool's own error text, word for word. The line goes away when later
work ends without an error.
Check: e2e

- **Example:** **Given** agent 3 was sent a message with
  `--model nosuchmodel`,
  **When** I run `sliceflow agent show 3`,
  **Then** its output has the line
  `  Last error:    There's an issue with the selected model (nosuchmodel). It may not exist or you may not have access to it. Run --model to pick a different model.`

### Rule `show-conversation-deleted`: the conversation is gone

If the tool has deleted the agent's conversation, `agent show` still
shows everything sliceflow recorded, and adds the line
`  Note:          the conversation was deleted by Claude Code.`
Check: e2e

- **Example:** **Given** Claude Code deleted the session file of
  agent 2,
  **When** I run `sliceflow agent show 2`,
  **Then** sliceflow prints agent 2's record, and the line
  `  Note:          the conversation was deleted by Claude Code.`

## Out of scope

- Watching an agent live, mirroring its output to several clients, and the browser client (0003b).
- When sliceflow closes an idle agent's process (0003b).
- Stopping an agent's work, and listing agents (0003c).
- Saving the agent's events: they stay in the tool's own session file, which the tool deletes after its own time (30 days for Claude Code).
- Cost in dollars.
- Codex and every other agent tool (0008).
- On macOS, stopping the agent when its supervisor dies (Linux has `Pdeathsig`; macOS needs another way). In the backlog.
- Windows (0015).
- sliceflow's own permissions for agents (design 1.9).
- Asking the user: permission prompts and the agent's questions, shown to a client and answered there (0003b, with `--permission-prompt-tool stdio`). Open for then: which client's answer counts when several watch; a request that comes after the process began to end (SD11); a request when nobody watches.
- Moving an agent to another slice, and what the agent is told about it. In the backlog, with how the move is recorded.
- A command to inspect what sliceflow did not expect in an agent tool's output. It is for developers, not part of the normal workflow. sliceflow records it in its database, and shows it nowhere else (decided 2026-12-14, the human). In the backlog.

## Decisions

- **SD1.** The command that sends a message hands it to the agent's
  supervisor, prints a message, and exits. The supervisor and the agent
  go on after the terminal is closed.
  Why: an agent works for minutes or hours; the user should not keep a
  terminal open for it.
  Not chosen: a command that waits for the agent to finish, because
  closing the terminal would stop the agent.
  Cost: until 0003c there is no command to stop the agent's work.
  Rule: new-agent
- **SD2.** Agents are recorded in a SQLite database in the repository's
  own `.git/sliceflow/` folder.
  Why: agents belong to the project; the folder survives `git gc` and
  `git clean`, is not shown by `git status`, and is shared by every
  worktree.
  Not chosen: one database per user in `~/.sliceflow/`, because agents
  would outlive the repository and need a repository column.
  Cost: deleting the clone deletes its agents' records.
  Rule: agent-database
- **SD3.** An agent may belong to a slice; the slice is optional.
  Why: a quick test agent needs no slice; the run (0005) and the
  reviewers always give one.
  Not chosen: a slice required for every agent, because a quick test
  would need a slice first.
  Cost: a list per slice does not show agents started without one.
  Rule: agent-in-slice
- **SD4.** An agent is a session, not a process. It has at most one
  process at a time, and every message to it goes to that process; with
  no process alive, a new one resumes the session.
  Why: users work in a session and keep sending messages; a process may
  never end by itself. Two processes on one session fork the
  conversation and lose messages with no error (measured, 2026-12-13).
  Not chosen: a run, from the start of a process to its exit, as the
  unit, because with a live session there is no natural exit to record.
  Cost: sliceflow must make sure, itself, that no second process starts.
  Rule: one-process-per-agent
- **SD5.** One supervisor per agent owns its process: only it writes to
  the agent and reads from it. Every client (the CLI, the browser, a
  lead agent, sliceflow itself) sends through the supervisor's local
  socket.
  Why: one writer means messages never mix; a crash stops one agent
  only; nothing needs a server running.
  Not chosen: one background service that owns every agent, because
  every agent and every command would depend on it.
  Cost: one supervisor process per live agent.
  Rule: one-process-per-agent
- **SD6.** Each message records where it came from: the CLI, the
  browser, a lead agent, or the system (sliceflow itself, e.g. a
  schedule).
  Why: several people and programs can steer one agent; the record must
  say who said what.
  Not chosen: no source, because a mixed conversation could not be
  explained later.
  Cost: None.
  Rule: message-recorded
- **SD7.** Tokens are recorded per model and per category: input,
  output, cache read, and cache write (SD10). No cost in dollars.
  Why: tokens are what every tool reports; a price would be a guess.
  Not chosen: the dollar cost that Claude Code reports, because Codex
  does not, and it is an estimate at list price.
  Cost: a user who wants dollars must work them out.
  Rule: tokens-per-call

- **SD8.** The agent works with its tool's own default permissions and
  the user's own settings for that tool. sliceflow adds no permission
  rules of its own.
  Why: the agent behaves as the tool behaves for that user; sliceflow's
  own permissions are designed later.
  Not chosen: sliceflow's role lists (design 1.9) now, because they are
  a design of their own.
  Cost: with Claude Code's defaults, a headless agent may read and run
  read-only commands but not edit files, unless the user's own settings
  allow it (measured, 2026-12-01).
  Rule: settings-stick
- **SD9.** The tool's session file is the only record of the
  conversation. sliceflow keeps, for each message it sends, only its own
  id, where it came from, and when; never the text. Every message
  carries that id, so it can be found in the session file. sliceflow
  never changes the tool's cleanup of its sessions.
  Why: one source of truth; the session file cannot say who sent a
  message, so sliceflow keeps only that (measured, 2026-12-13: Claude
  Code keeps our id on the message).
  Not chosen: keeping each message and answer whole, because it
  duplicates the session file.
  Cost: when the tool deletes a session (30 days by default for Claude
  Code, the user's own setting), its conversation is gone; only
  sliceflow's records remain.
  Rule: message-recorded, conversation-deleted
- **SD10.** sliceflow records tokens once per model call, never as
  totals: the agent, the harness, the agent's role, the slice the agent
  was in at that moment, the task, the step (the call's own id in the
  session file), the model, the time, and the tokens: input, output,
  cache read, cache write, and the thinking part of output. Numbers
  only, no text.
  Why: every analysis (per task, slice, model, day, role, or one not
  thought of yet) is a grouping of these rows; totals cannot be split
  again, and the session file is deleted after its time.
  Not chosen: totals per agent, because they cannot be split by slice,
  task, or model later.
  Cost: one small row per model call; a label not recorded now is
  missing from older rows.
  Rule: tokens-per-call
- **SD11.** After an answer, the agent's process ends by itself, but
  only when nothing the agent started still runs in the background
  (changed 2026-12-14, the human). While something runs, the process
  stays, so the agent can be talked to. The next message resumes the
  session in a new process. This holds for every agent tool; how a
  tool is made to end, and how it reports what still runs, is decided
  per tool in the plan (changed 2026-12-15, the human: the mechanism
  was measured for Claude Code only).
  Why: ending loses nothing (messages already sent are still handled),
  resuming within minutes is cheap (measured with Claude Code,
  2026-12-13), and no process waits for a stop that does not exist
  yet. Ending at the first answer instead would leave an agent that
  waits for a background command unable to get messages, for as long
  as the command runs, maybe forever (a dev server); and after an
  interrupt, ending killed the background command (measured with
  Claude Code, 2026-12-13). Claude Code reports what runs: it sends the
  whole list with each change, and a command that dies from outside is
  reported within 10 ms (measured 2026-12-14). 0003b keeps the rule
  and adds a wait before the end.
  Not chosen: keeping the process until it is killed, because idle
  agents would pile up with no way to stop them before 0003c. And not
  a rule per tool, because the user should see the same behavior from
  every agent tool.
  Cost: a message sent in the short moment while the process ends
  waits for it to end, then resumes the session. An agent whose
  background command never ends keeps its process until 0003b closes
  idle agents. So does an agent whose tool cannot report what still
  runs: its process stays after each answer.
  Rule: process-ends-at-answer
- **SD12.** While they live, sliceflow records the pids of the agent's
  supervisor and of its process, and clears them when they end; it also
  records when the agent last started working and last went idle.
  Why: enough to tell "working", "idle", and "no process", and to find a
  supervisor that died.
  Not chosen: a history of every process, because the session, not the
  process, is the unit (SD4).
  Cost: a process that died leaves no trace of when it ran.
  Rule: process-recorded, show-supervisor-gone

- **SD13.** One command sends every message:
  `sliceflow agent send [--agent <id>] <message>`. Without `--agent`, it
  makes a new agent; with it, the message goes to that agent.
  Why: starting and resuming are the same action, the first message and
  the next; every client (the browser, a lead agent, the system) does
  the same. A flag, not a position, so a one-word message is never read
  as an id.
  Not chosen: two commands, `agent new` and `agent send <id>`, because
  they split one action in two.
  Cost: None.
  Rule: new-agent, message-to-agent
- **SD14.** An agent's id, as users see it, is a plain number, counted
  up per repository, e.g. `--agent 3`. The tool's own session id stays
  inside sliceflow; `agent show` prints it.
  Why: easy to type, read, and say; unique in the repository, because
  every worktree shares the database.
  Not chosen: the first characters of the session's UUID, like git's
  short ids, because they are harder to say and two can start the same.
  Cost: the same number means different agents in two repositories.
  Rule: agent-numbers
- **SD15.** The user picks the harness with `--harness claude` or
  `--harness codex`; `claude` is the default. Until 0008, `codex` fails
  with exit code 1 and creates nothing.
  Why: the command's shape is fixed now; 0008 only removes the error.
  Nothing is released before Part A is done.
  Not chosen: no `--harness` until 0008, because the command would
  change then.
  Cost: an option that only fails until 0008.
  Rule: harness-choice
- **SD16.** An agent's settings (model, effort, permission mode) belong
  to the agent and stick: `agent send` may change them with `--model`,
  `--effort`, and `--permission-mode`; a send without them keeps the
  agent's current ones. sliceflow stores them and gives them to the tool
  each time, as flags when it starts a process and as requests while the
  process lives. Values go to the tool as typed; the tool's own error is
  shown word for word.
  Why: everything can be set from sliceflow (the website later), never
  in the tool's own terminal. A resume keeps the model but not the
  effort (measured, 2026-12-13), so sliceflow must give them again.
  Not chosen: the tool's defaults only, because a headless agent with
  Claude Code's default mode cannot edit files.
  Cost: sliceflow keeps no list of valid values, so a typo is caught
  only by the tool.
  Rule: settings-stick

- **SD17.** `agent send` waits until the agent tool has started, at
  most 30 seconds, before it returns.
  Why: a tool that is missing or fails at once is reported where the
  user typed, not found later.
  Not chosen: returning at once, because every start failure would be
  seen only in `agent show`.
  Cost: up to a few seconds per send; an error after the start, e.g. a
  model name the tool rejects, is still seen only in `agent show`.
  Rule: tool-could-not-start, show-last-error
- **SD18.** When the tool has deleted an agent's conversation,
  `agent send` refuses and points to a new agent.
  Why: an agent number means one conversation; going on silently in a
  new one would hide that the old one is gone.
  Not chosen: starting a new conversation under the same number,
  because the agent would have forgotten everything without a word.
  Cost: the user starts a new agent, with a new number.
  Rule: conversation-deleted

- **SD19.** A message sent while the agent's process is still ending,
  after its answer, is kept by its supervisor and delivered
  when that process ends; `agent send` does not wait for it.
  Why: the moment is short, but `agent send` must not depend on how
  long it is.
  Not chosen: `agent send` waits for the process to end, because how
  long the end takes is up to the tool.
  Cost: the message starts later than the user may expect; the printed
  line says so.
  Rule: one-process-per-agent
- **SD20.** An agent works in the folder where it was made, and every
  later process of it works there too.
  Why: the folder decides which files the agent edits, and Claude Code
  files its sessions by folder, so a resume from another folder would
  not find the conversation.
  Not chosen: the folder of each later `agent send`, because the agent
  would change folders between messages and lose its conversation.
  Cost: an agent cannot move to another folder.
  Rule: agent-folder
- **SD21.** When an agent's supervisor died but its tool still runs,
  `agent send` refuses. On Linux, the tool is asked to end (SIGTERM)
  the moment its supervisor dies, so this is rare there; a supervisor
  that ends while its tool runs asks it to end the same way, and kills
  it after 10 seconds (changed 2026-12-15, the human). Other systems
  come later (`docs/other-systems.md`).
  Why: a second process would fork the conversation and lose messages
  with no error (measured, 2026-12-13).
  Not chosen: starting a new process, because of the fork.
  Cost: the user must wait for the tool to end, or end it by hand,
  until 0003c.
  Rule: agent-without-supervisor, show-supervisor-gone

- **SD22.** Once the agent has started, its supervisor appends its own
  error output to `.git/sliceflow/supervisor.log` (decided 2026-12-15,
  the human). Before that, `agent send` shows it (rule
  `tool-could-not-start`).
  Why: a supervisor that crashes, e.g. with a Go panic, cannot write
  its error to the database; the panic goes to its error output, which
  has no terminal once `agent send` has returned. The folder is the one
  of SD2: `git status` does not show it, and it is never committed.
  Not chosen: no log, because a crash would leave no trace at all.
  Cost: the file grows with each crash and is never trimmed in 0003a.
  Rule: tool-could-not-start

## Open questions

None.
