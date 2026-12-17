---
slice: agent-start
created: 2026-12-13
touches:
  - go.mod
  - go.sum
---

# Plan

## Approach

`agent send` is a short-lived client. Each agent has one supervisor: a
second copy of the sliceflow program, started detached, that owns the
agent tool's process. The supervisor listens on a local socket, so
every client reaches the one process through it. It starts the tool
(Claude Code first) through an adapter, writes each message to the
tool's input as one JSON line, reads the tool's output lines, closes
the input at the answer, and ends after the tool ends. Records live in
a SQLite file in git's common folder. Token use is read from the tool's
own session file, one row per model call.

The build is a walking skeleton: the first chunk starts Claude directly
and prints "Sent"; each later chunk puts one more piece in between
(supervisor, database, socket, start wait), then the repeats (resume,
settings, tokens, show).

| Part | Folder | Change |
|---|---|---|
| The agent commands: send, show, and the hidden supervise | internal/cli/agentcmd/ | new |
| Agents: send, the supervisor, states, the socket protocol, the list of harnesses | internal/agents/ | new |
| Starting a tool's process: detached, killed with its supervisor | internal/harness/proc/ | new |
| The harness interface, normalized lines, capabilities | internal/harness/ | new |
| The Claude Code adapter | internal/harness/claude/ | new |
| The SQLite records | internal/agentstore/ | new |
| Routing and help of the new group | internal/cli/ | changed |
| End-to-end tests, and the fake Claude | e2e/, e2e/fakeclaude/ | changed, new |

New dependencies: `modernc.org/sqlite`, a SQLite driver in pure Go (no
C compiler), so the program still builds for Windows, macOS, and Linux
from one machine. It adds about 7.6 MB to the program (a tiny test
program grew from 2.7 MB to 10.3 MB, v1.64.0, measured 2026-12-13).
Compared on 2026-12-13 with `github.com/ncruces/go-sqlite3` v0.39.0,
also pure Go: both built for windows/amd64, darwin/arm64, and
linux/arm64 with no C compiler, both started in 2-3 ms, and both lost
no write with many processes at once. ncruces added 11.9 MB.
`mattn/go-sqlite3` was not chosen, because it needs cgo and a C
compiler for each system it is built for. Approved by the human on
2026-12-13.

### How the pieces connect

Calls only go down.

```
internal/cli/agentcmd  --> internal/agents --> internal/harness (interface)
                                           --> internal/agentstore (SQLite)
                                           --> internal/git (common folder)
internal/agents/harnesses.go --> internal/harness/claude --> internal/harness/proc
```

The list of harnesses is one file, `internal/agents/harnesses.go`, with
one line per harness (decided 2026-12-14, the human). The rest of
`internal/agents` uses only the harness interface, and the supervisor
gets the list as an input, so tests pass a fake harness. Codex (0008)
is one new package and one line in that file.

### Build order (the chunks)

Each chunk is one commit of about 200-400 lines. A chunk marked **lab**
starts with a lab of the new mechanism, and the human types its first
step.

1. **Pipes (lab).** `agent send "<message>"` starts Claude directly with
   stream-json in and out, writes the message, reads lines until the
   `result`, and prints "Sent to new agent 1 (Claude Code)." The Claude
   adapter: start command, the message line, reading `init` and
   `result`. No supervisor, no records yet.
   The cases (decided 2026-12-14, the human): "Sent" is printed at the
   first `init`; reading goes on until `result`, then stdin is closed
   and the process waited for. Claude not found: the spec's message.
   Claude ends before `init`: the spec's message with its own error
   output. Claude ends after `init` but before `result`: nothing more
   is printed and the exit code is 0 (chunk 3 records it as the last
   error). Stdout and stderr are read at the same time into one
   channel, each line marked with its pipe; stderr is kept up to its
   last 64 KB. A stdout line that is not JSON, or over 1 MB, is
   skipped and reading goes on (recorded as a surprise once Q1 is
   decided); before `init`, such lines are kept as error text.
