# Claude Code in the background: what we measured

Written 2026-11-30, for the slices `agent-start` and `agents`. Every item
under "Measured" was run on one machine: Linux (WSL2), Claude Code
2.1.332 (the later section of 2026-12-02 used 2.1.334), with the Haiku and Sonnet 5.5 models and tiny prompts. Nothing
here was tested on macOS or Windows. Claude Code is not documented on
these points, so run the probes again after a big update.

"Measured" means we ran it and saw it. "From docs or search" means we
read it and did not run it. "Not tested" means we do not know.

## How the probes were made

- A scratch git repo with one commit, so `git status` and `git diff` have
  something to show.
- `claude -p "<prompt>" --model haiku --output-format stream-json
  --verbose`, with the flags named in each section.
- A small Go program (about 50 lines) that starts claude with
  `os/exec`, and can set `Setsid` and `Pdeathsig`. It is not kept.
- Python scripts that send JSON to claude's stdin, send signals, and read
  the session file. They are not kept.
- Limits of the method: one machine, one version, short runs.

## Starting a run

Measured:

- `claude -p` starts in under a millisecond. The first event, `system`
  with `subtype: init`, carries the session ID and the model.
- `--output-format stream-json` needs `--verbose`.
- `--session-id <uuid>` makes claude use the ID we give. The session file
  is then named after it, so sliceflow knows the session before claude
  starts.
- A missing `claude` program fails at once: `executable file not found in
  $PATH`.
- A bad model name is **not** caught at the start. Claude still prints
  `init` with a session ID, then prints `[claude-code:unrecognized_model]
  ...`, writes a `result` with an error, and exits with code 1 after about
  2.6 seconds. The `[claude-code:...]` line is not JSON. We sent stdout and
  stderr to one file, so we do not know which of the two it came from. A
  reader of that file must skip lines it cannot parse.
- `--effort` takes `low`, `medium`, `high`, `xhigh`, or `max`. From the
  help text, not run.

## The events of one run

Measured, in order, for a short run: `system` (`init`), `assistant`,
`rate_limit_event`, `result`. With a command, there are also `user`
events for the command's result.

The tools of a headless run, from `init`: `Task`, `Bash`, `Edit`, `Read`,
`Write`, `NotebookEdit`, `Monitor`, `WebSearch`, `ToolSearch`, `Skill`,
and several more. There is **no `Grep` and no `Glob`** tool in this
version, so searching goes through `Bash`. The user's connected MCP
servers (mail, drive, calendar, docs) are in the session too.

## Staying alive, and stopping

Measured, with a run that waited on `sleep 45` or `sleep 47`:

| What we did | claude | its `sleep` command |
|---|---|---|
| Started with `Setsid`, killed the supervisor with SIGKILL | kept running | kept running |
| `Pdeathsig=SIGKILL`, killed the supervisor | died | **kept running, orphaned** |
| `Pdeathsig=SIGTERM`, killed the supervisor | died | died |
| SIGTERM to claude's process group | exited | ended |

- Claude runs each command from its `Bash` tool in its **own session and
  process group**, not in claude's. A signal to claude's group alone does
  not reach the command in principle. In practice SIGTERM works because
  claude stops its commands before it exits. A SIGKILL cannot be caught,
  so claude cannot do that.
- `Pdeathsig` exists on Linux only. macOS needs another way. Not tested.
- In Go, `Pdeathsig` follows the thread that started the child, not the
  process. Measured on 2026-12-02, see "SIGTERM, SIGINT, SIGKILL, and the
  thread" below.

### A stop in the middle of a turn

Measured, with `sleep 30` running:

| Signal | `result` event | `cost-state` | Exit code | Usage left |
|---|---|---|---|---|
| SIGTERM to claude | yes | yes | **0** | complete |
| Supervisor killed, `Pdeathsig=SIGTERM` | **no** | yes | (none: the supervisor is dead) | complete |
| SIGKILL | no | no | -9 | token usage per answer only |

