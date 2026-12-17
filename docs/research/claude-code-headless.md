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

## Does a run end while its stdin is open? (2026-12-11)

Six runs on **2.1.345**, Haiku, `-p --input-format stream-json
--output-format stream-json --verbose --session-id <id> --allowedTools
Bash`, in a scratch repo. A Python script sent the prompt as one line on
standard input, `{"type":"user","message":{"role":"user","content":"..."}}`,
then kept standard input open or closed it, and timed every line.

| Run | Standard input | Prompt | What happened | Exit code |
|---|---|---|---|---|
| A | kept open | "Say hi." | `result` at 2.2 s, then **nothing for 38 s**; claude still running. Closed by us at 40 s: exited 0.6 s later | 0 |
| B | closed right after the prompt | "Say hi." | `result` at 1.9 s, exited at 2.8 s | 0 |
| C | closed after the first `result` | a background command (15 s), "wait for it" | claude waited itself (one turn, a second `task_started`); one `result` at 19.7 s; exited 0.6 s later | 0 |
| D | kept open | the same as C | one `result` at 25.2 s, then nothing; still running at 50 s; closed by us: exited 0.6 s later | 0 |
| E | closed right after the prompt | a background command, "do not wait, reply started" | `result` "started" at 4.5 s; at 18.2 s `task_updated`, `task_notification`, a second `init`, a new turn, a second `result` at 19.5 s; exited at 20.0 s; `done.txt` was written | 0 |
| F | closed after the first `result` | the same as E | the same as E: second turn and second `result` at 19.0 s, exited at 19.6 s; `done.txt` was written | 0 |

- **While standard input is open, claude never ends by itself.** After
  its answer it waits for the next message, and writes nothing. So a
  supervisor that keeps the pipe open must decide itself when the run is
  over, and close it.
- **Closing standard input is a clean end:** claude exits with code 0
  about 0.6 s later, in every run here.