2. **Detached supervisor (lab).** `send` starts `sliceflow agent
   supervise` detached; the supervisor starts Claude. The terminal can
   close. `process-ends-at-answer`.
   Decided 2026-12-15 (the human): the supervisor runs in its own
   session. `send` gives it two pipes: its standard output carries one
   line, "started" or the start error, and its standard error carries
   its own error output, which `send` shows if the supervisor fails
   before that line (rule `tool-could-not-start`). After the line, the
   supervisor's error output goes to `.git/sliceflow/supervisor.log`
   (SD22). Claude is started through `internal/harness/proc` with
   `Pdeathsig: SIGTERM`, and SIGTERM then SIGKILL after 10 s when the
   supervisor ends (TD16). `send` has no time limit for the start
   until chunk 5 adds the 30 s.
3. **Records (lab).** `internal/agentstore`: the schema, agent numbers,
   messages, settings, process ids. `agent-database`, `agent-numbers`,
   `message-recorded`, `process-recorded`.
4. **Socket (lab).** The supervisor listens; `send` connects. One
   process per agent, the queue while finishing.
   `one-process-per-agent`, `message-to-agent` (live process).
5. **Start wait and start errors (lab).** The 30 s wait, a missing
   Claude, a start that fails. `tool-could-not-start`.
6. **Resume and settings.** `--resume`, the agent's folder, sticky
   settings, `default`, a deleted conversation, a dead supervisor.
   `agent-folder`, `settings-stick`, `conversation-deleted`,
   `agent-without-supervisor`.
7. **Tokens.** The session file reader, one row per call.
   `tokens-per-call`, `tokens-after-a-stop`.
8. **Show, help, and the rest of the command line.** `agent show` and
   its four rules, `agent-help`, `agent-command-line`, `unknown-agent`,
   `message-from-input`, `agent-in-slice`, `harness-choice`,
   `new-agent-options`.

Chunks 6 to 8 add no new mechanism: they can go to fast mode or a night
run when the human asks.

## Flows

### Flow 1: a message to a new agent

1. `agent send` checks the command line, the slice (if any), and the
   harness, before anything starts.
2. It makes a session id (a random UUID) and a message id, and starts
   `sliceflow agent supervise` detached, with the session id, the
   folder, the slice, the harness, and the settings.
3. The supervisor takes the agent's lock (TD6), listens on the agent's
   socket (TD5), and tells `send` it is ready.
4. `send` gives the message over the socket.
5. The supervisor starts the tool with `--session-id`, writes the
   message with our message id, and waits for the tool's first `init`
   line (TD8), at most 30 s.
6. On `init`, the supervisor writes the agent's row and takes its
   number, writes the message row, and answers `send` with the number.
   `send` prints "Sent to new agent <n> (Claude Code)." and exits 0.
7. On a failure before `init`, the supervisor answers with the error,
   writes nothing, and ends. `send` prints the error of
   `tool-could-not-start` and exits 1.

### Flow 2: a message to an existing agent

1. `send` reads the agent's row: its session id, folder, settings, and
   process ids.
2. It connects to the agent's socket. If a supervisor answers, it gives
   the message (Flow 3).
3. If no supervisor answers: if the tool's recorded process still runs,
   it refuses (`agent-without-supervisor`); if the session file is gone,
   it refuses (`conversation-deleted`); otherwise it starts a supervisor
   as in Flow 1, which starts the tool with `--resume` and the agent's
   settings.

### Flow 3: the supervisor gets a message

1. While the tool works or is idle with its input open, the supervisor
   writes the message to the tool's input, at once.
2. While the tool is finishing after its input was closed, the
   supervisor keeps the message in order, and answers `send` with
   "queued". When the tool ends, it starts the tool again with
   `--resume` and writes the kept messages.
3. Each message is written as one whole line by one goroutine, in the
   order the supervisor got them.

### Flow 4: the end of the work

1. On each `init` line the state becomes working; on each `result` line
   it becomes idle (TD9).
