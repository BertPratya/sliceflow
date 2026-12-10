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
  Measured again on 2.1.335, with a used id and a bad id: see "Our own
  session id (2026-12-03)".
- A missing `claude` program fails at once: `executable file not found in
  $PATH`.
- A bad model name is **not** caught at the start. Claude still prints
  `init` with a session ID, then prints `[claude-code:unrecognized_model]
  ...`, writes a `result` with an error, and exits with code 1 after about
  2.6 seconds. The `[claude-code:...]` line is not JSON. We sent stdout and
  stderr to one file, so we do not know which of the two it came from. A
  reader of that file must skip lines it cannot parse. (Measured
  2026-12-07: it goes to standard error. See "What goes to standard
  error".)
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

### Rebuilding the tokens of a run from the session file (2026-12-08)

Checked on two session files of 2.1.339 runs (Haiku): a run with a
background command (5 answers, 2 `result` lines), and the subagent run
of 2026-12-07.

- **The `assistant` entries, one per `message.id`, add up exactly to
  claude's own totals.** Background run: input 12, output 756, cache
  read 100,624, cache write 14,793, the same as `cost-state.modelUsage`
  and the `modelUsage` of the last `result`. An answer that appears
  twice has the same `usage` in both entries.
- **Thinking tokens:** each answer has
  `usage.output_tokens_details.thinking_tokens` (182 and 72 here); their
  sum is the `thinkingTokens` of `cost-state` (254). They are a part of
  `output_tokens`, not on top of it.
- **The `usage` of a `result` line is the last turn only** (the second
  `result` had output 239, against 756 for the run). Only its
  `modelUsage` is the total.
- **A subagent writes its own file:**
  `<session id>/subagents/agent-<id>.jsonl` (with an
  `agent-<id>.meta.json` next to it), next to the session file, and its
  entries have `isSidechain: true`. The main file alone gave output 530
  and cache write 12,838; with the subagent's file, 767 and 31,372,
  which is `cost-state` exactly. So a reader must read both.
- The session file is `<config>/projects/<folder name>/<session id>.jsonl`;
  `<config>` is `~/.claude`, or `CLAUDE_CONFIG_DIR` when it is set.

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
  were not in `permission_denials`. Measured again on 2.1.335, with more
  detail: see "A denial in the output stream (2026-12-03)".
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
  proceeding without it..."** (on standard error, measured 2026-12-03) and
  waits 3 seconds. A one-shot run should be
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

## Tools in the output stream: a request, then its answer (2026-12-03)

Measured on **2.1.335**: Claude Code updated itself after the probes of
2026-12-02 (2.1.334). One run with Haiku in an empty folder, with
`--allowedTools Read Write "Bash(ls)"`, and the prompt "Read notes.txt,
then run the command ls, then write its first line in upper case into
out.txt". Exit code 0, 13 lines, the longest 4.8 KB, and `out.txt` was
right. The lines in order:

| # | `type` | What is in it |
|---|---|---|
| 1 | `system` `init` | the session id, the model, the tools |
| 2 | `assistant` | `tool_use` Read |
| 3 | `assistant` | `tool_use` Bash |
| 4 | `rate_limit_event` | the plan's rate-limit window and its status |
| 5 | `user` | `tool_result` for Read |
| 6 | `user` | `tool_result` for Bash |
| 7, 8 | `system` `thinking_tokens` | `estimated_tokens`, `estimated_tokens_delta` |
| 9 | `assistant` | a `thinking` block |
| 10 | `assistant` | `tool_use` Write |
| 11 | `user` | `tool_result` for Write |
| 12 | `assistant` | a `text` block: the closing words |
| 13 | `result` `success` | `is_error` false, `result` = the same closing words, `num_turns` 4 |

Shortened (paths cut, noisy keys left out), a request and its answer:

```json
{"type":"assistant","message":{"content":[
  {"type":"tool_use","id":"toolu_013k...","name":"Bash",
   "input":{"command":"ls","description":"List files in current directory"}}]}}

{"type":"user","message":{"content":[
  {"type":"tool_result","tool_use_id":"toolu_013k...","content":"notes.txt"}]},
 "tool_use_result":{"stdout":"notes.txt","stderr":"","interrupted":false},
 "tool_result_meta":[{"id":"toolu_013k...",
   "permission_decision":{"decision":"accept","source":"config","reason_type":"rule"}}]}
```

- **Every tool call is two lines.** The request is an `assistant` line
  with a `tool_use` block: `id`, `name`, and `input`. The answer is a
  `user` line with a `tool_result` block, joined to the request by
  `tool_use_id`. Two requests can come before their two answers (lines 2,
  3, then 5, 6), so only the id pairs them, never the order.
- **The answer has a structured copy** in `tool_use_result`, and its shape
  depends on the tool: Read gives `{"type":"text","file":{"content",
  "numLines","startLine","totalLines"}}`, Bash gives `{"stdout","stderr",
  "interrupted",...}`, Write gives `{"type":"create","filePath","content",
  "structuredPatch",...}`. The `tool_result` `content` is the text the
  model saw; Read's has line numbers (`1\thello from notes`).
- **Each answer says why the tool was allowed:** `tool_result_meta` →
  `permission_decision` (`decision: accept`, `source: config`, `reason_type:
  rule`, here from `--allowedTools`). This was not in our notes before.
  It may let a later slice show which rule allowed each action.
- **One `assistant` line holds one block** in this run (one tool_use, or
  one thinking, or one text), but `content` is a list, so a reader must
  loop over it.
- **The `result` fields that `agent-start` reads did not change** on
  2.1.335: `type`, `is_error`, `result`. The `result` line has 29 keys,
  e.g. `subagent_stats`, `model_usage_since_last_result`, `safety_stops`,
  and `terminal_reason`; we never listed its keys on 2.1.334, so we cannot
  say which are new. A parser should read only the keys it needs.
- For a live view, a harness turns these pairs into normalized events
  ("read notes.txt", "ran ls", "wrote out.txt"): one more method on the
  harness, in its own package.

## A denial in the output stream (2026-12-03)

Measured on 2.1.335, Haiku, in an empty folder, with `--allowedTools Read
"Bash(ls)" "Bash(ls *)" "Bash(cat *)" --disallowedTools Edit Write
NotebookEdit`, like `--allow read`. The prompt: "Run the command touch
notes.txt with Bash, then write the word hi into out.txt with the Write
tool, then say done." Exit code 0, 15 lines, no file made.

The lines that matter, in order:

```json
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_...tn3h","name":"Bash",
  "input":{"command":"touch notes.txt && ls -l notes.txt","description":"..."}}]}}

{"type":"system","subtype":"permission_denied","tool_name":"Bash","tool_use_id":"toolu_...tn3h",
 "message":"touch in '<folder>/notes.txt' needs approval. The path is inside the working directories for this session ('<folder>'), and Claude Code asks before a shell command creates, changes or removes files there."}

{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_...tn3h","is_error":true,
  "content":"touch in '<folder>/notes.txt' needs approval. ..."}]},
 "tool_result_meta":[{"id":"toolu_...tn3h","non_execution_kind":"user-rejected",
   "permission_decision":{"decision":"reject","source":"config"}}]}

{"type":"result","subtype":"success","is_error":false,"result":"The `touch notes.txt` command was blocked, ...",
 "permission_denials":[{"tool_name":"Bash","tool_use_id":"toolu_...tn3h",
   "tool_input":{"command":"touch notes.txt && ls -l notes.txt","description":"..."}}]}
```

- **The `permission_denied` event has the same shape as on 2.1.334:**
  `tool_name`, `tool_use_id`, and `message` (the reason), and no input.
  It comes right after the request and before the answer.
- **The input is only in the request** (the `tool_use` with the same id)
  while the run works. A reader that saves a denial when it sees it must
  remember the inputs of the requests by id. The `result` has the input
  too, in `permission_denials[].tool_input`, but only at the end, and not
  after a stop.
- **The answer to a denied request is marked:** `is_error: true` in the
  `tool_result`, its content is the same reason text, and
  `tool_result_meta` has `non_execution_kind: "user-rejected"` and
  `permission_decision.decision: "reject"`. An allowed request has
  `decision: "accept"` and no `non_execution_kind`.
- **A tool in `--disallowedTools` is not denied: it is gone.** The agent
  never asked for Write. Its closing words: "There is no Write tool in
  this session, so `out.txt` can't be written with it." So no
  `permission_denied` and no entry in `permission_denials`: the record
  of a run lists no denial for a tool that `--allow read` takes away.
  Only a request that reaches the permission check is a denial (here,
  Bash).
- **A denial is not an error of the run:** exit code 0, `is_error` false,
  subtype `success`. The agent did not try another way, and said so.

### The stdin warning goes to standard error

The warning "no stdin data received in 3s" was already measured on
2026-12-01 (see "Starting a run"). New on 2.1.335: it goes to **standard
error**, and with `< /dev/null` there is neither the warning nor the wait.
Go's `exec.Cmd` with no `Stdin` reads from the null device, so the
supervisor does not get it; otherwise this line would be a `Text`, and
the last `Text` is a candidate reason.

## Our own session id (2026-12-03)

Measured on 2.1.335, Haiku, stdin from `/dev/null`, standard output and
standard error kept apart. The id was a random version-4 UUID.

| Case | Exit code | Standard output | Standard error | Session file |
|---|---|---|---|---|
| `--session-id <new uuid>` | 0 | `init` and `result` both have `session_id` = our id | empty | `~/.claude/projects/<folder>/<our id>.jsonl`, 35 lines |
| The same id again, in a new run | **1** | **empty** | `Error: Session ID <id> is already in use.` | unchanged: still 35 lines |
| `--session-id not-a-uuid` | 1 | empty | `Error: Invalid session ID. Must be a valid UUID.` | none |

- **`--session-id` still works:** sliceflow can make the id itself and
  know it before claude starts. The id in `init` is the one we gave, so
  comparing them checks that a new version still honours the flag.
- **A used id is refused, not resumed.** Claude does not continue the
  old session and does not touch its file. To continue a session is
  `--resume`, a different flag (not tested here).
- **Both errors come before any event:** no `init`, no `result`, nothing
  on standard output. The reason chain of `record-at-end` takes the last
  line that is not JSON, so the reason is claude's own error line.
- Not tested: an id in upper case, or a UUID of another version than 4.

## The title of a session (2026-12-03)

Measured on 2.1.335, by reading session files and with one probe.

- **`claude -p` gives a session no title.** Of 72 session files from our
  `-p` probes (2.1.332 to 2.1.335), none has a title entry. Both of the
  everyday chat sessions on this machine have `ai-title` entries, e.g.
  `{"type":"ai-title","aiTitle":"Ctrl+click navigation in Go",...}`,
  written many times over a session (293 entries in a long one), always
  the same text in what we saw. So the title that the chat shows is made
  by the model, in the chat only.
- **`-n, --name <name>` sets a title,** with `-p` too. Its help: "Set a
  display name for this session (shown in the prompt box, /resume picker,
  and terminal title). Also names a new cloud session." One probe with
  `--name "fix the typo in README"`, exit code 0:
  - the session file got `{"type":"custom-title","customTitle":"fix the
    typo in README"}` and `{"type":"agent-name","agentName":"..."}`, four
    times each;
  - **standard output got a new line type:** `{"type":"system","subtype":
    "session_title_changed","title":"fix the typo in README",...}`. It
    was not in any earlier probe, because none used `--name`. The parser
    of `agent-start` does not know it, so a run with `--name` would list
    it as "not understood" until it is added to the known types.
- Not tested: how the `/resume` picker shows a `-p` session with no
  title (probably its first prompt), and a title with new lines or a very
  long one.

## Checking a new version for new keys (2026-12-03)

sliceflow reads only the few keys it needs, and Go ignores the rest, so
a new key never breaks a run. To learn what a new version of Claude Code
offers, compare the key paths of a probe with the saved list:

```
go run ./scripts/claudekeys -compare docs/research/claude-keys.txt new-probe.jsonl
```

It prints `+ path` for each key path that is new, and `- path` for each
one that the probe did not have. A `-` is often only a feature the probe
did not use (a run with no tools has no `tool_use` paths), so a probe
for this should use tools and a denial, like the probes of 2026-12-03.
Each path starts with the line's type, e.g. `result: subagent_stats.spawned`;
ids and model names that are keys are written `<id>` and `<model>`.
Write what is new into this file, then save the new list:
`go run ./scripts/claudekeys <probe files> > docs/research/claude-keys.txt`.

The saved list has 248 paths, from three runs on 2.1.335: the denial
probe, and two runs of "Say hi." (one with no stdin). The tools probe of
the same day (Read, Bash, Write) was lost when the scratch folder was
cleared, so the answers of Read and Write (`tool_use_result.file...`,
`tool_use_result.structuredPatch`) are not in it yet; the next probe with
those tools adds them.

What the parser does not understand at run time (a type it does not
know, a key it needs that is missing or has the wrong type, a denial seen
only in the result) is saved in the record of each run instead (rule
`record-at-end` of `agent-start`).

## What goes to standard error (2026-12-07)

Four runs on 2.1.337, `-p --output-format stream-json --verbose`, with
`< /dev/null`, and standard output and standard error saved to separate
files:

| Run | Exit code | Standard error | `result` |
|---|---|---|---|
| a Bash command that fails (`ls missing-file.txt`) | 0 | empty | `is_error` false |
| a Bash command that claude blocks (a folder outside the working folder) | 0 | empty | `is_error` false |
| WebSearch (no Reddit results came back) | 0 | empty | `is_error` false |
| `--model nosuchmodel` | 1 | one line | `is_error` true |

- **A command that fails is not a failed run.** The command's own error
  (what a terminal shows in red) comes back inside standard output, in
  the `tool_result` of a `user` line: `"content":"Exit code 2\nls: cannot
  access 'missing-file.txt': No such file or directory","is_error":true`.
  Claude's own standard error stays empty, and the run exits 0. A
  blocked command looks the same, with claude's reason as the content.
- **WebSearch writes nothing to standard error.** Its answer is in
  standard output, like any tool.
- **The bad-model line goes to standard error.** This settles the open
  point of "Starting a run": the whole of standard error is
  `[claude-code:unrecognized_model] {"model":"nosuchmodel","query_source":"sdk"}`.
  Standard output still has `init` and a `result` with `is_error` true,
  `subtype` "success", and the readable text "There's an issue with the
  selected model (nosuchmodel). It may not exist or you may not have
  access to it. Run --model to pick a different model."
- **So the order of the reasons in `record-at-end` matters:** the error
  text of the result comes first. The last line of standard error alone
  would give the code-like `[claude-code:unrecognized_model] {...}` line.
  Until the parser is in `Run`, a bad model's reason is that line.
- Not tested: a crash of claude itself, an API error in the middle of a
  run, an expired login, and a full disk; each may write to standard
  error.

**Out of turns** (same day, `--max-turns 1`, a task that needs two
commands): exit code **1**, standard error empty, and a `result` with
`"subtype":"error_max_turns"`, `"is_error":true`, `"num_turns":2`, **no
`result` key**, and the words in a new key, `"errors":["Reached maximum
number of turns (1)"]`. So the error text of a result is not always in
`result`. The parser of `agent-start` now reads `errors` when an error
result has no `result` (before, the reason would have been `exit code
1`).
- In all five runs of this day, a run that failed exited with a code
  other than 0. A run that exits 0 with `is_error` true was not seen;
  the rule `record-at-end` still treats it as failed.

## Background commands, leftover jobs, and subagents (2026-12-07)

Five runs on 2.1.337, Haiku, `-p --output-format stream-json --verbose`,
`--allowedTools Bash`, with standard output going through a pipe to
`cat`, so that the pipe closes only when every write end is closed. We
timed claude's exit and the close of the pipe, and listed what was still
running one second later.

| Run | Claude exits | Pipe closes | Left running |
|---|---|---|---|
| `run_in_background`: `sleep 61; echo finished > done.txt`, "wait for it" | 68.0 s | 68.0 s | nothing |
| `run_in_background`: `sleep 62; ...`, "do not wait, reply started" | 66.8 s | 66.8 s | nothing |
| a plain `&`: `python3 -c "...sleep(45)" > /dev/null 2>&1 & echo launched` | 4.4 s | 4.4 s | the python job |
| a plain `&` with no redirect: `python3 -c "...sleep(46)" & echo launched` | 4.3 s | 4.3 s | the python job |
| a subagent (`Agent` tool) that runs a 48 s command | 58 s | (not timed) | nothing |

- **A headless run waits for its background commands.** Even when told
  not to wait, claude wrote its `result` ("started") after 3.7 s, and
  then did **not** exit. When the command ended, standard output got
  `system/task_updated` (`"status":"completed"`), `system/task_notification`,
  `system/background_tasks_changed` (`"tasks":[]`), then **a second
  `system/init`, a new turn, and a second `result`**, and only then did
  claude exit. In the "wait" run the first `result` said "The background
  command is still running", and the second one had the answer. So:
  - **a run can have more than one `result`,** and the last one is the
    answer;
  - **a `result` is not the end of the run**: lines come after it;
  - a background command that never ends (e.g. a dev server) would keep
    claude alive. Not tested; a time limit is for the budgets slice.
- **The commands that claude runs never get claude's standard output.**
  In every run, the pipe closed within 5 ms of claude's exit, even with
  a job still running. Each command runs in its own `/bin/bash -c ...`,
  with `< /dev/null`, and its output goes to claude itself (or to a
  file, for a background command), not to claude's standard output. So
  the hang of a supervisor that waits for the end of the pipe, while a
  job of the agent still holds it, was **not seen with Claude Code**.
- **Each command runs in a new session of its own.** The `/bin/bash -c`
  of a command had its own process group and session (`pgid` = `sid` =
  its own pid), not claude's. A job left with a plain `&` survived
  claude's normal exit, its parent became `/init` (pid 725), and it kept
  its own group. So neither `Pdeathsig` nor a signal to claude's process
  group reaches such a job after claude exits; and after the exit it is
  no longer claude's descendant. (On SIGTERM, claude stops its jobs
  itself: see "SIGTERM, SIGINT, SIGKILL, and the thread".)