- On SIGTERM claude interrupts the command, writes a last answer, and
  exits cleanly. The exit code 0 is the same as a normal end. An earlier
  trial gave 143, so the exit code alone cannot tell "finished" from
  "stopped". On 2.1.334 SIGTERM gave 143 and no `result` event (see
  "SIGTERM, SIGINT, SIGKILL, and the thread").
- After SIGKILL the command (`sleep 30`) was still running. It was
  stopped by hand.

## Usage

Measured. Claude saves usage in three places.

**1. The `result` event, in the output, after every turn:**

- `total_cost_usd`: the cost in USD.
- `usage`: tokens: `input_tokens`, `output_tokens`,
  `cache_read_input_tokens`, `cache_creation_input_tokens`, and
  `output_tokens_details.thinking_tokens`.
- `modelUsage`: one entry for each model, with the tokens and `costUSD`.
- `duration_ms`, `duration_api_ms`, `num_turns`.
- `model_usage_since_last_result`: the usage since the previous `result`.
- `costBasis` is `"list"`: the cost is an estimate at list price, not a
  bill.

**2. A `cost-state` entry in the session file,** with the same totals and
`modelUsage`.

**3. A `usage` block on every `assistant` entry in the session file,**
with the model and the tokens of that call. No cost in USD.

### How the numbers add up

- Inside one process, the `result` totals grow over turns. The second
  `result` of a chat run had the cost of both turns.
- After `--resume` in a new process, `total_cost_usd` and `modelUsage`
  are totals for the **whole session** (0.00221, then 0.00433), but
  `usage` covers only the new process. Do not mix the two.
- The cost of one run is the total at its end minus the total at the end
  of the run before. For the test: 0.00433 - 0.00221 = 0.00212.
  `model_usage_since_last_result` holds the usage of the new run. Its token
  numbers matched. We did not read its cost value.

### Cautions

- The same model answer appears **2 or 3 times** in the session file
  (the text and the command call are separate entries). Adding the entries
  gave 2,148 output tokens. Grouping by `message.id` gave 716, the right
  number. A reader must remove the duplicates.
- After SIGKILL there is no `cost-state` and no USD. The tokens per answer
  remain. The USD would need a price table of our own. Not built.
- After a kill by the supervisor's `Pdeathsig=SIGTERM` (measured once,
  with a command running): claude and its command both died, the output
  has **no `result` event**, and the session file **has a `cost-state`
  with the USD**. Its tokens matched the one `assistant` entry exactly
  (146 output, 9,444 cache read, 11,246 cache creation). So with a
  graceful stop the USD and tokens are saved, but the `result` event is
  not, and the supervisor must read the usage from the session file.
  The `cost-state` covers the calls made before the stop, not the answer
  that was never made. One trial only.

### Plan limits

The `rate_limit_event` has, for the `five_hour` and `seven_day` windows, a
`utilization` number and a reset time, and a status. This is the "how
close is the user to their limit" data.

## Changing the model in a run

Measured, with `--input-format stream-json --output-format stream-json
--verbose`, and a message sent to stdin as one JSON line:

```
{"type":"control_request","request_id":"req_1","request":{"subtype":"set_model","model":"sonnet"}}
```

- Claude answers with a `control_response` of `success`, and prints a new
  `init` with the new model.
- Between turns: the next answer came from the new model. The last
  `result` listed **both** models, and the costs added up.
- During a turn, while a command was running: the steps before the switch
  stayed on the old model. The next call to the model, in the same turn,
  used the new model. So a switch takes effect at the next call.
- It works only while stdin stays open. A one-shot `claude -p "prompt"`
  cannot switch. Switching in a one-shot run would mean a new run with
  `--resume` and another `--model`. Not tested.
- The turn after the switch cost about 25 times more (0.058 against
  0.0024). Part is the price of the model. Part may be that the other
  model reads the conversation again without a saved cache. Not tested
  separately.

## What can change during a run

Measured on 2026-12-01, with `--input-format stream-json` (a chat run,
stdin kept open). A one-shot `claude -p "prompt"` run has no stdin to
send to, so nothing in it can change.

