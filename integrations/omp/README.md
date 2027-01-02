# agent-mission-control extension for pi and omp

Reports pi and omp (oh-my-pi, a fork of pi that kept its extension API)
session events to the amc daemon, so `amc list` and the desktop UIs see
them like any other agent: state, questions (omp's `ask` tool), turn
results and token usage. One file serves both; the agents show up as
separate adapters, `pi` and `omp`.

`amc install` stages `package.json` and `amc.mjs` per agent found on PATH,
under `~/.local/share/agent-mission-control/<agent>`, and registers it:

| agent | install | uninstall |
|---|---|---|
| omp | `omp plugin link <dir>` | `omp plugin uninstall agent-mission-control` |
| pi | `pi install <dir>` | `pi remove <dir>` |

The staging directory's name is how the extension knows which agent loaded
it (and so which `/hooks/<agent>` endpoint to post to). Nothing is installed
into the agent itself beyond that registration.

## What it sends

Each lifecycle event becomes one small JSON POST to the daemon's
`/hooks/<agent>` endpoint:

| pi/omp event | amc event |
|---|---|
| `session_start`, `before_agent_start` | `turn_start` (title from the prompt) |
| `tool_execution_start` | `tool_start` (`ask` → waiting on you) |
| `turn_end` | `turn_end` (final text, stop reason, model, token usage) |
| `session_end` (omp), `session_shutdown` (pi) | `session_end` |

Every POST carries `session_key: "<pid>:<cwd>"` (the events have no session
id, so a resumed session counts as a new workflow), the pid and working
directory, and the terminal environment (kitty or iTerm2) so the UI can
focus the right tab.

## Configuration

- `AMC_ADDR` — daemon address, default `127.0.0.1:4200`.
- The daemon's TCP listener requires its Bearer token, read from
  `$XDG_RUNTIME_DIR/agent-mission-control/token` or
  `~/.cache/agent-mission-control/run/token` (0600, this user only) —
  the same token the amc CLI itself uses.

Failures are swallowed: a stopped daemon never disturbs the session.

## Caveats

- `omp plugin link` is per profile: rerun `amc install --only omp` under
  each `--profile` you use.
- Verified against omp 19.8.11; omp's extension API is internal and may
  change between versions.
- pi 1.10.0: session start and shutdown verified live; `turn_end` follows
  pi's documented event shape but was not yet observed. pi has no `ask`
  tool, so a question is only caught when the turn ends (the done/stuck
  rules read the final text). pi's `session_shutdown` also fires on
  `/new`, `/resume` and `/reload`; the next event starts a new workflow.
