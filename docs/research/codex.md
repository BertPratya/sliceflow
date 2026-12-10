# Codex: what its docs say (for slice 0008)

Read on 2026-12-08, from the official docs, through a fetch tool. Parts
of the long pages came back only as a summary, not word for word: those
are marked "(summary)". Nothing here was run or measured. Check each
point against the live docs, and probe it, before building on it.

Pages read: github.com/openai/codex/blob/main/docs/config.md (whole);
learn.chatgpt.com/docs/config-file/config-reference (the first part word
for word, the rest a summary); learn.chatgpt.com/docs/codex/cli (whole);
learn.chatgpt.com/codex/hooks, /codex/non-interactive-mode, and
/codex/sandboxing (the first part word for word, the rest a summary).
Not read, and likely useful: /codex/long-running-work,
/codex/integrated-terminal, /codex/config-file/environment-variables,
/codex/permissions.

## A program that every command runs through

- **No setting like Claude Code's `CLAUDE_CODE_SHELL_PREFIX` was found:**
  no prefix, wrapper, custom shell, or exec setting (summary).
- **Hooks are the closest:** a `PreToolUse` hook can match Bash, and can
  deny or **rewrite** a command; for Bash the rewritten input must have
  a string `command` field (summary). So a hook could turn `npm test`
  into `sliceflow-shell 'npm test'`, which acts as a prefix. That use is
  our idea, not the docs'.
- Hooks are set in `hooks.json` or `[hooks]` in `config.toml`, behind
  `features.hooks` (summary). Word for word: "Non-managed hooks must be
  reviewed and trusted before they run." A setting in `requirements.toml`,
  `allow_managed_hooks_only = true`, ignores the user's, the project's,
  and the session's hooks. Either could keep a hook of sliceflow from
  running.
- A hook with `async = true` runs in the background and cannot block or
  rewrite (summary).

## The shell, and long commands

- Which shell runs a command is not documented. An example shows
  `"command":"bash -lc ls"` (summary). `allow_login_shell` (default
  true) and `shell_environment_policy` exist; the latter only changes
  environment variables.
- `features.unified_exec`: "Use resumable command execution (stable;
  enabled on all platforms)", and `background_terminal_max_timeout`
  (polling of background terminals) exist as settings (summary). What a
  background terminal is, is not explained on the pages read.
- Sandbox: Seatbelt on macOS; on Linux and WSL2 the first `bwrap` on
  `PATH` (summary).

## Output of `codex exec --json`

- JSON lines with `thread.started`, `turn.started`, `turn.completed`,
  `turn.failed`, `item.*`, and `error`; a command is an item, e.g. an
  `item.started` with `"command":"bash -lc ls","status":"in_progress"`
  (summary).
- Whether a command's output comes while it runs is not documented.
- No cost in money is reported (from memory, not from these pages): see
  the backlog row on the cost of a run.