| Setting | Can it change in a run? | Where claude records the value |
|---|---|---|
| Model | Yes: `set_model` (see above) | `init` event (`model`), and every `assistant` entry |
| Permission mode | **Yes: `set_permission_mode` worked.** A `touch a.txt` was denied in the default mode. After the switch to `acceptEdits`, `touch b.txt` ran and the file existed. | `init` event (`permissionMode`), and every `user` entry in the session file |
| Reasoning effort | No request found: `set_effort` gave `Unsupported control request subtype`. `set_max_thinking_tokens` was accepted, and its effect was not checked. `init` has a field `per_turn_effort_active`. | Not in `init`. In the session file: `output_config.effort` in each `api-request` entry, and `perTurnEffort` on `assistant` entries. It was `low` after `--effort low`. |
| The allow and disallow tool lists given with flags | Not tested | Not in `init` and not in the session file |

- So the model, the permission mode, and the effort are all recorded by
  claude, call by call, in its session. A record kept by sliceflow would
  copy a value that can go out of date.
- With no `--model`, sliceflow does not know the model. The session does.
- The words `read` and `write` of `--allow` are sliceflow's own. Claude
  never sees them, so the session cannot give them back.
- The probe sent each request to a Haiku run, once.

## The session file

Measured:

- Claude writes `~/.claude/projects/<folder>/<session-id>.jsonl`. The
  folder name is made from the working directory. We did not read the
  rule for the name.
- It is written **while claude works**, in bursts (26 lines at once), at
  the same moments as the output.
- It has many internal entry types besides `user` and `assistant`, for
  example `cost-state`, `tools-used`, and `attachment`. The format is not
  documented, so a reader must skip entries it does not know.
- It holds the account and organization IDs of the user in its first
  lines. Never copy it into a repo, a bug report, or a log.
- Old sessions are deleted by Claude Code after 30 days by default
  (from the docs).

## Permissions in a background run

Measured, with `-p` and no one to answer a question:

- With no flags, claude ran `git status`, `git log --oneline`, and `ls`
  without asking. It **denied** a file written with the `Write` tool and
  `touch` through `Bash`. The agent kept going, and the denials are in the
  `result` event, under `permission_denials`.
- With `--permission-mode plan`, the same commands ran and the writes were
  refused. The refusals were **not** listed in `permission_denials`,
  because the mode refused them and no question was asked.
- With `--allowedTools` and `--disallowedTools`, the allowed commands ran
  and the rest were denied.
- Tested with an allow list of `ls`, `cat`, `head`, `tail`, `wc`, `pwd`,
  `grep`, `rg`, `git status`, `git log`, `git diff`, `git show`, and no
  editing tools:

| Command | Result |
|---|---|
| `git diff`, `cat a.txt`, `cat a.txt \| wc -l`, `git status && ls` | allowed |
| `cat a.txt > out.txt` | denied (claude sees the redirect) |
| `find . -delete`, `git branch x`, `sed -i` | denied |
| **`git diff --output=out.txt`** | **allowed, and it wrote the file** |

- So a command that is read-only by name is not read-only with every flag.
  `--output` of `git diff` writes a file. We expect the same for `git log`
  and `git show`. We did not test those.
- A denial is also its own event in the live output, **before** the
  `result`: `{"type":"system","subtype":"permission_denied",
  "tool_name":"Bash","tool_use_id":...,"message":"...needs approval..."}`.
  It has the tool name and the reason, not the command: the command is in
  the earlier `assistant` entry with the same `tool_use_id`. So the
  denials are not lost when `result` never comes. Measured once, in a run
  that ended on its own. Not checked for the plan mode, whose refusals
  were not in `permission_denials`.
- Claude has a built-in set of read-only commands that run with no
  question. Its list is not published. The docs and the behavior may
  differ (a docs issue says so).

## From docs or search, not run

- Claude Code has a sandbox: `sandbox.enabled`. macOS uses Seatbelt, Linux
  uses bubblewrap (with `socat`). Sandboxed commands write only in the
  working directory by default. If the sandbox cannot start, claude
  warns and runs unsandboxed, unless `sandbox.failIfUnavailable` is true.
  We did not test it under `claude -p`.