2. The supervisor keeps the last list of the tool's background
   commands (Claude Code: each `background_tasks_changed` line carries
   the whole list). On a `result` when that list is empty, it closes
   the tool's input; while the list is not empty, the input stays open
   (SD11).
3. On each `result`, and when the tool ends, the supervisor reads the
   new model calls from the session file into the records (TD10).
4. When the tool ends and no message is kept, the supervisor clears the
   process ids, releases the lock, removes its socket, and ends.

### Flow 5: agent show

1. Reads the agent's row. If the recorded supervisor no longer runs,
   it checks the tool's process id (`show-supervisor-gone`).
2. If calls may be missing (the supervisor died), it reads the session
   file first (`tokens-after-a-stop`).
3. Prints the layout of `show-agent`.

### Shared rules

#### Paths and processes on every system

Project rule: AGENTS.md, "Paths, line endings, and processes work on
Windows, macOS, and Linux."
Paths are built with `filepath.Join`. Detaching, `Pdeathsig`, and the
socket are in files with build tags; Linux and macOS share the Unix
file. On macOS there is no `Pdeathsig` (out of scope, in the backlog).
Windows is 0015: the Windows files return "not supported yet" so the
program still builds.

#### Each program is its own process with its own arguments

Project rule: AGENTS.md, "Run each git command or check as its own
process with its own arguments, never as one shell string."
The tool and the supervisor are started with `exec.Command` and a list
of arguments; never through a shell.

#### The tool's own message

Project rule: AGENTS.md, design 1.17, "show the tool's own message word
for word, after one line of sliceflow's own."
The start errors and `Last error` show Claude Code's own text as it
came. sliceflow writes its own words only for causes it confirmed:
`exec.ErrNotFound` (not installed), the 30 s limit, a missing session
file.

#### No data out

Project rule: AGENTS.md, "sliceflow sends no data out."
sliceflow runs the local `claude` program and talks to it through
pipes; the socket is a local file socket. sliceflow itself opens no
network connection.

#### Never copy the session file

The session file holds the user's account and organization ids
(research, 2026-11-30). sliceflow reads only the keys it needs, stores
numbers and ids, and never writes the file's lines anywhere.

#### Tests make their own repos

Project rule: AGENTS.md, "Tests create their own temporary git repos."
Every e2e test makes a temporary repo and a temporary home and Claude
config folder, so it never sees the user's own sessions.

## Interfaces

### CLI

As the spec says:
- `sliceflow agent send [--agent <n>] [--slice <name>] [--harness
  claude|codex] [--model <name>] [--effort <level>] [--permission-mode
  <mode>] [--] [<message>]`
- `sliceflow agent show <n>`
- The help of `sliceflow`, `agent`, `agent send`, and `agent show`.

Plus one hidden command, not in any help: `sliceflow agent supervise`,
with its inputs as options. Only `agent send` runs it (TD2).

### The supervisor's socket

One JSON object per line, both ways. `send` writes `{"type":"send",
"message_id":...,"source":"cli","text":...,"settings":{...}}`. The
supervisor answers `{"type":"started","agent":3}`, `{"type":"sent"}`,
`{"type":"queued"}`, or `{"type":"error","kind":...,"text":...}`.
0003b adds watching on the same socket.

### The harness interface

`internal/harness` holds what every adapter gives (decided 2026-12-14,
the human):

- **Start** a new session or resume one, with the settings. The adapter
  starts its tool itself, in its own way, and returns a running session.
- On that session: **send** a message, a stream of **normalized events**,
  **finish** (let the tool end by itself once its work is done), change
  a setting while it runs, and **wait** for the end.
- An event that says the tool has answered **and owes no further
  turn** (`Idle`). The supervisor decides when to end the tool; the
  harness decides how, and how it knows what still runs (TD15). A
  harness that cannot know does not list this in its capabilities, and
  the supervisor then keeps its process after each answer.
- Where its session file is, and how to read model calls from it.
- **Capabilities:** the list of what this harness can do.

