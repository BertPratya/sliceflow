# Roadmap

The order of the slices, and what comes after. The design behind each
slice is in `sliceflow-design.md`. The Design column names its sections.

## How the slices are cut (decided, the human)

1. Each slice gives something to try: a real command, run on a test repo
   in the preview.
2. The slices follow the order of the workflow: each one uses the one
   before it.
3. Each slice stays under about 25-30 requirements.
4. **The state machine grows slice by slice** (design 1.4). 0002 builds
   the engine once. Each later slice adds only the moves of its own
   step, never the whole loop ahead of time. The marks (blocked,
   cancelled) come with the slices that need them.
5. **Every step sliceflow runs can be stopped and run again** (design
   1.4). This starts with 0003a, the first slice where sliceflow runs a
   step by itself. Each slice that adds a step proves it in its tests.
6. **A slice that grows too big is split into sub-slices** (2026-11-25,
   the human; numbering changed 2026-12-06, the human). The sub-slices
   take the parent's number with a letter, a, b, c, in build order, e.g.
   0003a, 0003b. The parent number alone is then a group, not a slice, the
   way a heading is not a bullet. A slice that is not split keeps its plain
   number, e.g. 0002. Slice folders have no numbers (design 2.1), so a new
   split changes only the docs that name the numbers.
7. **Old numbers** (renumbered 2026-12-06). Commits and older notes use
   these: 0001 is now 0001a; 0001a is 0001b; 0002a (agent start) is 0003a;
   0003 (agents) is 0003b; 0003a is 0003c; 0003b is 0003d; 0003c is 0003e;
   0009 is 0009a; 0009a is 0009b; 0011 is 0011a; 0011a is 0011b; 0013a
   (agents on Windows, named in specs but missing here) is 0015.

## The slices

The roadmap has two parts. **Part A is required**: what sliceflow needs
to be a complete product. **Part B is optional**: for later, when users
ask for it.

Why this order:

- **Agents come before the plan.** So the spec is reviewed by an agent
  before the plan phase starts, and each review is built once, in the
  order of the workflow (rule 2).
- **The dashboard and web actions come right after the run.** Web
  control is what sets sliceflow apart, and a dashboard needs a live run
  to show.
- **Claude Code is the first agent tool.** Codex comes in 0008. The
  first release needs both.
- **One release, at the end of Part A** (decided 2026-11-11, the human).
  sliceflow is released once, when Part A is done, so the first thing
  people try is the complete product. Renumbered the same day: the
  release moved from 0009 to 0014 (old numbers), and finish (was 0010) moved to
  Part B. The date is set in Timeline, below (2026-11-24).

### Part A: required