- Codex has the sandbox modes `read-only`, `workspace-write`, and
  `danger-full-access`, and a separate approval policy. We did not run
  Codex: it is not installed here.
- Streaming input is the way to send messages to a running claude, and
  the SDK docs call it the recommended mode.
- Other tools: Vibe Kanban reads claude's output and streams it to the
  browser by SSE (a third-party write-up, and it is ending). Some tools
  read the session files and push them over WebSocket. We did not read
  their code.

## Not tested

- macOS and Windows: everything above.
- A detached job that claude's agent starts on purpose: `setsid` was
  measured (2026-12-01), `nohup` and a plain `&` on 2026-12-02. A double
  fork was not.
- The cost value in `model_usage_since_last_result`.
- A session file for a run that failed at the start, for example a bad
  model.
- Whether `Bash(sliceflow *)` matches on a whole word.
- A `--allow write`: whether allowing `Bash` runs every command.
- The rule for the folder name of the session file.
- Whether switching the effort level works the same as switching the
  model.

## Checked after the spec review (2026-12-01)

Measured once each, with Haiku, in a scratch repo:

- **A denial by the allow list and a denial by the deny list both show as a
  `permission_denied` event** in the live output, and in `permission_denials`
  of the `result`. Case A: only `Read` allowed, `touch a2.txt` denied; the
  event says "touch in '<folder>/a2.txt' needs approval...". Case B: `Bash(ls *)`
  allowed and `Bash(touch *)` disallowed; the event says "Permission to use Bash
  with command touch b2.txt has been denied." The file was not made in either.
- **`--effort huge` is not an error.** Claude prints "Warning: Unknown --effort
  value 'huge' - ignoring it and using the default effort. Valid values: low,
  medium, high, xhigh, max.", runs with the default effort, and exits with
  code 0. A bad `--model` is different: the run ends with an error (see
  "Starting a run").
- **`git log --output=<file>` and `git show --output=<file>` both write the
  file.** So the `--output` flag is a hole in all three, not only `git diff`.
- **A bad `--model` (measured once, 2026-12-01).** Claude exits with code 1.
  On standard output, the `result` event has `subtype` **`success`** and
  `is_error` **true**, with `api_error_status` 404, and the text "There's an
  issue with the selected model (nosuchmodel). It may not exist or you may not
  have access to it. Run --model to pick a different model." The line
  `[claude-code:unrecognized_model] {...}` is on **standard error**, not on
  standard output. A session file was written for the session id, so a
  failed start still has a session. So "failed" must be decided from
  `is_error` and the exit code, not from `subtype`.
- **A run with stdin left open prints "Warning: no stdin data received in 3s,
  proceeding without it..."** and waits 3 seconds. A one-shot run should be
  started with stdin from `/dev/null` (or the null device) to avoid the wait.
  The warning is a line that is not JSON.

## Can `--allow read` be strict? (2026-12-01)