The normalized events are the union of what all harnesses can do, in
our own names and shapes, not any tool's raw shape. A feature that only
one harness has still gets its own normalized kind, and only that
harness lists it in its capabilities; a later harness with the same
feature maps into the same kind, so clients do not change. Output that
has no normalized kind yet passes through as an extension event with
its raw data, so nothing a harness sends is dropped.

## Data

A new file, `sliceflow/sliceflow.db` in git's common folder, made by
the first `agent send`. Its version is SQLite's `user_version`, 1 for
this slice; a later slice that changes the tables raises it and moves
the data. Tables:

- `agents`: number (the primary key, counted up), session id, harness,
  slice (or none), folder, model, effort, permission mode, state, since
  when, supervisor process id, tool process id, last error, the
  conversation deleted mark, made at.
- `messages`: message id, agent, source, sent at.
- `calls`: agent, harness, role (none for now), slice, task (the
  session's `promptId`), step (the call's id in the session file,
  unique), model, time, input, output, cache read, cache write,
  thinking.
- `denials`: agent and tool call id, for the `Denied:` line.
- `surprises`: what the adapter did not expect in the tool's output
  (decided 2026-12-14, the human): an unknown kind of line, or a known
  one that breaks an assumption, e.g. a line that is not JSON, a
  missing field, a field of another type, or a second `init`. The work
  goes on, and the line still reaches clients as an extension event.
  The rows are for developers: no workflow command shows them, and a
  separate command to inspect them comes later (in the backlog). What
  each row holds is Q1.

No old data: the file is new.

## Testing

| Check | How |
|---|---|
| unit | Go tests in each package. The Claude adapter is tested with real lines saved from the probes (with account ids removed). The store is tested on a temporary file. |
| e2e | The built program in a temporary repo, with a fake Claude: a small Go program in `e2e/fakeclaude/`, built once in `TestMain`, put first on the path as `claude`. It speaks stream-json, writes a session file in the test's Claude config folder, and does what the test asks through environment variables: answer, fail at start, hang, end with an error, keep a background job, ask for a resume. One file per chunk: `e2e/agent_<chunk>_test.go`. |
| real Claude | A few tests that run the real `claude` with Haiku, only when `SLICEFLOW_REAL_CLAUDE=1` is set: a new agent, a resume, and the tokens. Run by hand, and after Claude Code updates. |

### Trying it by hand

#### Setup

1. Run `go build -o /tmp/sliceflow ./cmd/sliceflow`.
2. In a new folder, run `git init`, make one commit, then
   `/tmp/sliceflow agent send --model haiku "Say hi."`.
   Expect: "Sent to new agent 1 (Claude Code)."

#### Manual checks

None

## Decisions