- **A subagent runs inside the same claude process.** No second claude
  process was seen; the subagent's command was a child of the one claude.
  Its lines carry `parent_tool_use_id` (4 lines here), and it adds
  `system/task_started`, `task_progress`, `task_updated`, and
  `task_notification`. One `result` only.
- **New line types, all on standard output:** `system/hook_started` and
  `system/hook_response` (from a SessionStart hook of the user's own
  setup, in every run), `system/background_tasks_changed`,
  `system/task_started`, `system/task_progress`, `system/task_updated`,
  `system/task_notification`. The parser of `agent-start` does not know
  them, so today each one is noted as not understood.
- Not tested: macOS, and a run with `--max-turns` while a background
  command runs. (A background command that never ends, and a stop while
  one runs: see the next section.)

## A background command that never ends, and a stop while one runs (2026-12-08)

Two runs on **2.1.339**, Haiku, `-p --output-format stream-json
--verbose --allowedTools Bash`, output read from pipes by a Python
script. The prompt asked claude to run `sleep 100001` (or `100002`) with
`run_in_background` set to true, and to wait for it before the final
answer. Claude did both times.

| Run | What we did | Lines | Claude's exit | Left running 1 s later |
|---|---|---|---|---|
| never ends | waited 150 s, then SIGTERM to claude | one `result` at 5.4 s (`is_error` false: "is running in the background ... I'll wait for its completion"), then **no line at all for 145 s**; after SIGTERM: `task_notification` (`"status":"stopped"`), `task_updated` (`"status":"killed"`), `background_tasks_changed` (`"tasks":[]`) | **143**, 0.7 s after SIGTERM, no second `result` | nothing |
| stop while it runs | SIGTERM 3 s after `task_started` | `task_started` with `"is_backgrounded":true`, `"task_type":"local_bash"`; no `result` before the stop; after SIGTERM the same three lines, then one `assistant` line | **143**, 1.0 s after SIGTERM, **no `result`** | nothing |