| # | Slice | What you can do after it | Design |
|---|---|---|---|
| 0001a | slice and events | create a slice (`sliceflow slice create`), with its branch, its worktree outside the repo (another folder can be chosen with the `worktree.dir` setting), and its spec from the built-in template; see it (`sliceflow slice status`, `sliceflow slice list`); the event log with its first event, `slice.created`, written under a file lock (on Windows too, with `LockFileEx`) | 1.13, 1.15, 2.1 |
| 0001b | plan on base | plan a slice on its base branch, in your own checkout: `slice create` writes and commits only the slice's folder there, with no branch and no worktree; the base comes from `--from`, then the `sliceflow.base` setting, then `main`; `create` refuses when the checkout is not on the base; `slice status` and `slice list` read only your checkout, and warn about a log from another branch. Changes 0001a; added 2026-11-19 | 1.13, 1.15, 2.1 |
| 0002 | spec | the state machine's engine; check a spec like a compiler (`sliceflow spec validate`); print its template (`sliceflow spec template`); see a slice's state and what comes next; set or change a slice's title and description (`sliceflow slice title` is the first command; the one for the description is settled in 0002), the first command that adds an event to an existing log. No approval yet: the spec, plan, and tasks are approved once, together, in 0004 | 1.4, 2.2 |
| 0003a | agent start | `sliceflow agent start`: run an agent (Claude Code) in the background on a slice, or on none, from a prompt, a permission level (`--allow read` or `write`), a model, an effort, and the harness; one supervisor process for each run, bound to its agent; the run's record (number for the whole project, slice, session, processes, end, usage by model, denied actions) in a SQLite database in the repo's `.git/sliceflow/` folder; `SLICEFLOW_SLICE` for agents sliceflow starts; the Claude Code adapter and the permission list. Split from agents (the old 0003) on 2026-12-01 (the human) | 1.7, 1.8, 1.9 |
| 0003b | agents | `sliceflow` keeps track of agent runs: list a slice's agent runs with their state, model, time, and usage (`sliceflow agent list`), read a run's conversation, newest page first (`sliceflow agent show`), stop a run and its child processes (`sliceflow agent stop`), and continue a conversation as a new run (`sliceflow agent continue`); a reader per agent tool that reads the tool's own session files, the single source of truth, so `sliceflow` saves no copy of a conversation; who caused each event (`by`). Starting a run, the Claude Code adapter, the permission list, the run's record, and `SLICEFLOW_SLICE` moved to 0003a (2026-12-01, the human), and the silence check and time limit to 0003e. Settings per role moved to 0005, and binding the lead to 0009b; the spec review to 0003c, and the live page to 0003d (2026-11-25, the human) | 1.7, 1.8, 1.9 |
| 0003c | spec review | `sliceflow spec submit`: an agent reviews the spec, read-only; its answer is JSON, checked against a schema, and saved as an event; `sliceflow` sets the verdict from the findings; `slice status` shows the result and what comes next. Split from agents (the old 0003) on 2026-11-25 | 1.9, 2.2 |
| 0003d | live view | a page in the browser, on 127.0.0.1 with a token, that streams a running agent's events live, and opens an old run a page at a time, newest first, through the same readers as `sliceflow agent show`. Split from agents (the old 0003) on 2026-11-25 | 1.8 |
| 0003e | agent watch | the supervisor of a run stops an agent that is silent for too long or over its time limit, and records `stalled` or `timed-out`; what happens next (retry, a lead, the user) is 0005 and 0009a. A long command sends no events, so "silent too long" needs a generous limit or another signal. Added 2026-12-01 (the human) | 1.8 |
| 0004 | plan | write the plan and tasks; an agent reviews them; approve the spec, plan, and tasks once, together, with the terminal prompt (the approval records `via`); the slice is ready to build; the preview checklist is built from the spec; `spec validate` reports a requirement or scenario number reused for something new after approval; the rules for changing an approved document | 1.6, 2.3 |
| 0005 | the run | `sliceflow run` builds an approved plan, one task at a time: it makes the slice's branch and worktree the first time it starts (until then a slice has none, 0001b); worktrees reused, with setup; a commit per round, a `--no-ff` merge per task; checks, task review, fix rounds; `sliceflow stop`, continue, and retry of a failed task; "Needs you"; a reached rate limit pauses the run; `sliceflow diff` by state (the whole slice, one task, one review round, since an approval); settings per role in `sliceflow.yaml` (personal overrides in git config), moved from agents (the old 0003) | 1.8, 1.15, 2.4 |
| 0006 | dashboard | `sliceflow serve`, grown from the live page of 0003d: every slice live in the browser, on 127.0.0.1 with a token: tasks, agent activity grouped by slice, usage, "Needs you", and the diff view (changed files, a colored diff, the comparison picker, from the same core as `sliceflow diff`) | 1.8 |
| 0007 | web actions | stop, continue, and retry from the browser; approve or reject in the browser (`via: browser`), with the document and what changed; browser notifications; open a worktree in the editor (`sliceflow open`) | 1.6, 1.8, 2.4 |
| 0008 | Codex | a second agent tool, through the Codex app server; proves the adapter shape; one tool can review what the other wrote; binding and the sandbox for Codex | 1.9 |
| 0009a | cases and the lead | each stop goes to the right level: the case shape, routing by kind, the chat lead through `sliceflow wait`, the fallback lead (always on), and "blocked: needs the human" | 1.6, 1.7 |
| 0009b | chats | each slice has its own chats, so you never search for the right one: a chat bound to a slice (`bind` and `unbind` for a lead in a terminal, one function that picks the slice, the slice name optional in every command), moved from agents (the old 0003); the slice's page in the dashboard lists its chats; open a slice's chat in the agent's own app: Claude Code Remote Control on claude.ai/code, the Codex app, and Claude Desktop if it can open a given session (to check). Every way to open a chat is optional. Added 2026-11-25 | 1.7 |
| 0010 | reliability | a run survives a killed `sliceflow`, a lost network, a stuck agent: retries, finding a run whose supervisor was killed (the process check first; a heartbeat or a lock only if it is not enough), checking the log against reality on restart; `sliceflow retry` for any failed or stopped step; taking over a lock left by a crashed `sliceflow`. Time limits per agent run and the silence check moved to 0003e (2026-12-01, the human) | 1.8, 2.4 |
| 0011a | parallel tasks | independent tasks run at the same time: worker slots (one reused worktree each), `touches` overlap, merge queue, conflicts | 2.4 |
| 0011b | stacking | plan a group of slices, where each one needs the code of the slice before it, e.g. one feature split into slices; review and approve the group once; `sliceflow` builds the slices one after another, by itself. Open, decided when 0011b starts: how a slice builds on the one below it before that one is merged (from its finished branch, with updates merged in, never rebased), or waits for the merge. Moved from Part B on 2026-11-25 | 2.6 |
| 0012 | configurable steps | pick and order the built-in steps | 1.10 |
| 0013 | budgets, cancel, cleanup | budget caps in tokens per task and per slice; cancel and reopen a slice; clean up a slice half made by a crash | 1.9, 2.7 |
| 0014 | first release | `sliceflow init`, the lead's guide as a skill, `--version`, release binaries for Windows, macOS, and Linux, a README with the pitch, a demo GIF and video, and a website for sliceflow | 1.1, 1.7 |

### After Part A: Windows (decided 2026-12-06, the human)

Windows comes last, after all of Part A. Development and testing happen
on Linux first; the human then switches to a Windows machine.

