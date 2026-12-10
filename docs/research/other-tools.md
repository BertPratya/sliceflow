# Other tools that run or measure coding agents

Read on 2026-12-08 from each project's own source code (shallow clones,
read only, nothing run). The question: does a tool know about agent
sessions that it did not start itself, e.g. the user's own `claude` in a
terminal or in an editor?

| Tool | Commit read | What it is | Sessions it did not start |
|---|---|---|---|
| vibe-kanban (BloopAI) | `09576b3`, 2026-12-05 | kanban board that runs agents; its README says it is "sunsetting" | **No** for usage: token use comes only from the stream of the agents it runs (`crates/executors/src/executors/claude.rs`). A separate `review` tool lists `~/.claude/projects` so the user can pick a session and send it for review (`crates/review/src/claude_session.rs`), not to count it. |
| Kraft (itsOmidKarami) | `8f10f7b`, 2026-12-07 | local orchestrator, spec to merge request | **No.** Usage per worker session it runs, from the agent's last JSON line or a result file (`src/kraft/usage.py`), into a table `worker_sessions` (`src/kraft/db.py`). It lets a person work inside a session through its own command, `kraft item takeover`, which forks the session with `--resume --fork-session` and records it. |
| Claude Squad (smtg-ai) | `070eb93`, 2026-11-13 | terminal app that runs agents in tmux and worktrees | **No,** and no usage at all: it saves title, path, branch, status, program, worktree, and diff stats (`session/storage.go`). |
| ccusage | `9514138`, 2026-12-08 | usage reports | **Yes, all of them**, but it only reports: it reads every `~/.claude/projects/**/*.jsonl` and `~/.config/claude/projects/**/*.jsonl` (`rust/adapters/claude/README.md`). It supervises nothing. |

So every tool that **runs** agents knows only the sessions it started,
and the one tool that sees **all** sessions reads Claude Code's files and
controls nothing. Supervising (outcome, denials, stopping) needs the
tool to start the agent; usage can be read from the files whoever
started it.

## Points for sliceflow's own reader

- **Kraft stores what sliceflow plans to:** `tokens_in`, `tokens_out`,
  `tokens_cache_write`, `tokens_cache_read` as columns, with NULL for
  unknown ("NULL: unknown split"), and `pid` with `pid_start_time`. Its
  comment notes that the `output_tokens` of a stream-json `assistant`
  line is the count at the start of the message, not the final one
  (64 against 7,701), so it does not use the live stream for output
  tokens. sliceflow reads the session file after the run; its answers
  matched claude's own totals (see the research doc, 2026-12-08).
- **ccusage's rules for duplicates** (`rust/adapters/claude/src/README.md`):
  a subagent's or side question's file can **replay** answers of the
  main conversation with the same message id and their cache reads, and
  ccusage keeps the main one (its issue #913 was overcounting). Claude
  Code "can copy one response into multiple session transcripts", so
  ccusage also matches the request id across sessions. sliceflow counts
  an id once across the main file and its subagents' files, reading the
  main file first, so a replay is dropped. A copy into **another**
  session (e.g. a session forked with `--fork-session`) is not handled:
  a forked session would count the copied answers again.
- **A second place for the files:** ccusage also reads
  `~/.config/claude/projects`. sliceflow reads only `CLAUDE_CONFIG_DIR`
  or `~/.claude`. That folder does not exist on the machine measured,
  and when Claude Code uses it was not checked.

## When the launcher dies during a start (2026-12-09)

Read from source, shallow clones: Kraft `fd26d2b` (2026-12-09), vibe-kanban
`09576b3` (2026-12-05). The question: if the process that starts an agent
dies between the start of the agent and the save of its record, what
finds the agent?

- **Neither tool checks this during the start.** Both have one long-lived
  server that starts every agent, and both repair after a crash with a
  sweep when the server starts again.
- **vibe-kanban:** `cleanup_orphan_executions`
  (`crates/services/src/services/container.rs`), "call at startup", marks
  every execution still marked running as `Failed`, with no exit code. The
  agents were children of the server, so they are taken as gone.
- **Kraft:** the row of a worker session is saved **before** the launch,
  as `pending` (`src/kraft/store/sessions.py`, `INSERT ... 'pending'`).
  After the launch, `session_running` saves the pid and `pid_start_time`
  and sets `running`; if a pause came in between, it returns false and
  "the caller stops the child it just launched". At startup,
  `src/kraft/worker/reattach.py` checks each running session's pid and
  start time (`identity_ok`): it adopts the live ones, ends others from
  their files, and lists the rest as `unknown`, shown as "orphaned
  sessions" by `kraft admin doctor`. A session younger than 30 seconds
  gets a second check, because its identity may not have settled.
- **The difference with sliceflow:** both tools always have a row before
  the agent starts, so a later sweep finds every agent. In sliceflow the
  row and the start are one transaction (no gap in run numbers), so an
  agent whose command died before the commit has no row, and no later
  sweep can find it. Only its own supervisor can notice.
