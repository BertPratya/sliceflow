# Built for Linux only, owed to macOS and Windows

sliceflow is built and tested on Linux first (decided 2026-12-15, the
human). Each piece of code that depends on the system is listed here
when its Linux version is built. When Part A works on Linux, the human
moves to macOS and Windows and builds what is owed. Until then, each
piece still builds on the other systems, and its tests skip there.

A row is closed by writing the commit (or slice) that built it for that
system.

| Piece | Linux | macOS | Windows | Code | Added |
|---|---|---|---|---|---|
| The agent tool ends when its supervisor dies | `Pdeathsig` (SIGTERM), with the starting thread locked until `Wait` | owed: no built-in way; until then the tool ends by itself when its input closes, and `agent send` refuses while it runs (SD21) | owed: a Job object that kills on close (slice 0015) | `internal/harness/proc` | 2026-12-15 |
| Stopping the agent tool: SIGTERM, then SIGKILL after 10 seconds | `cmd.Cancel` sends SIGTERM; `cmd.WaitDelay` kills | owed (the same signals should work; not tested) | owed: no SIGTERM; e.g. Ctrl+Break to a new process group, then kill (slice 0015) | `internal/harness/proc` | 2026-12-15 |