| # | Slice | What you can do after it | Design |
|---|---|---|---|
| 0015 | agents on Windows | agent commands (`agent start` and the agents slices) work on Windows; until then they print an error that says they do not work there yet and change nothing (`agent-start` and `agents` specs) | 1.9 |

### Timeline (decided 2026-12-06, the human)

All of Part A in 16 weeks, from 2026-12-07 to 2027-03-28. This replaces
the 12-week timeline of 2026-11-24, which ended on 2027-02-16. **The table
is the minimum pace, not a limit:** when a slice is done early, the next
one starts at once.

| Week | From | Slices |
|---|---|---|
| 1 | 2026-12-07 | 0003a agent start (finish) |
| 2 | 2026-12-14 | 0003b agents |
| 3 | 2026-12-21 | 0003c spec review, 0003e agent watch |
| 4 | 2026-12-28 | 0003d live view |
| 5 | 2027-01-04 | 0004 plan |
| 6-7 | 2027-01-11 | 0005 the run |
| 8 | 2027-01-25 | 0006 dashboard |
| 9 | 2027-02-01 | 0007 web actions, 0012 configurable steps |
| 10 | 2027-02-08 | 0008 Codex |
| 11 | 2027-02-15 | 0009a cases and the lead, 0009b chats |
| 12 | 2027-02-22 | 0010 reliability, 0013 budgets, cancel, cleanup |
| 13 | 2027-03-01 | 0011a parallel tasks, 0011b stacking |
| 14 | 2027-03-08 | 0014 first release |
| 15-16 | 2027-03-15 | polish |

0015 (Windows) comes after this table.

- **How:** agents build at night, from the day's spec, plan, and tasks;
  the human decides in the evening and reviews by risk in the morning
  (AGENTS.md). Fast mode for slices with no new idea; the human writes
  only the ideas new to them.
- 0010 (processes and restarts) and 0011a (parallel tasks) are the
  slices most likely to run long.

### Part B: optional

Numbered when they are picked. No fixed order.

| Slice | What you can do after it | Design |
|---|---|---|
| finish | the full path to `main`: integration review, the preview, result approval, update from `main`, then a local `--no-ff` merge or a pull request (`finish: pr`, the push approved by the human); deferred findings go to the backlog. Moved from Part A on 2026-11-11; whether it comes back is decided later | 2.4, 2.5 |
| stable output | errors as JSON with codes; the event log and `--json` documented and versioned; a parsed document as JSON (e.g. `sliceflow spec show --json`) | 1.13 |
| user hooks | your own hooks before and after events, with a trust check before a repo's hooks run | - |
| team view | teammates' slices from remote branches, and whose slice it is | - |
| configurable templates | a project changes the template text and the reading rules | 1.13 |
| Spec Kit import and files | turn a Spec Kit feature into a slice once, or read Spec Kit files directly | 1.13 |
| GitHub issue to slice | `sliceflow slice create --from-issue 42`, through the local `gh` | - |
| MCP server | agent tools see sliceflow's commands as tools | - |
| container profile | a run inside a container, for full autonomy with a safe wall | 1.9 |
| analytics | rounds, time, and tokens per phase, over many slices | - |
| more agent tools | e.g. Gemini CLI, OpenCode | 1.9 |
| diff view, step 2 | side-by-side, syntax colors, and comments on lines that go to the agent as review findings | 1.8 |
| doctor | `sliceflow doctor`: checks a repo is ready, and cleans up worktrees left behind | 1.15 |

### Notes

- **0014 is the first public release.** It comes after all of Part A.
  So the first thing people try is a slice built and controlled from the
  browser, with Claude Code or Codex, that survives a crash, and runs
  tasks in parallel. Without finish (Part B), merging into `main` is
  done by hand with git. Agent commands on Windows come after it, in
  0015.
- **0002 to 0004 make one planning phase with one approval.** 0002 ends
  at a checked spec. 0003c adds the spec review by an agent. 0004 ends at
  the approval of the spec, plan, and tasks together.
- **Windows last** (2026-12-06, the human). Native Windows has no
  sandbox for Claude Code (design 1.9), so from 0015 a run on Windows
  has only layers 1 and 3 of the permissions.
- **The biggest unknowns** are 0003a (running agents headless) and 0010 (processes and
  restarts on three systems). A small prototype before each of them
  lowers the risk.
- **sliceflow's own chat page** (2026-11-25, the human): a chat with
  an agent inside the dashboard, drawn from its headless stream, so a
  user needs nothing but a browser. Optional, like every way to open a
  chat (0009b). Whether it goes in Part A, after 0009b, or in Part B is
  decided after the 0003a prototype shows whether sending messages to a
  running Claude Code works well. Codex's app server is two-way by
  design.
- The numbers, order, and contents of the later slices may still change
  when we get there.

## After the slices

- **Feedback month.** After the first release, about a month for what
  the first users find (see Timeline).
- **Use it for real.** After the first release, run real slices with
  `sliceflow` on this repo and one other project, and fix what hurts.
  Then a write-up with real numbers: time, tokens, and how often the lead
  or the human was needed. This is an activity, not a slice.
- **A portfolio website** for the human, made with AI. It is not part of
  sliceflow, so it is an activity, not a slice.