Measured once each, with Haiku, `touch <file>` as the action, `-p`, stdin from
the null device. The user's allow rule was given with `--settings
'{"permissions":{"allow":["Bash(touch *)"]}}'`.

| Flags | `touch` ran? |
|---|---|
| a `.claude/settings.json` in the folder allowing `touch`, and no other flag | **no**: the file in the folder was not applied in this scratch folder (cause not found; trust of the folder is a guess) |
| the allow rule + `--allowedTools Read` | **yes** |
| the same + `--setting-sources user` | **yes** (the `--settings` flag is its own source) |
| the same + `--permission-mode dontAsk` | **yes** |
| the allow rule + `--allowedTools Read` + `--disallowedTools "Bash(touch *)"` | no: **a deny rule beats an allow rule**, for the command it names |
| the allow rule + `--tools Read` | no: the session has **no `Bash` tool**, so no command can run |
| the allow rule + `--tools Read,Bash` + `--disallowedTools Edit Write NotebookEdit` | **yes**: the file tools are gone, `Bash` still runs `touch` |

- So a list of allowed commands (`--allowedTools`) cannot make `read` strict: an
  allow rule from the user's own loaded settings still applies. A deny rule can
  block a command that we name, and not "every other command".
- `--tools Read` is strict, and it also removes `ls`, `git diff`, `rg`, and
  every other command.
- Not tested: whether `--setting-sources` can drop the user's own allow rules
  (the user-level file of this machine has none), whether `--tools Read` also
  removes tools of connected servers, and `--strict-mcp-config`.

## Which processes stop with the agent? (2026-12-01)

Measured once on Linux (WSL2), Haiku, `-p`. The agent ran one command that
started two jobs that only wait: a normal one, in the foreground (`attached`),
and one in the background with `setsid` (`detached`).

- **Where each one sits in the process tree.** `attached` is a descendant of
  claude (its chain of parents reaches claude). `detached` is not: its parent
  chain went to a system process (pid 591, 590, 2), because its shell ended and
  `setsid` moved it out. A walk of `/proc` before any kill listed `attached`
  among claude's descendants and did not list `detached`.
- **SIGTERM to claude:** `attached` ended, `detached` kept running.
- **A snapshot of claude's descendants, then SIGKILL to claude and to the
  snapshot:** `attached` ended, `detached` kept running.
- So a process in the tree is "bound" to the agent, and a process that left the
  tree on purpose is "detached", and both ways of stopping treat them in that
  way. No subreaper was needed.
- Not tested: other ways to detach (a double fork), jobs that change their
  own process group, containers, and macOS (the tree would be read with
  `ps`, not `/proc`). `nohup` and a plain `&` were measured later, see
  "SIGTERM, SIGINT, SIGKILL, and the thread".

## SIGTERM, SIGINT, SIGKILL, and the thread (2026-12-02)

Measured on Linux (WSL2), Claude Code **2.1.334**, Haiku, in a scratch repo.
The agent ran one Bash command that waits, and one second later we sent the
signal to claude's process (claude was started with `Setsid` from a Python
script, stdin closed, output to a file). Two runs for SIGTERM with the
three-job command, two with the one-job command, one run of each other
cell.

The commands: **three jobs** = `nohup sleep 61 &` and `sleep 62 &` (both in
the background) and `sleep 63` last; **one job** = `timeout 100 sleep 63`.

| Signal to claude | Exit code | `result` event | Jobs after |
|---|---|---|---|
| SIGTERM (4 runs, same every time) | **143** | **none** | all gone: the foreground job and both background jobs (`nohup`, plain `&`) |
| SIGINT (2 runs) | **0** | yes: `subtype: error_during_execution`, **`is_error: true`**, `terminal_reason: aborted_tools`, no result text | all gone |
| SIGKILL (1 run) | -9 | none | **all three kept running**, orphaned |

- **This differs from the 2026-11-30 table above** (SIGTERM: exit 0, a
  `result` event). That table was measured on 2.1.332, with `sleep 30`. Here
  SIGTERM gave exit 143 and no `result` in all 4 runs. The exit code and the
  `result` event of a stopped agent depend on the version, so sliceflow must
  not read them to tell "stopped". The supervisor already decides that by
  itself: it knows it asked the agent to stop (`supervisor-stopped`).
- **SIGINT ends with exit code 0 and an error result.** A reader that looks
  at the exit code alone calls it `finished`. The rule `record-at-end`
  (exit 0 **and** `is_error` false) is needed for this case. The `result`
  event holds `is_error: true`, so the reader of the output must be built.
- **Both SIGTERM and SIGINT stop the agent's jobs,** background ones too, as
  long as they are in claude's tree. Only SIGKILL leaves them. This matches
  the 2026-12-01 section: a job moved out of the tree with `setsid` is not
  stopped by any signal.
- **Usage after each signal** (checked in the session files of these runs,
  by `message.id`, not by entry):

  | Signal | `result` event in the output | `cost-state` (USD) in the session file | Tokens in the session file |
  |---|---|---|---|
  | SIGTERM (3 runs) | none | **yes** | yes |
  | SIGINT (2 runs) | yes, same USD as the file | **yes** | yes, same as the `result` |
  | SIGKILL (1 run) | none | **none** | yes, per answer |

  So after SIGTERM or SIGINT the cost is in the **session file**, and after
  SIGTERM it is not in the output. A reader of the output alone loses the
  cost of a stopped run. The session file is the one place that has it
  after every stop but SIGKILL.
- **Not tested:** a signal while claude is thinking, not running a command;
  whether a `cost-state` written after SIGTERM includes the call in flight;
  macOS and Windows.

### Claude 2.1.334 blocks a bare `sleep`

A Bash command that starts with `sleep N` (alone, or `sleep 63; echo end`) is
refused with `Blocked: standalone sleep ...` and the hint to use `Monitor` or
`run_in_background`. Our first probes of 2026-12-02 never started their
`sleep` because of it. A test agent that must wait should run something else,
e.g. `timeout 100 sleep 63`, or put the `sleep` after another command. When
claude is told to run `sleep` in the foreground, it may also move it to a
background task and end its turn while the task runs; the signal then hits a
claude that has already printed its `result`.

### `Pdeathsig` follows the thread, not the process

A small Go program (not kept) started `sleep 30` with `Pdeathsig: SIGTERM`
from a goroutine, and looked at `/proc/<pid>/stat` one second later. The
main process stayed alive in every case.

| Goroutine that started the child | Child after 1 s |
|---|---|
| No thread lock, goroutine ended | **running** |
| `runtime.LockOSThread()`, goroutine ended without unlock (so its thread ended) | **dead** (zombie, `Z`) |
| `runtime.LockOSThread()`, goroutine still running | running |

- So the signal fires when the **thread** that called `Start` ends, even
  while the process lives. The supervisor must hold the lock from before
  `Start` until `Wait` returns.
- Case 1 is not a promise: Go may end an idle thread whenever it wants. The
  child lived only because the runtime did not.

## Event types: the output stream versus the session file (2026-12-02)

Measured on 2.1.334, by counting the `type` and `subtype` fields only.

| Source | Size | Types found |
|---|---|---|
| Output of `claude -p --output-format stream-json` (9 capture files of our probes, 54 events) | longest line 33 KB | `system` (subtypes `init`, `thinking_tokens`), `assistant`, `user`, `rate_limit_event`, `result` |
| Session files from everyday use (69 files, 8,920 entries) | longest line **128 KB** | 21 types: `assistant`, `user`, `system` (subtypes `turn_duration`, `away_summary`, `local_command`, `bridge_status`, `compact_boundary`, `informational`), `attachment`, `api-request`, `api-request-blob`, `api-request-shape`, `queue-operation`, `cost-state`, `tools-used`, `mode`, `permission-mode`, `ai-title`, `last-prompt`, `file-history-snapshot`, `file-history-delta`, `session-owner`, `bridge-session`, `derived-from`, `data-flow-records`, `atis-latch` |

- **They are two different formats.** `result` and `rate_limit_event` are in
  the output stream only. The session file has 18 types that the stream does
  not, mostly bookkeeping. Even `system` has other subtypes in each. So the
  session file cannot replace the output stream: **`result` (with
  `is_error`) is not in the session file.**
- **Each has its job.** The output stream gives the end of the run and the
  live events. The session file gives the whole conversation and the
  usage (`cost-state`), also after a stop.
- **Lines over 64 KB are real** in the session files (128 KB). The output
  stream stayed under 34 KB in our probes, because claude cuts a tool's
  output at about 30 KB. A reader of the session file needs a bounded line
  reader too, so `readLines` should stay generic (it takes an `io.Reader`).
- The docs name more output types than we saw: `stream_event` (only with
  `--include-partial-messages`), `system` subtypes such as `status` and
  `compact_boundary`, tool progress, and auth status. These come from
  third-party pages, and we found no complete official list. Check a type
  against a real run before relying on it.
- A reader must treat an unknown type as "some other event", never as an
  error: new types appear with new versions.

## SQLite as the store of run records

Decided by the human on 2026-12-01 for `agent-start` (SD17).

Measured on 2026-12-01 with a throwaway Go program and `modernc.org/sqlite`
v1.63.0 (pure Go, no C compiler), Linux (WSL2), ext4 disk, 32 cores. The
program is not kept. For `agent-start`, SD17.

**Size and build.** The driver adds about 5 MB to a program: 6.3 MB
against 1.4 MB for Linux, 6.2 against 1.5 for macOS (arm64), 6.2 against
1.6 for Windows. All three built from Linux with `CGO_ENABLED=0`, in about
8 seconds each, and the Linux one is a static binary. sliceflow today is
3.3 MB (stripped). The macOS and Windows builds were not run.

**Settings used.** WAL, `busy_timeout` 5000 ms, one connection per process,
`synchronous` FULL (every commit is synced) unless said.

**Many processes at once** (each one a separate process, one run each, a
heartbeat update at the given interval, 2 reader processes):

| Processes | Heartbeat | synchronous | Result |
|---|---|---|---|
| 8 | 200 ms | FULL | 0 errors. Heartbeat 5 ms, read 0.2 ms. |
| 20 | 200 ms | FULL | 0 errors. Heartbeat 5 ms (p99 20 ms). All 20 starting in the same instant: 0.56 s on average, 1.5 s at most. |
| 100 | 100 ms | FULL | **51 errors: `database is locked`**, all on the start of a run (they waited 5 s). Heartbeat p99 1.8 s. |
| 100 | 100 ms | NORMAL | 0 errors. Heartbeat 0.3 ms. |

- In all four, the run numbers (auto-increment) were unique and had no
  gaps. A start that failed left no row.
- A synced commit takes about 4 to 5 ms on this disk, so FULL can do about
  200 writes per second. The 100-process case asked for 1,000 per second.
- A real load of 100 running agents with a heartbeat every 3 seconds is
  about 33 writes per second.
- Not checked: that `synchronous=NORMAL` cannot corrupt the file and what
  it can lose after a power cut. From memory only; read
  sqlite.org/pragma.html before choosing.

**Many rows** (a table of runs with a text column of about 300 bytes of
usage JSON, an index on slice and number, and a partial index on runs that
have not ended; filled with `synchronous=OFF`, then measured with FULL; the
operating system's cache was warm):

| Runs | File | Get one run | Last 20 of a slice | Heartbeat or start (synced) | Usage of one model over all runs |
|---|---|---|---|---|---|
| 100,000 | 0.04 GB | 10 us | 46 us | 4.2 ms | 0.1 s |
| 1,000,000 | 0.40 GB | 10 us | 47 us | 4.1 ms | 0.6 s |
| 10,000,000 | 3.98 GB | 12 us | 49 us | 4.3 ms | 6.0 s |

- Filling went at 115,000 to 180,000 rows per second.
- Lookups by number or by slice, and writes, did not slow down from 100,000
  to 10,000,000 rows. Only a scan of every row grows, in a straight line.
- "Runs that are working now" went from 11 us to 250 us. The cause is the
  test: each measurement left 500 new runs that never ended, so the list
  grew to about 1,500 rows. It is not the size of the table.
- Opening the file and the first query took under 1 ms.
- Not tested: a cold cache (4 GB fits in memory here), a file on a
  network or synced folder, a power cut, macOS and Windows, and a table of
  more than 10 million rows.

## A folder of our own in `.git`

Measured once, with git 2.53.0 on Linux, for the records of runs
(`agent-start`, SD17):

- A folder `.git/sliceflow/runs/1/` with a file in it was still there after
  `git gc --aggressive --prune=now` and `git clean -fdxq`. `git fsck` printed
  nothing, and `git status` did not show it.
- From a linked worktree, `git rev-parse --path-format=absolute
  --git-common-dir` printed the `.git` folder of the main repository, so
  every worktree finds the same place.
- Not tested: macOS and Windows, a bare repository, and older git versions.