- **TD1.** Six new packages: `agentcmd` (the commands), `agents` (send,
  supervisor, states, the list of harnesses), `harness` (the interface
  and the normalized events), `harness/claude` (the adapter),
  `harness/proc` (starting a tool's process), `agentstore` (SQLite).
  Why: each has one job; a new harness is one new package; the core
  never imports an adapter.
  Not chosen: one `agents` package with everything, because Codex would
  then mean edits all through it.
  Cost: more packages to learn at the start.
- **TD2.** The supervisor is the sliceflow program itself, started as
  the hidden command `agent supervise`, detached with `Setsid` and its
  standard input, output, and error on the null device.
  Why: one program to install; the supervisor always matches the
  version of `send`.
  Not chosen: a separate supervisor program, because it would need its
  own install and could differ in version.
  Cost: `ps` shows a second sliceflow; a hidden command.
- **TD3.** Each adapter starts its own tool, in its own way (decided
  2026-12-14, the human: Claude runs as `claude -p`, Codex as an app
  server), through the shared helper `internal/harness/proc`. The helper
  starts the tool from a goroutine that holds
  `runtime.LockOSThread` from before `Start` until `Wait` returns, with
  `Pdeathsig: SIGTERM` on Linux.
  Why: `Pdeathsig` follows the thread, not the process (measured
  2026-12-02); SIGTERM lets Claude stop its own commands.
  Not chosen: `Pdeathsig` without the thread lock, because Go may end
  the thread at any time and kill the tool.
  Cost: one OS thread held per agent.
  Not chosen: each adapter doing this itself, because each would
  repeat the risky details of each system.
- **TD4.** The tool's input gets JSON lines with our own `uuid`; its
  output is read line by line with a reader that allows long lines
  (1 MB), and a line that is not JSON is kept as possible error text.
  Why: our id links each message to the session file and turns on
  `command_lifecycle` (measured 2026-12-13); output lines reach 33 KB.
  Not chosen: `bufio.Scanner` with its 64 KB default, because longer
  lines would stop the reader.
  Cost: None.
- **TD5.** The socket is `<runtime>/sliceflow-<uid>/<hash>/<session
  id>.sock`, where `<runtime>` is `$XDG_RUNTIME_DIR` or the system's
  temporary folder, `<hash>` is a short hash of git's common folder,
  and the folders are made with mode 0700.
  Why: a Unix socket path is limited to about 104 bytes, which a deep
  repository would pass; mode 0700 keeps other users out; nothing is
  written into the repository.
  Not chosen: a socket in `.git/sliceflow/`, because of the length
  limit, and because the spec writes only the database there.
  Cost: the socket is gone after a reboot, which is right: so is the
  supervisor.
- **TD6.** One process per agent is held by a lock file next to the
  socket, taken by the supervisor for its whole life with the existing
  `internal/filelock`. A supervisor that cannot take it ends at once,
  and `send` connects to the one that holds it.
  Why: two `send` commands at the same moment must not start two
  supervisors; the lock is released by the system when a process dies.
  Not chosen: checking the process ids in the database, because two
  sends can both read "none" at once.
  Cost: None.
- **TD7.** The supervisor, not `send`, writes the agent's row, at the
  tool's first `init` line, and takes the next number then.
  Why: a number is given only after the tool started, so a failed start
  uses none (review finding 14), and a `send` stopped with Ctrl+C still
  leaves a recorded agent.
  Not chosen: `send` writes the row before the start, because a failed
  start would then use up a number.
  Cost: `send` learns the number only from the supervisor's answer.
- **TD8.** "Started" means the tool's first `system/init` line.
  Why: it comes in under a second and only once the tool runs; a used
  or bad session id fails before it (measured 2026-12-03).
  Not chosen: the first answer, because it can take minutes.
  Cost: a model name the tool rejects passes `init` and fails a few
  seconds later; it shows as `Last error` (SD17).
- **TD9.** The state follows the tool's lines: `init` sets working,
  `result` sets idle, the end of the process sets no process.
  Why: work the agent starts by itself after a background command also
  begins with `init` (measured 2026-12-13; review finding 10).
  Not chosen: working from our message to the first `result`, because
  a second task would show as idle.
  Cost: None.
- **TD10.** Model calls are read from the session file, found as
  `<config>/projects/*/<session id>.jsonl` (`<config>` is
  `CLAUDE_CONFIG_DIR` or `~/.claude`), plus the files in its
  `subagents` folder. Each `assistant` entry gives one row per
  `message.id`; the step is unique, so reading a file again adds
  nothing twice.
  Why: the session file has every call after every kind of stop but
  SIGKILL; an answer appears 2 or 3 times (measured 2026-11-30 and
  2026-12-08); the folder name rule is not known, so it is found by the
  file's name.
  Not chosen: the `result` lines, because they are missing after a stop
  and hold totals only.
  Cost: the format is not documented; the real-Claude tests check it.
- **TD11.** A deleted conversation is a session file that the search of
  TD10 does not find, for an agent that has had a process.
  Why: Claude Code deletes the file on its own; `--resume` of a missing
  session would start nothing useful.
  Not chosen: running `--resume` and reading its error, because the
  error text is not known.
  Cost: a session file moved by the user counts as deleted.
- **TD12.** The database uses WAL, `busy_timeout` 5000 ms, and one
  connection per process, with `synchronous` FULL. `busy_timeout` is
  set before `journal_mode`: in the other order, a process that opens
  the database while another writes can fail at once with "database is
  locked" (seen 1 time in 200 runs, 2026-12-13).
  Why: measured with 20 processes at once with no error (2026-12-01),
  and with 6 processes x 50 runs x 3 rounds (2026-12-13).
  Not chosen: `synchronous` NORMAL, because what it can lose after a
  power cut was not checked.
  Cost: about 200 synced writes per second at most.
- **TD13.** e2e tests use the fake Claude of `e2e/fakeclaude/`, found
  first on the path; a few tests use the real one behind
  `SLICEFLOW_REAL_CLAUDE=1`.
  Why: real Claude is slow, costs tokens, and answers differently each
  time; the fake makes a crash, a hang, or a deleted session happen on
  purpose.
  Not chosen: only real Claude, because the start errors could not be
  tested reliably.
  Cost: the fake can drift from the real tool; the real-Claude tests
  catch it.
  Plan only: it decides how tests run; no product code depends on it.
- **TD14.** The tool's stdout and stderr are pipes we make ourselves
  with `os.Pipe`, given to the tool as `cmd.Stdout` and `cmd.Stderr`;
  its stdin stays `cmd.StdinPipe()` (decided 2026-12-14, the human).
  Right after `Start`, the supervisor closes its own copy of each write
  end. `Wait` then only says that the tool exited; after the exit the
  supervisor reads until EOF, or for at most 2 seconds, then closes the
  read ends itself. If the 2 seconds run out, the agent still ends
  normally, and a surprise is recorded: the output was held open after
  the exit (e.g. by a command the tool started).
  Why: measured 2026-12-14 with a child whose grandchild kept stdout
  open for 30 s: reading to EOF before `Wait` waited 30 s, and
  `cmd.Stdout = writer` without `WaitDelay` waited 30 s in `Wait`; with
  `os.Pipe`, the exit was known at once, and the line was not lost.
  The exit and the end of the output stay two separate facts, and the
  supervisor decides what to do between them.
  Not chosen: `cmd.Stdout = writer` with `WaitDelay` (measured: `Wait`
  returned after the delay with `exec.ErrWaitDelay`), because Go then
  decides when the output ends, and the exit moment is not known
  apart from it.
  Cost: each write end must be closed after `Start`, or EOF never
  comes, even with no grandchild.
  Temporary (the human, 2026-12-14): the 2-second close is only for
  0003a. Closing our read end can later kill a process that still
  holds the pipe (it dies at its next write, SIGPIPE, measured
  2026-12-14), and the human has not decided that this is acceptable.
  It is decided again with owning every process the agent starts (in
  the backlog, for 0003c or 0010). With Claude Code it has never
  happened: its commands never get its standard output.

- **TD15.** How Claude Code ends after an answer (SD11, rule
  `process-ends-at-answer`). Decided 2026-12-17 (the human), replacing
  the decision of 2026-12-15: the adapter sets
  `CLAUDE_CODE_SDK_READS_SESSION_STATE=1`, and Claude then writes a
  `system/session_state_changed` line: `running` before a turn, `idle`
  once it has answered and owes no further turn. `idle` becomes the
  normalized event `Idle`; the supervisor waits for `Idle`, then calls
  `Finish`, which for Claude closes its standard input. A Claude that
  writes no state line (it would write the first one before the first
  `init`) gets `Idle` right after each `result`.
  Why: Claude itself says when it is done. Anthropic's Agent SDK and
  Zed's adapter use the same line (read 2026-12-17); Claude Code
  2.1.351 writes it when the variable is set (probed 2026-12-17). After
  its input closes, Claude still waits for background work, for up to
  10 minutes, so closing it does not cut off a command still running.
  Not chosen: waiting for `background_tasks_changed` to list nothing
  (the decision of 2026-12-15), because a background command that
  never ends, e.g. a dev server, would keep Claude alive forever, and
  the list misses a subagent that starts in the foreground; the SDK
  does not use it for these reasons. And the supervisor reading
  Claude's lines itself, because it must not know any tool's format.
  Cost: `idle` may come while a background shell command still runs;
  Claude then ends it after its own wait (backlog). Not yet probed with
  a background command running.

- **TD16.** How a tool's process ends with its supervisor, in
  `internal/harness/proc`, for every harness (decided 2026-12-15, the
  human). On Linux, the tool is started with `Pdeathsig: SIGTERM`, from
  a goroutine that holds `runtime.LockOSThread` from before `Start`
  until `Wait` returns. When the supervisor ends on purpose, or gets
  SIGTERM, SIGINT, or SIGHUP, it sends the tool SIGTERM (`cmd.Cancel`),
  and after 10 seconds Go kills it (`cmd.WaitDelay`).
  Why: the OS does it, whatever the tool is, so it does not depend on
  how a tool reacts to its input closing (measured only for Claude
  Code). SIGTERM first lets the tool clean up; claude exits with code
  143 within 0.7 s (measured 2026-12-02).
  Not chosen: `Pdeathsig: SIGKILL`, because the tool could not clean
  up; and waiting for Codex (0008), because the code is the same, in
  the one helper every adapter uses.
  Cost: when the supervisor is killed with SIGKILL, nobody is left to
  send a second signal, so a tool that ignores SIGTERM runs on; SD21
  then refuses a second process. `Pdeathsig` follows the thread that
  started the tool, not the process (measured 2026-12-02), so a thread
  that is not held kills the tool at a random moment. macOS and
  Windows are owed (`docs/other-systems.md`); they build with a
  fallback that does neither.

## Risks and rollout

- Claude Code's stream and session file are not documented, and it
  updates itself often (2.1.345 to 2.1.346 in two days). The adapter
  reads only the keys it needs, skips what it does not know, and the
  real-Claude tests and `scripts/claudekeys` catch changes.
- A change of a setting to `default` while a process lives (`set_model`
  with the default) was not measured. Chunk 6 starts with that probe;
  if no request does it, the change waits for the next process.
- macOS: nothing was measured there, and it has no `Pdeathsig`. The
  code builds and the Unix parts are shared; the macOS gap is in the
  backlog.
- A supervisor that crashes leaves its lock and socket file; the lock
  is freed by the system, and a socket file that nobody listens on is
  removed by the next supervisor.

## Open questions

- **Q1.** What does a row of `surprises` hold: only the line's shape
  (key names and types), or also its values, which may hold the user's
  code and messages? Open (the human, 2026-12-14: decided later). It
  blocks only the chunk that writes the table, not chunks 1 and 2.

- **Q2.** Which of the caller's environment variables reach the agent
  tool? When an agent (e.g. the lead in Claude Code) runs `agent send`,
  the new tool inherits its environment, e.g. `CLAUDECODE`,
  `CLAUDE_CODE_SESSION_ID`, and a messaging token. A real run of
  `scripts/agenttry` from inside Claude Code started and answered, so
  they do not break the start; what Claude does with them is not
  probed. Settle it in chunk 2, with the environment field of the
  harness's start options (found 2026-12-17).
  **Decided 2026-12-17 (the human):** the tool starts as it would from
  a terminal. The Claude harness leaves out the 16 variables a running
  Claude Code session sets for its own commands (its ids, its process,
  its messaging token); every other variable is kept, and
  `StartOptions.Env` adds sliceflow's own. Why: a child started from
  inside a session was probed, and gets all 16 with the parent's values
  (`docs/research/claude-code-headless.md`); a run from a terminal has
  none, and is the tested case. Claude Code then makes its own for the
  commands it runs. Not chosen: passing them all, whose effect is
  unknown; and passing only a short allowed list, which would drop
  users' keys, proxies, and settings.
