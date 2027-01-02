# agent-mission-control for Claude Code

A Claude Code plugin with no logic in it: each hook runs `amc hook
claude-code`, which strips the hook's payload to the few fields
agent-mission-control needs (no file contents, no command output, prompts cut to a
title) and posts it to the daemon's per-user Unix socket. It
exits 0 without printing anything, so it can never block or steer Claude. If
the daemon isn't running, the hook returns at once (400ms timeout at most). The daemon
(`internal/claudecode`) does the rest: state per session, the question
Claude asked you, and done/stuck judgment from `Stop`'s
`last_assistant_message` plus the transcript.

Claude Code sessions are **observe-only** in agent-mission-control. There is no API
to type into a Claude Code session, so you answer in the terminal (the
dashboard can focus it, and in kitty select its tab: the hook reports which
one, see [Jumping to the agent's tab](../../README.md#jumping-to-the-agents-tab)).

A headless run (`claude -p`) is told apart by the
`CLAUDE_CODE_SESSION_ATTENDED` variable Claude Code gives its hooks. Nobody can
answer it, so a permission it asks for never shows as "needs you", and its final
verdict stays in the list after the process exits.

## Install (no marketplace needed: a "skills-dir" plugin)

```bash
ln -s ~/Projects/agent-mission-control/integrations/claude-code ~/.claude/skills/agent-mission-control
```

It loads in new sessions as `agent-mission-control@skills-dir` (or `/reload-plugins`
in a running one). `amc` must be on `PATH` (`~/.local/bin`).

Turn it off: `claude plugin disable agent-mission-control@skills-dir`. Remove: delete
the symlink.
