# agent-mission-control omp extension

Reports omp (oh-my-pi) session events to the amc daemon, so `amc list` and
the desktop UIs see omp sessions like any other agent: state, questions
(the `ask` tool), turn results and token usage.

`amc install --only omp` stages `package.json` and `amc.mjs` under
`~/.local/share/agent-mission-control/omp` and runs
`omp plugin link` on it, so every new omp session loads the extension.
Nothing is installed into omp itself beyond that link;
`amc uninstall` removes it (`omp plugin uninstall agent-mission-control`).

## What it sends

Each lifecycle event becomes one small JSON POST to the daemon's
`/hooks/omp` endpoint:

| omp event | amc event |
|---|---|
| `session_start`, `before_agent_start` | `turn_start` (title from the prompt) |
| `tool_execution_start` | `tool_start` (`ask` → waiting on you) |
| `turn_end` | `turn_end` (final text, stop reason, model, token usage) |
| `session_end` | `session_end` |

Every POST carries `session_key: "<pid>:<cwd>"` (omp events have no session
id, so a resumed session counts as a new workflow), the pid and working
directory, and the terminal environment (kitty or iTerm2) so the UI can
focus the right tab.

## Configuration

- `AMC_ADDR` — daemon address, default `127.0.0.1:4200`.
- The daemon's TCP listener requires its Bearer token, read from
  `$XDG_RUNTIME_DIR/agent-mission-control/token` or
  `~/.cache/agent-mission-control/run/token` (0600, this user only) —
  the same token the amc CLI itself uses.

Failures are swallowed: a stopped daemon never disturbs the omp session.

## Caveats

- `omp plugin link` is per profile: rerun `amc install --only omp` under
  each `--profile` you use.
- Verified against omp 19.8.11; omp's extension API is internal and may
  change between versions.