- **A background command that never ends keeps claude alive,
  forever.** Claude wrote its first `result`, then waited, and wrote
  nothing more: a `local_bash` task writes **no `task_progress`**. So a
  run that waits for a long command is silent the whole time, and a
  check for silence cannot tell it from a run that hangs. Only the
  `task_started` line, with no `task_updated` after it, says that it
  waits for a command.
- **On SIGTERM, claude kills its background commands itself,** and says
  so in its output (`stopped`, then `killed`). Nothing was left. The
  command ran in a session of its own (`pgid` = `sid` of the
  `/bin/bash -c`, not claude's), so a signal to claude's process group
  would not have reached it: only claude's own clean-up did. After a
  SIGKILL, which gives claude no time to clean up, jobs were left
  running on 2.1.334 (see "SIGTERM, SIGINT, SIGKILL, and the thread").
  Not tested for a background command on 2.1.339.
- **The exit code and the missing `result` after SIGTERM are as on
  2.1.334:** 143, and no `result` written after the signal. In the run
  that never ends, the only `result` is the first one, which is not an
  error. A run stopped by someone other than the supervisor would then
  read as exit 143 with a result that is not an error.

## The output of a command while it runs (2026-12-08)

Four runs on **2.1.339**, Haiku, `-p --output-format stream-json
--verbose --allowedTools Bash`. The command printed one line a second
for 12 seconds: `for i in $(seq 1 12); do echo tick-$i; sleep 1; done`,
once in the foreground and once with `run_in_background`, and once in
the foreground with `CLAUDE_CODE_SHELL_PREFIX` set to a script of ours.
A Python script read claude's output and looked at files every 2 s.

- **Claude's standard output never carries a command's output while it
  runs.** In the foreground, all 12 lines came at once, in one
  `tool_result`, when the command ended. In the background, they came
  only when claude itself used `Read` on the output file.
- **Every command that runs longer than about 3 s becomes a task, in the
  foreground too.** `system/task_started` came about 3 s after the
  `tool_use`, with `"is_backgrounded": false`, and `task_notification`
  (`"status":"completed"`, `"output_file": ""`) when it ended. A command
  with `run_in_background` gets `task_started` at once, with
  `"is_backgrounded": true`.
- **Claude writes the output of a task to a file, live, in the
  foreground and the background:**
  `/tmp/claude-<uid>/<the folder, with / as ->/<session id>/tasks/<task id>.output`.
  The file grew by 2 lines every 2 s in both. For a background command
  the path is in the `tool_result` ("Output is being written to: ...")
  and in `task_notification` (`output_file`). For a foreground one the
  stream gives no path, but the session id and the task id
  (`task_started`) are known, so the path can be built. When the command
  ends, the file gets a last line `[exited with code 0]`. Not documented:
  the place and the format can change in any version.
- **A background run can end a turn while the command runs.** Claude
  read the file after 2 s, wrote a `result` ("still running ... printed
  tickbg-1 through tickbg-3 so far"), waited, and wrote a second
  `result` after `task_notification`.
- **`CLAUDE_CODE_SHELL_PREFIX` works on 2.1.339.** Claude runs
  `<prefix> '<the whole command line>'`: one argument, the command as
  one string, with claude's own shell set-up in front of it. It also
  wraps the commands of hooks. A prefix script that runs
  `bash -c "$1"` and copies the output to a file of its own got every
  line live, and claude still got the output as usual. A prefix that
  runs `"$@"` fails with exit code 127, because the one argument is not
  a program. **With `run_in_background` it works the same** (one more
  run): our file got the 12 lines live, 2 every 2 s, at the same pace
  as claude's own task file, and claude's task file still got them too.
- **`CLAUDE_CODE_SHELL_PREFIX` is documented** in the list of
  environment variables (code.claude.com/docs/en/env-vars, read on
  2026-12-08 through a summary, not word for word): it wraps the shell
  commands Claude Code starts, which are Bash tool calls, hook commands,
  status line commands, and the start commands of stdio MCP servers;
  the wrapper gets the command line as one argument, `$1`, and must run
  it with a shell, e.g. `exec bash -c "$1"`; for a Bash call, `$1` is
  the whole line Claude Code builds, with its own set-up, not only the
  command. This matches what we measured.
- **The same page documents time limits for commands** (read word for
  word): `BASH_DEFAULT_TIMEOUT_MS`, the limit of a foreground command,
  2 minutes by default; `BASH_MAX_TIMEOUT_MS`, the most the model can
  ask for, 10 minutes by default. Both say that background commands
  have a time limit "in unattended sessions" (2.1.285 and later), but
  the default of that limit was not in the part we read. Our background
  command that never ends ran 150 s and was not stopped.
- **`--include-partial-messages` does not stream it either.** One more
  run, in the foreground, with that flag: it added `stream_event` lines
  (`message_start`, `content_block_delta` with `input_json_delta` while
  claude wrote the command, `text_delta` while it wrote its answer), and
  two `system/status` lines after `init`. The 12 lines of the command
  still came all at once, in the `tool_result`, when it ended (17.8 s).
  The flag streams the model's own words, not a command's output. The
  terminal app of Claude Code shows a command's output while it runs;
  `-p` does not expose that.
- Not tested: a foreground command that runs longer than the Bash
  tool's time limit, and a command that claude moves to the background
  after it started.

## A box for each command, and a job left with "&" behind the prefix (2026-12-08)

Two probes for a way to see and stop the processes that a command leaves
running: a cgroup for each command, made by the program that
`CLAUDE_CODE_SHELL_PREFIX` names.

**A cgroup without root, on WSL2** (systemd 259, cgroup v2, Ubuntu).
`systemd-run --user --scope --unit=<name> bash -c '<command>'` ran the
command in the foreground, with our standard output, and gave its exit
code. No root and no password. The command started four jobs and
ended: `sleep 1001 &`, `setsid sleep 1002 &`, `nohup sleep 1003 ... &`,
and `(setsid bash -c "sleep 1004" &)`.
- **All four stayed in the box** after bash ended: the scope stayed
  `active`, and its `cgroup.procs` listed the four, though their parent
  had become pid 685 and two had a session of their own. So `setsid`
  and `nohup` do not leave a cgroup.
- **`systemctl --user stop <name>.scope` ended all four** at once
  (the command took 5 ms); none was left.
- `systemctl` takes `<name>.scope`; with the bare name it looks for a
  `.service` and fails.
- **Boxes inside a box: a slice.** `systemd-run --user --scope
  --slice=sfdemo-run7 --unit=sfdemo-cmd1 <command>`, twice with two
  units, made `.../sfdemo.slice/sfdemo-run7.slice/sfdemo-cmd1.scope` and
  `.../sfdemo-cmd2.scope`. A dash in a slice's name is a level: systemd
  put `sfdemo-run7.slice` inside `sfdemo.slice` by itself. The slice
  held no process of its own (its `cgroup.procs` was empty): processes
  live only in the scopes. `systemctl --user stop sfdemo-run7.slice`
  ended the processes of both scopes.
- Not tested: macOS and Windows (no cgroups), a WSL2 or Linux without
  systemd as pid 1, and a box made from Go.

**A job left with "&", behind a prefix that copies the output** (real
claude 2.1.339, Haiku, two runs, the same command with and without the
prefix of the section above):
`(for i in $(seq 1 10); do echo tick-$i; sleep 1; done) & echo launched`.
- **Claude did not wait for the job,** in both runs: the `tool_result`
  ("launched") came 0.1 s after the `tool_use`. With the prefix, the
  copy of the output (`tee`) that the job still wrote to did not hold
  the command open for claude. Claude waits for the command's process
  to end, not for the end of its output.
- **The job kept writing through our copy after its command returned,
  and after claude exited:** our file got all 10 lines, live, one a
  second. Claude's own `tool_result` had only "launched".
- So the output of a job left with "&" can be streamed, as long as the
  job does not send it elsewhere (`> file`, `> /dev/null`). The part
  that reads it must outlive the prefix program: in the probe that was
  `tee`, a process of its own. A prefix program in Go must hand the
  reading to a process that stays, e.g. the supervisor, and must itself
  end when bash ends, or claude would wait for it.
- Not tested: a real `npm run dev`, and a job that writes to a file.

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

## The final answer and the prompt in the session file (2026-12-09)

Measured once on Claude Code 2.1.340, with `claude -p "<prompt>" --model
haiku --output-format stream-json --verbose --session-id <id>`, a run
of one turn with no tools:

- **The final answer is in the session file.** The text of the last
  `assistant` entry was exactly the `result` text of the output stream.
  One simple run only: a run with tools, several results, or a stop was
  not compared.
- **The prompt is in the session file twice:** as a `user` entry whose
  `message.content` is the prompt as a string, and as `last-prompt`
  entries (`lastPrompt`), three of them in this run, all the same.
- **`is_error` is not in the session file,** as measured on 2026-12-02:
  there is still no `result` entry. So the end of a run, and whether it
  failed, still come from the output stream only.
- The `result` line of 2.1.340 has 29 keys, e.g. `is_error`, `result`,
  `subtype`, `stop_reason`, `terminal_reason`, `num_turns`,
  `permission_denials`, `usage`, `modelUsage`, `total_cost_usd`,
  `result_index`, `subagent_stats`, `safety_stops`.
- Not measured: whether the error text of a failed run (e.g. a bad
  model) is in the session file, or whether a session is saved at all
  for such a run.
- Claude Code deletes sessions older than `cleanupPeriodDays`, 30 days
  by default (documented; not checked on this version). After that the
  prompt and the answer are gone from the tool's files, which is why the
  record keeps both, whole (SD22 of `agent-start`).