- **Closing standard input does not cut a background command short.**
  With standard input closed (right after the prompt, or after the first
  `result`), claude still waited for its background command, made a
  second turn and a second `result`, and only then exited: the same as a
  one-shot `claude -p "prompt"` (see "Background commands, leftover jobs,
  and subagents").
- **So the prompt can always go in on standard input.** Closed at once,
  the run behaves like a one-shot run. Kept open, more messages can be
  sent, and the run ends only when the supervisor closes the pipe.
- No "no stdin data received" warning on standard error in any run: the
  prompt came within the 3 s.
- Not tested: a second message sent while a background command runs,
  closing standard input in the middle of a turn, and macOS.

## Changing the model, effort, permissions, and tools in a run (2026-12-13)

Measured on **2.1.346**, Haiku, `-p --input-format stream-json
--output-format stream-json --verbose`, standard input kept open, in a
scratch repo. Each request is one JSON line on standard input, e.g.
`{"type":"control_request","request_id":"r1","request":{"subtype":"set_model","model":"sonnet"}}`.
Claude answers each one with a `control_response` (`success`, or `error`
with `error_code`), also between turns, while no turn runs. Six runs, one
each. This adds to "What can change during a run" (2026-12-01).

In this section a **turn** is one message sent to claude and all the work
it does for it (several model calls and tool calls), up to its `result`.
It is not claude's `num_turns`, which counts model calls. "Mid-turn" means
the change was sent while that work was still going on, before the
`result`.

**Which requests exist** (one run, no turn, the answers as Claude gave
them):

| Request | Answer |
|---|---|
| `set_model` `{"model":"sonnet"}` | success, `{"model":"claude-sonnet-5-5"}` |
| `set_permission_mode` `{"mode":"acceptEdits"}` | success, and a `system/status` line with the new `permissionMode` |
| `set_max_thinking_tokens` `{"max_thinking_tokens":1024}` | success (its effect not checked) |
| `set_effort` | error: `Unsupported control request subtype: set_effort` |
| `set_allowed_tools` | error: `unsupported_request` |
| `apply_flag_settings` `{"settings":{"effortLevel":"low"}}` | success |
| `apply_flag_settings` `{"settings":{"permissions":{"allow":["Bash(touch *)"]}}}` | success |
| `get_settings` | success: `effective` (the merged settings), `sources` (user settings, then `flagSettings` with what we applied), and `applied` (`model`, `effort`, ...). After the requests above: `applied.effort` = `low`, `applied.model` = `claude-sonnet-5-5` |

The names were found with `strings` on the claude binary, then tried. The
list is not documented, and `get_settings` returns the user's whole
settings: never copy its answer into a log.

**What each change does in the middle of a turn.** The prompt asked for
three steps, one tool call each: a 6 s command (`timeout 10 sleep 6;
echo one`), then `touch b.txt`, then the Write tool into `c.txt`. The
request was sent 1 s after the first `tool_use`, while the command ran.

| Change, sent mid-turn | What happened |
|---|---|
| `set_model` sonnet (with `--effort high`) | The rest of the **same turn** used Sonnet: every `assistant` line after the command had `model: claude-sonnet-5-5`. The `result` listed both models. As on 2.1.332: the switch takes effect at the next call to the model. |
| `apply_flag_settings` `effortLevel: low` (same run) | **No effect in that turn:** every API call of the turn kept `output_config.effort: high` in the session file. |
| none (baseline, `--allowedTools "Bash(timeout *)"`) | `touch` denied ("needs approval"), Write denied. Only step 1 worked. |
| `set_permission_mode` `acceptEdits` | `touch` and Write both **allowed in the same turn**; both files exist. |
| `apply_flag_settings` `permissions.allow: ["Bash(touch *)","Write"]` | the same: both allowed in the same turn. |
| `apply_flag_settings` `permissions.deny: ["Bash(touch *)","Write"]`, started with `--allowedTools Bash Write` | `touch` denied ("Permission to use Bash with command touch b.txt has been denied.", `decision_reason_type: subcommandResults`), Write denied (`decision_reason_type: rule`). A deny added mid-run beats an allow given with a flag. |

**Effort between turns** (two runs: "Say hi.", then `apply_flag_settings`
`effortLevel: low`, then "Say bye."). The session file's `api-request`
entries had `output_config.effort` `high`, `high`, then `low`, `low` with
`--effort high`; and `medium`, `medium`, then `low`, `low` with no
`--effort` flag. So the effort changes **at the next turn**, and the
setting beats the `--effort` flag.

- **A permission is checked when the tool call runs, not when the model
  asks for it.** In the `acceptEdits` and the allow runs, the model asked
  for `touch` (at 1.8 s) before the change (at 2.7 s), and the call waited
  for the first command; it ran after the change, under the new rule.
- **Tools cannot be added or removed in a run; only allowed or denied.**
  There is no request for the tool list (`set_allowed_tools` is not
  supported). A deny rule added mid-run keeps the tool in the agent's
  list: asked in the next turn, the agent said Write was still in its
  list, tried it, and was denied again. This differs from
  `--disallowedTools` at the start, which takes the tool away (see "A
  denial in the output stream").
- **So, of the four, three change in the same turn and one waits:** the
  model (at the next model call), the permission mode, and the
  permission rules change mid-turn; the effort changes at the next turn.
- The `init` line of the second turn had 33 tools, against 25 in the
  first, in every run with two turns. Not looked into (likely the user's
  MCP servers, connected after the start).
- Not tested: what `set_max_thinking_tokens` does, `apply_flag_settings`
  with other keys, a change while the model is writing (not between
  calls), and macOS.

## New, resume, two processes on one session, and interrupt (2026-12-13)

Measured on **2.1.346**, Haiku, `-p --input-format stream-json
--output-format stream-json --verbose`, in a scratch repo, one run each.
Each message was sent on standard input; for a one-message run, standard
input was closed 0.2 s after it.

**New and resume:**

| Run | Flags | What happened |
|---|---|---|
| new | `--session-id X` (X: a new UUID), "Remember the secret word: mango." | answered "ok", exit 0; every line had `session_id` X; the session file is `<X>.jsonl` |
| resume | `--resume X`, "What was the secret word?" | answered "mango", exit 0; every line had `session_id` **X**: `--resume` keeps the id and writes on in the same file. The SessionStart hook ran as `SessionStart:resume` |
| the same id again | `--session-id X` | exit 1 at once: `Error: Session ID X is already in use.` (as on 2.1.335) |
| no flag | the same question | a new session with a new id; the agent knew no secret word |

- So there is no separate "resume" step: `--resume <id>` is a flag of
  the process that starts. A message to an existing session is sent by
  starting a process with `--resume <id>` and the message, or by writing
  it to a process of that session that is still alive (its standard
  input still open). A process started with neither flag begins a new
  session, with no memory of the old one.
- `--fork-session` (from the help: "When resuming, create a new session
  ID instead of reusing the original") was not run.

**Two processes on one session at the same time.** Process A: `--resume
X`, standard input kept open, "Reply only ready.", then idle. While A was
alive, process B: `--resume X`, "Remember a second secret word: kiwi.",
then closed. Then A got "List every secret word you were told", and
later, after both ended, two new processes resumed X with the same
question.

- **No error anywhere.** B started, answered "ok", and exited 0 while A
  was alive. A answered "mango" only: it never saw B's message.
- **The session file forked.** Both processes wrote into `<X>.jsonl`.
  B's "kiwi" message and A's next message have the **same
  `parentUuid`**: two branches from one point. Each later `--resume X`
  answered "mango" only: it followed A's branch (the last one written),
  and **B's "kiwi" was lost** without a word.
- So claude does not guard a session against a second process. Whoever
  starts processes must allow only one per session at a time.

**`interrupt`.** One process, standard input open, the prompt "With Bash
run: timeout 40 sleep 25; echo one . Then run: echo two . Then reply
done." The request
`{"type":"control_request","request_id":"i1","request":{"subtype":"interrupt"}}`
was sent 2 s after the first `tool_use`, while the 25 s command ran.

- Answered at once: `control_response` `success`, `{"still_queued":[]}`.
- The running command got a `tool_result` with `is_error: true`: "The
  user doesn't want to proceed with this tool use. The tool use was
  rejected ...". No `sleep` was left running afterwards.
- A `result` at once (0.01 s after the request): `subtype:
  error_during_execution`, **`is_error: true`**, `terminal_reason:
  aborted_tools`, `result` missing, and `errors: ["[ede_diagnostic]
  result_type=user last_content_type=n/a stop_reason=tool_use"]`. The
  same shape as a SIGINT (see "SIGTERM, SIGINT, SIGKILL, and the
  thread").
- **The process stayed alive.** A next message, 3 s later ("Did the
  first command finish?"), was answered normally: "No, the first command
  was stopped before it printed "one"". Closing standard input then gave
  exit 0.
- So `interrupt` stops the current work and keeps the session and its
  process; an `is_error: true` result can mean "interrupted", not
  "failed". Only the sender knows which.
- Not tested: interrupt while the model is writing, interrupt with
  background commands, `still_queued` with messages queued, and macOS.

## A message sent while the agent works (2026-12-13)

Measured once on **2.1.346**, Haiku, standard input open,
`--allowedTools Bash`. The prompt: "With Bash run: timeout 30 sleep 12;
echo one . Then reply done." Two seconds after the `tool_use`, while the
command ran, a second message went in on standard input: "Also: before
you reply, run with Bash: echo extra > extra.txt".

- **The message joined the work in progress.** The command finished at
  15.2 s; the agent's next model call ran `echo extra > extra.txt`, then
  replied "Done. The sleep ran and printed `one`. I also wrote `extra`
  ...". **One `result` for both messages**, not two. `extra.txt` exists.
- **It waited for the next model call.** It did not cut the running
  command short; the agent saw it only after the command ended.
- **The output stream shows nothing of it.** No line on standard output
  echoes the second message or says it was taken. A reader of the stream
  alone cannot tell that it arrived.
- **The session file shows it:** a `queue-operation` `enqueue` when it
  came in, an `attachment` of type `queued_command` with the text, and a
  `queue-operation` `remove` with `"reason": "absorbed_mid_turn"` when
  the agent took it. The model got it as a system text: "The user sent a
  new message while you were working: ...".
- So a message to a live process is safe to send at any time: during
  work it joins the current task, and between tasks it starts a new one
  (see "Changing the model in a run"). The `still_queued` list in the
  answer to `interrupt` is likely about such messages. Not tested.
- Not tested: a message that arrives while the model is writing, several
  messages queued at once, and a queued message followed by `interrupt`.

## Lost messages, interrupt with a queue, and closing with work pending (2026-12-13)

Measured on **2.1.346**, Haiku, standard input open, `--allowedTools
Bash`, one run each. "Task" below: one message and the work done for it,
up to its `result`.

**Three messages sent fast while the agent works.** Prompt: "With Bash
run: timeout 30 sleep 10; echo one . Then reply done." Two seconds after
the `tool_use`, three messages 0.1 s apart, each "Also run with Bash:
echo a > m1.txt" (then `b > m2.txt`, `c > m3.txt`).
- All three were taken, at the next model call after the command: the
  agent ran one command for all three (`echo a > m1.txt && echo b >
  m2.txt && echo c > m3.txt`). All three files exist. **One `result`**
  for the four messages.

**A message sent right around the `result`.** Prompt: "Reply only the
word ready.", then "Reply only the word second.", sent once as soon as
the `assistant` line with "ready" came (before the `result`), and once as
soon as the `result` came.
- Both times: the first `result` ("ready"), then **a new `system/init`
  line**, then "second" and a second `result`. The message sent before
  the `result` was not taken into the first task: the agent had no model
  call left to make. No message was lost.
- **Each new task starts with a `system/init` line** (also seen in every
  run with two tasks). So `init` says "started working" and `result` says
  "stopped working".

**`interrupt` with a message waiting.** Prompt: a 15 s command, then
"reply done". Two seconds after the `tool_use`, a message "Also run with
Bash: echo q > q.txt"; one second later, `interrupt`.
- The interrupt answered `still_queued: []`, stopped the command, and
  wrote a `result` with `is_error: true`, as before.
- **Then the agent went straight on, by itself:** 0.01 s after that
  `result`, a new `system/init`, and a new task with the queued message.
  The agent **ran the interrupted command again** (`timeout 30 sleep 15;
  echo one`) and the queued `echo q > q.txt`; `q.txt` exists. A third
  message, sent during that task, was taken into it (`absorbed_mid_turn`
  in the session file).
- The session file shows the queued message `dequeue`d at the moment of
  the interrupt. The model got the history as "[Request interrupted by
  user for tool use]" followed by the queued message.
- So **an interrupt does not stop the agent when a message is waiting:**
  the waiting message starts a new task at once, and the agent may redo
  what was interrupted. `still_queued` was empty, so it does not report
  such a message.

**`interrupt` with a background command.** Prompt: a background command
(`timeout 60 sleep 41; echo bg > bg.txt`), then a foreground one
(`timeout 30 sleep 22; echo fg`). `interrupt` 3 s after the second
`tool_use`. `ps` was read every 5 s.
- The foreground command stopped at once (`task_notification`
  `"status":"stopped"`), and a `result` with `is_error: true` came.
- **The background command kept running** after the interrupt (still
  there 10 s later), and no line said so. The agent was idle.
- **Closing standard input 12 s later killed it:** `task_updated`
  `"status":"killed"`, `task_notification` `"status":"stopped"`; the
  process exited with code **1**, and `bg.txt` was never written.
- Compare (one more run, no interrupt): a background command, the
  `result` "started", then standard input closed. Claude **waited** for
  the command (15 s), started a task for its end by itself (`init`, a
  second `result`), and exited **0**; the file was written. So whether
  closing standard input waits for a background command or kills it
  depends on what came before: after an interrupt, it killed it. One run
  each; the cause is not known.

**Closing standard input with a message waiting.** Prompt: a 10 s
command, then "reply done". Two seconds after the `tool_use`, a message
"Also run with Bash: echo z > z.txt", and standard input closed 0.1 s
later.
- **The waiting message was still handled:** after the command, the
  agent ran `echo z > z.txt`, wrote one `result` for both, and exited 0.
  `z.txt` exists. Closing standard input loses nothing already sent.

Not tested: an interrupt while the model is writing, an interrupt with
several messages waiting, and macOS.

## The cost of closing a process and resuming the session (2026-12-13)

Measured on **2.1.346**, Haiku, a one-word answer each time. The `usage`
of each `result` (one model call each):

| Run | input | cache write | cache read | time |
|---|---|---|---|---|
| new session, "Say hi" | 2 | 8,597 | 12,403 | 1.4 s |
| the same session resumed in a new process, 30 s later, "Say hi" | 2 | 8,018 | 13,021 | 1.5 s |
| one live process, first message "Say hi" | 2 | 0 | 21,000 | 1.4 s |
| the same live process, second message 30 s later, "Say bye" | 2 | **10,115** | 13,021 | 1.1 s |

- **Resuming 30 s later cost about the same as a second message to a
  live process:** both wrote about 8,000 to 10,000 tokens to the cache
  and read about 13,000. A live process did not save the cache write.
- The likely cause: the second task of a live process lists 33 tools,
  against 25 in the first (seen in every two-task run today), so the
  start of the prompt changes and part of the cache must be written
  again. Not checked.
- The cache read of 21,000 with no write in the live process's first
  message came from the runs just before it (the same prompt start).
- One run each, tiny answers; a long session has much more history,
  and its cache matters more.
- **Resumed again about 6.5 minutes after the last run** (nothing ran in
  between): input 2, cache write **64**, cache read **21,014**, 1.3 s.
  So the cache had **not** expired after 6.5 minutes: the resume read
  almost everything from it. The cache's lifetime for Claude Code is not
  known here: the API's default is 5 minutes, and a 1-hour lifetime
  exists. A resume after more than an hour was not measured.

## Our own id on a message, and the order of a conversation (2026-12-13)

Measured on **2.1.346**, Haiku, standard input open, `--allowedTools
Bash`. Each message we sent carried a `uuid` of our own:
`{"type":"user","uuid":"<our uuid>","message":{"role":"user","content":"..."}}`.
Message 1 ("run a 8 s command, then reply done") at the start; message 2
("Also run with Bash: echo two") 2 s after the `tool_use`, while the
command ran; message 3 ("Reply only the word three.") 1 s after the
first `result`. One run with `--replay-user-messages`, one run of one
message without it.

**On standard output:**
- **`command_lifecycle` lines, for each message that has our `uuid`**
  (with or without `--replay-user-messages`; none in the earlier runs,
  whose messages had no `uuid`):
  `{"type":"command_lifecycle","command_uuid":"<our uuid>","state":"queued"|"started"|"completed",...}`.
  - Message 1: `queued` and `started` at once (0.24 s); `completed` at
    12.40 s, with the `result`.
  - Message 2 (sent mid-task at 3.71 s): `queued` at 3.71 s, **`started`
    at 10.01 s**, when the agent took it after the command, and
    `completed` at 12.40 s, just before message 1's `completed`: it ended
    with the task it joined.
  - Message 3 (sent while idle): `queued`, `started`, then `completed`
    with its own `result`.
  - So, unlike the stream without ids (see "A message sent while the
    agent works"), **the output stream now says when each message was
    received, taken, and done.**
- **`--replay-user-messages` echoes each message** as a `user` line with
  our `uuid` and `"isReplay": true`, at the moment the agent takes it
  (message 2 at 9.99 s, not when it was sent).

**In the session file:**
- **A message that starts a task keeps our id:** messages 1 and 3 are
  `user` entries whose `uuid` is ours.
- **A message taken mid-task is not a `user` entry.** It is an
  `attachment` of type `queued_command` with `source_uuid` = our id,
  and a `queue-operation` `remove` with `commandUuid` = our id and
  `"reason": "absorbed_mid_turn"`.
- So every message we send can be found in the session file by our own
  id, in one of these two places.

**The order of a conversation:**
- **Each entry has a `uuid` and a `parentUuid`**, the entry before it: a
  chain from the first message to the last. A fork (two processes, see
  "New, resume, two processes on one session, and interrupt") is two
  entries with the same parent.
- **Each task's entries share a `promptId`:** message 1's `user` entry
  and its tool results had one `promptId`, message 3 another. Message 2,
  taken mid-task, joined message 1's work and has no `promptId` of its
  own (an attachment has none).
- **Timestamps are not in order.** The `queued_command` attachment of
  message 2 has the time it was sent (10:23:28.031) but sits after an
  entry of 10:23:34.312. Order by the chain of `parentUuid` (or by line
  in the file), never by time.
- No entry has a running number. The order is the chain itself.
- The `command_lifecycle` lines are not in the session file.
- Not tested: an id that is not a UUID, the same id twice, an id on a
  message sent with `interrupt` pending, and how a resumed process
  links its first entry (its `parentUuid`) to the old chain.
- **The stream and the session file share ids** (checked on the same
  run): every `assistant` and `user` line on standard output has the
  same `uuid` as its entry in the session file (5 `assistant` and 2 tool
  `result` lines, and messages 1 and 3). The `system` lines (`init`,
  `task_started`, `thinking_tokens`, hooks), the `result` lines, and
  the replay of a mid-task message (message 2, which is an attachment in
  the file, with a uuid of its own) have uuids that are **not** in the
  file. So a reader of the live stream always knows the id of the last
  step of the conversation, as the file will have it.

## Does a resume keep the model and the effort? (2026-12-13)

Measured once on **2.1.346**, one session, four processes in a row, each
"Reply only ok.":

| Process | Flags and requests | Model of the answer | Effort (`output_config.effort` in the session file) |
|---|---|---|---|
| 1 | new, `--model haiku --effort high` | haiku | high |
| 2 | `--resume`, no flags | **haiku** | **medium** |
| 3 | `--resume`, then `set_model` sonnet and `apply_flag_settings` `effortLevel: low` before the message | sonnet | low |
| 4 | `--resume`, no flags | **sonnet** | **medium** |

- **A resume keeps the model last used** in the session, also one chosen
  with `set_model` mid-run (process 4).
- **A resume does not keep the effort:** it falls back to the default
  (medium here) every time.
- So whoever resumes a session must pass the effort again (`--effort`,
  or `apply_flag_settings`), and should pass the model too: keeping it
  is not documented.
- Not tested: the permission mode after a resume.

## Asking the user: permission prompts and questions over stdio (2026-12-13)

Measured on **2.1.346**, Haiku, `-p --input-format stream-json
--output-format stream-json --verbose --permission-prompt-tool stdio`,
one run each. A script answered Claude's requests on standard input.

**With `--permission-prompt-tool stdio`, Claude asks instead of
refusing.** When a tool call needs approval, Claude writes a
`control_request` on standard output and **waits** for the answer:

```json
{"type":"control_request","request_id":"6bff…","request":{"subtype":"can_use_tool",
 "tool_name":"Bash","display_name":"Bash",
 "input":{"command":"touch b.txt","description":"Create empty file b.txt ..."},
 "description":"Create empty file b.txt ...",
 "permission_suggestions":[
   {"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"touch b.txt"}],"behavior":"allow","destination":"localSettings"},
   {"type":"addDirectories","directories":["<repo>"],"destination":"session"},
   {"type":"setMode","mode":"acceptEdits","destination":"session"}],
 "blocked_path":"<repo>/b.txt","tool_use_id":"toolu_…"}}
```

The answer is a `control_response` with the same `request_id`:
`{"type":"control_response","response":{"subtype":"success","request_id":"6bff…","response":{...}}}`.

| Answer (`response`) | What happened |
|---|---|
| `{"behavior":"allow","updatedInput":<the input>}`, 2 s later | the command ran, `b.txt` exists, `permission_denials` empty |
| `{"behavior":"deny","message":"The user said no: do not create files."}` | `tool_result` with `is_error: true` and **our message as its text**; the agent did not retry and told the user why; the denial is in `permission_denials` |
| allow, sent **150 s** later | Claude waited the whole time, with no line and no time-out, then ran the command; exit 0 |
| allow with `"updatedPermissions":[{"type":"setMode","mode":"acceptEdits","destination":"session"}]` (one of the suggestions) | the command ran, and **the next command (`touch d.txt`) did not ask**: the mode stayed for the session |

- The request has everything a user needs to decide: the tool, its
  input, the agent's own description of the call, the path that is
  blocked, and Claude's own suggestions for "always allow" (a rule, a
  folder, or a mode).
- No `system/permission_denied` line comes when Claude asks: it comes
  only when Claude refuses by itself (see "A denial in the output
  stream").

**The agent's own questions (`AskUserQuestion`).** Prompt: "Use the
AskUserQuestion tool to ask me one question: which color I like, with
the options Red and Blue. Then reply with my answer."
- **With the flag,** the question came as a `can_use_tool` request for
  the tool `AskUserQuestion`, with `"requires_user_interaction": true`
  and the questions in `input.questions` (each with `question`,
  `header`, `options` with `label` and `description`, and
  `multiSelect`). The answer: `allow`, with `updatedInput` = the same
  input plus `"answers":{"Which color do you like?":"Blue"}`. The tool
  result was "Your questions have been answered: "Which color do you
  like?"="Blue". ...", and the agent replied "You picked **Blue**."
- **Without the flag, the agent has no `AskUserQuestion` tool at all:**
  its tool search found none, and it asked the question as plain text
  in its final answer instead, then ended.

- So with `--permission-prompt-tool stdio`, whoever holds standard input
  can show every permission prompt and every question to a user, and
  send the answer back; the agent waits, with no time limit seen.
- Not tested: a request left unanswered for hours, `interrupt` while a
  request waits, the process ending (standard input closed) while a
  request waits, several requests at once (parallel tool calls), the
  `addRules` suggestion (its `destination` is `localSettings`, a file in
  the user's repo), the other permission modes, and macOS.

## A program of ours around every command: `CLAUDE_CODE_SHELL_PREFIX` (2026-12-14)

Claude Code 2.1.346, headless (`-p`, stream-json out, `--model haiku`,
`--permission-mode bypassPermissions`), Linux (WSL2). The environment
variable `CLAUDE_CODE_SHELL_PREFIX` was set to a small script of ours
that logged its pid, parent, process group, session, and arguments,
then ran the command. Claude was asked to run `ls`, `sleep 4; echo
bg-done` with `run_in_background`, and `(sleep 25; echo left >
left.txt) & echo started`.

- **Every command goes through our program:** the foreground one, the
  background one (`run_in_background`), and the one with a plain `&`.
  So do the hook commands of the user's own settings and plugins
  (`SessionStart`, `Stop`, `SessionEnd`).
- **The command comes as one argument:** the whole shell string,
  Claude's own setup first (`source <snapshot> ... && eval '<command>'
  < /dev/null && pwd -P >| <file>`). A prefix that runs its arguments
  as a program (`exec "$@"`) fails with exit code 127 for every
  command, and Claude only sees "Exit code 127" and retries. The prefix
  must hand the string to bash (`exec /bin/bash -c "$1"`); the string
  uses bash builtins (`source`, `shopt`).
- **Our program is the start of the command's own session.** Its
  parent is claude, and its pid = its process group = its session id.
  So every process the command starts carries that session id, unless
  it makes a new session itself.
- **A job left with a plain `&` survived claude's exit** (as on
  2026-12-07), and still carried the session id of our program's pid,
  though its parent was no longer claude. So the leftover can be found
  from what our program saw.
- Not tested: whether the prefix also wraps Claude's other tools that
  start processes (e.g. MCP servers, the `Monitor` tool), a job that
  makes its own session (`setsid`), Windows, and macOS.

## A background command that dies from outside (2026-12-14)

Claude Code 2.1.346, headless (`-p`, prompt as argument, stream-json
out, `--model haiku`), Linux (WSL2). Claude started `sleep 98; echo
finished` with `run_in_background` and answered "started" at once. Then
we sent SIGKILL from outside, after the first `result`.

- **Claude noticed within 10 ms, and said so in three lines:**
  `task_updated` (the status is inside `"patch"`: `{"status":"failed",
  "end_time":...}`), `task_notification` (`"status":"failed"`, summary
  "... failed with exit code 1"), and `background_tasks_changed` with
  `"tasks":[]`. Then it woke by itself: a new `init`, a new task, and a
  second `result` that reported the failure. It exited after that.
- **`background_tasks_changed` carries the whole list** of what still
  runs (`task_id`, `task_type` `local_bash`, `description`,
  `start_time`), not a change. It came before `task_started` when the
  command started, and after `task_notification` when it ended.
- **Killing only the `sleep`, not the command's shell,** let the shell
  go on to `echo finished`: Claude reported `"status":"completed"`,
  exit code 0. A command counts as ended when its shell ends.
- The exit code Claude reports for a command killed with SIGKILL is 1,
  not 137.
- Not tested: a command that is stopped (SIGSTOP) and never ends, a
  background command that makes its own session, and what happens to
  the list when Claude itself is killed.

## Other roles on standard input (2026-12-15)

Claude Code 2.1.347, headless (`-p`, stream-json in and out,
`--verbose`, `--model haiku`), Linux (WSL2). One line on standard
input, the text "Say only the word PINEAPPLE.", then end of input.

| The line | Exit | Standard output | Standard error |
|---|---|---|---|
| `"type":"user"`, `"role":"user"` (the control) | 0 | `init`, an `assistant` turn, `result` "PINEAPPLE" | empty |
| `"type":"user"`, `"role":"assistant"` | **1** | no `init` | `Error: Expected message role 'user', got 'assistant'` |
| `"type":"assistant"`, `"role":"assistant"` | 0 | **no `init`, no `result`** | empty |
| `"type":"system"`, `"role":"system"` | 0 | **no `init`, no `result`** | empty |

- **Only `user` works.** A wrong role inside a `user` line is an error,
  with exit 1. A line of another `type` is skipped with no word at all:
  Claude does nothing, and exits 0 when its input ends.
- So a wrong line from us can look like a normal end. Our `Send` writes
  only `"type":"user"`, `"role":"user"`; an exit 0 with no `init` after
  a message means the line was not taken.
- In every run, the user's own SessionStart hook lines
  (`system/hook_started`, `system/hook_response`) came first, before
  anything else, as found before.

## Claude Code's variables, inherited by the agents it starts (2026-12-17)

Probed with Claude Code 2.1.351, from a command run by its Bash tool.
Only the names were read, never the values.

- Claude Code sets 16 variables for the commands it runs: `CLAUDECODE`,
  `CLAUDE_PID`, `CLAUDE_EFFORT`, `AI_AGENT`, `CLAUDE_PLUGIN_DATA`,
  `CLAUDE_CODE_SESSION_ID`, `CLAUDE_CODE_BRIDGE_SESSION_ID`,
  `CLAUDE_CODE_CHILD_SESSION`, `CLAUDE_CODE_CHILD_NOTES_DIR`,
  `CLAUDE_CODE_MESSAGING_SOCKET`, `CLAUDE_CODE_MESSAGING_TOKEN`,
  `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE_EXECPATH`,
  `CLAUDE_CODE_SESSION_ATTENDED`,
  `CLAUDE_CODE_STARTER_READS_FOLDER_SETTINGS`, and
  `CLAUDE_CODE_PERSONS_COREDUMP_FILTER`. A normal terminal has none of
  them.
- **`CLAUDE_CODE_SESSION_ID` is the running session's own id:** the
  session file `~/.claude/projects/<folder>/<id>.jsonl` has that name.
  `CLAUDE_CODE_BRIDGE_SESSION_ID` is a different id.
- Nothing in sliceflow sets `cmd.Env`, so an agent started from inside
  Claude Code (`agent send` run by its Bash tool) gets all 16, with the
  parent's values. Its own session id comes from `--session-id`, so the
  flag and `CLAUDE_CODE_SESSION_ID` disagree in the child.
- **Confirmed: the child starts with all 16, with the parent's values.**
  A `claude -p` started from the Bash tool (no message sent) was read
  through `/proc/<pid>/environ`: every one of the 16 was the same as
  the parent's, `CLAUDE_CODE_SESSION_ID` and the messaging token
  included.
- Not probed: what the child does with the parent's values, e.g. the
  messaging token or `CLAUDE_EFFORT`, and which ones it overwrites for
  its own commands (asking the child to run `env` needed a looser
  permission mode in the child, which was not used). A run of `scripts/agenttry` from inside Claude Code
  started and answered normally (plan Q2).

## How other projects end `claude -p` (2026-12-17)

Read from the source (shallow clones, 2026-12-17); nothing was run.

- **Anthropic's Claude Agent SDK** (Python, which says it matches the
  TypeScript SDK), `_internal/query.py` and
  `_internal/transport/subprocess_cli.py`: stream-json on stdin. It
  ends a run by closing stdin, then waits 5 s, then sends SIGTERM.
  - It sets `CLAUDE_CODE_SDK_READS_SESSION_STATE=1`; the CLI then
    sends `system/session_state_changed` lines (`running`,
    `requires_action`, `idle`). `idle` after a `result` means no
    further turn is owed: the SDK closes stdin then.
  - For a CLI that sends no state, it ends at a `result` with no
    agent task in flight (`task_started` with `task_type`
    `local_agent` or `local_workflow`, until `task_notification` or a
    terminal `task_updated`).
  - It does **not** use `background_tasks_changed`, on purpose: a
    background shell (a dev server, `tail -f`) may never end, so
    waiting for an empty list would keep the CLI alive forever; and
    the list misses a subagent that starts in the foreground.
  - After stdin closes, the CLI itself waits for background work, up
    to `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS` (default 600000, 10
    minutes).
- **Zed's claude-code-acp** uses the SDK, and reads the end of a turn
  from `session_state_changed` `idle`.
- **vibe-kanban** (`crates/executors/src/executors/claude/`):
  stream-json on stdin; stops reading at the first `result`, and the
  process is killed when dropped.
- **opcode** and **crystal**: the prompt as an argument (`-p
  "<prompt>"`); claude ends by itself after the run.
- **Probed with Claude Code 2.1.351** (2026-12-17; Haiku, one message,
  no tools, stdin kept open, the parent session's variables removed):
  with `CLAUDE_CODE_SDK_READS_SESSION_STATE=1`, the lines were
  `hook_started`, `hook_response`, **`session_state_changed`
  `running`**, `init`, `assistant`, `rate_limit_event`, `result`,
  **`session_state_changed` `idle`**; claude then waited for more
  input. Without the variable, the same lines with no
  `session_state_changed`. The `state` field holds the state. Not
  probed: the lines with a background command running.
