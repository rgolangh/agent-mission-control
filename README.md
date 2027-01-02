# agent-mission-control

One place to see the state of all your coding-agent sessions (who is
working, who is **waiting on you**, who finished, who is stuck) and to answer
them without hunting for the right terminal tab.

![agent-mission-control CLI: see which agents need you, read a question, answer it, approve a permission and nudge a stuck agent](docs/demo/cli.gif)

The unit is the **workflow**, not the tool. Every agent session reports into
one daemon through a small per-tool adapter. The daemon tracks state, works
out whether an idle agent is *done*, *stuck* or *waiting for you*, and lets
you (or an orchestrating agent, over MCP) answer it.

## What it supports

| Source | How it connects | You can |
|---|---|---|
| **OpenCode v2** | The daemon finds the shared background service on its own loopback port, verifies it owns the port, and attaches with the service password from `~/.config/opencode/service.json`. No plugin, nothing installed into OpenCode | See state, answer questions, approve or reject permissions, send follow-ups |
| **OpenCode v1** | Daemon reads OpenCode's own HTTP/SSE API. A tiny plugin gives a plain `opencode` an authenticated local port so every session is discovered automatically | See state, answer questions, approve or reject permissions, send follow-ups |
| **Claude Code** | A hooks-only Claude Code plugin pushes session events to the daemon | See state, questions and permission prompts (answer in the terminal; Claude Code has no input API) |
| **Codex** | Daemon connects to a shared Codex app-server Unix socket | See state, answer questions, approve or reject command and supported file requests, send follow-ups |
| **omp**, **pi** | One small extension (registered by `amc install`) pushes session events to the daemon | See state, questions and token usage (answer in the terminal; neither has an input API). pi has no `ask` tool, so a question shows once the turn ends |

With `amc install --enable`, the AMC service discovers Codex's default shared
app-server socket automatically when it appears. Start Codex normally on a
version configured to use its shared daemon. `amc list` and the desktop UI
then work without a separate AMC terminal. Codex versions or sessions using a
private app-server are not discovered through this socket.

To connect a Codex terminal through an explicitly selected shared app-server:

```bash
codex app-server --listen unix:///tmp/codex-amc.sock
codex --remote unix:///tmp/codex-amc.sock
amc serve -codex-socket /tmp/codex-amc.sock
```

The adapter watches sessions loaded on that server. It subscribes to a session
only while it is working or waiting for input, so after its terminal closes
an idle session is unloaded by the app-server (about a minute later) and
disappears from `amc list`; `amc send` to a finished session resubscribes it.
Existing sessions in a different Codex process are not automatically attached. Codex subagents are
excluded because Codex does not accept direct messages to them. Structured Codex
questions use an experimental app-server interface. Only the listed approval
choices are offered; other approval request types must be answered in Codex.
File approvals are available only when the complete proposed diff was observed
and is at most 32 KiB; otherwise, review and answer in Codex.
For a Codex app-server using its default control socket, pass
`-codex-socket default` instead of a path. This also honors `CODEX_HOME`.

For adapters that report token usage (currently Codex), `amc get` displays the
most recently observed counts, including cached input tokens. The daemon
estimates an expiry 30 minutes after the latest
usage update and warns five minutes before it, if that request used cached
tokens. Desktop clients notify once per observation. Configure the assumptions with `-cache-lifetime` and
`-cache-warning-lead`, or disable warnings with
`-cache-warning-lead=0`. The backend does not expose cache expiry, so
the warning cannot guarantee the cache is still warm or that the next request
will hit it. A follow-up itself uses tokens; send one only if it is useful.

Ways to look at it:
- **CLI:** `status`, `show`, `answer`, `send`.
- **MCP server:** for an orchestrating agent.
- **Desktop UI:** a widget for [Omarchy](https://omarchy.org)'s shell, a
  [GNOME Shell extension](ui/gnome/README.md), or the macOS
  [menu-bar app](ui/macos/README.md). All three have an indicator, the workflow
  list, notifications, and a jump to the agent's terminal (see
  [Jumping to the agent's tab](#jumping-to-the-agents-tab)).

<img src="docs/demo/promo.gif" width="720" alt="Three agents working; one asks which session store to use, the Omarchy bar icon turns amber and notifies, the panel opens and the answer Redis is picked, then all three finish and the bar goes calm">

([mp4](docs/demo/promo.mp4))

**Done vs stuck vs waiting** is decided by ordered, evidence-quoting rules
(no LLM). They read how the turn ended: errors, finish reason, a closing
question or an optional offer, "I couldn't…" blockers, open todos. A session
with no activity at all for 15 minutes is flagged as hung.

### Jumping to the agent's tab

The terminal button raises the window the agent runs in. For OpenCode's
shared background service, that is the window of the TUI showing the
session, which the daemon finds among the TUIs connected to the service. If
two TUIs were started in the same directory without `-s`, it can't tell them
apart.

A tabbed terminal runs all of its tabs in one process, so raising the window
may still show another tab. Where the agent reports from inside its
terminal (the Claude Code hook does, on every event), it also says which
tab, and the button selects it. Only kitty is supported so far, and only when
its remote control listens on a socket. In `kitty.conf`:

```
allow_remote_control socket-only
listen_on unix:${XDG_RUNTIME_DIR}/kitty-{kitty_pid}
```

Only the kind of terminal, its control socket and the tab's id are kept,
and they are checked before they are stored or used. OpenCode sessions
don't report a tab yet: their events come from the service, not from the
terminal.

## Requirements

- Linux (systemd user service) or macOS 13+ (launchd LaunchAgent, menu-bar app)
- Go 1.27+ to build
- OpenCode, Claude Code, and/or Codex

Discovery on Linux reads `/proc`; on macOS it uses `netstat -anv -p tcp` and
`ps`, and only maps sockets of your own processes (same guarantee as
unreadable `/proc/<pid>/fd`). The Omarchy widget and GNOME extension are
Linux-only; on macOS the menu-bar app ([ui/macos](ui/macos/README.md)) is the
desktop UI, and the CLI and MCP work the same.

## Install

### From a package (Arch / Omarchy, Fedora)

The package puts `amc` in `/usr/bin`, a systemd user service in
`/usr/lib/systemd/user`, the GNOME Shell extension in
`/usr/share/gnome-shell/extensions` and the agent integrations and Omarchy
widget in `/usr/share/agent-mission-control`. Then, once per user (not as root)
(maintainers: [packaging/README.md](packaging/README.md)):

```bash
# Arch / Omarchy: the release's package (aarch64: swap x86_64 for aarch64). Download it
# first: pacman wants a signature for a URL, but not for a local file.
# The AUR package agent-mission-control-bin is coming (AUR sign-ups are closed for now).
curl -LO https://github.com/rgolangh/agent-mission-control/releases/download/v0.2.0/agent-mission-control-bin-0.2.0-1-x86_64.pkg.tar.zst
sudo pacman -U ./agent-mission-control-bin-0.2.0-1-x86_64.pkg.tar.zst
# Fedora (COPR)
sudo dnf copr enable rgolan/agent-mission-control && sudo dnf install agent-mission-control

amc install --enable   # enable the service, add the agent integrations and desktop UI
amc doctor
```

`.pkg.tar.zst` and `.rpm` files are also attached to every
[release](https://github.com/rgolangh/agent-mission-control/releases/latest)
(`sudo pacman -U ./…` / `sudo dnf install ./…`). With the packaged binary,
`amc install` uses the packaged service and GNOME extension instead of
per-user copies (and removes per-user copies an earlier install wrote, which
would shadow them), and links the integrations to the package's files, so
upgrades update them. After a package upgrade, `systemctl --user restart
agent-mission-control` (the RPM restarts it for you) and, on Omarchy,
`omarchy-restart-shell`.

On Omarchy, `amc install` also puts the bar widget in place, at the
daemon's version ([details](ui/omarchy/README.md#install)).

### From the release binary

Download the binary for your machine from the
[latest release](https://github.com/rgolangh/agent-mission-control/releases/latest),
check it, and let it install itself:

```bash
curl -LO https://github.com/rgolangh/agent-mission-control/releases/latest/download/amc-linux-amd64
curl -LO https://github.com/rgolangh/agent-mission-control/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
chmod +x amc-linux-amd64
./amc-linux-amd64 install --dry-run   # see what it will do
./amc-linux-amd64 install
amc doctor
```

Or from source: `CGO_ENABLED=0 GOBIN=~/.local/bin go install -trimpath github.com/rgolangh/agent-mission-control/cmd/amc@latest`,
then `amc install`.

### On macOS

There is no package. The tarball carries the daemon **and** the menu-bar app;
the bare binary is the daemon only.

**Tarball (with the menu-bar app).** From the
[latest release](https://github.com/rgolangh/agent-mission-control/releases/latest),
take `amc-X.Y.Z-darwin-arm64.tar.gz` (Intel: `-amd64`):

```bash
tar -xzf amc-X.Y.Z-darwin-arm64.tar.gz
cd amc-X.Y.Z-darwin-arm64
./amc install --dry-run     # shows the app going into ~/Applications
./amc install --enable      # daemon, LaunchAgent, integrations, and the app
```

`amc install` copies `Agent Mission Control.app` (next to `amc` in the tarball)
into `~/Applications` and opens it. From then on:
`~/.local/bin/amc` is the installed daemon binary.

**Bare binary (daemon only):**

```bash
# Apple Silicon: amc-darwin-arm64; Intel: amc-darwin-amd64
curl -LO https://github.com/rgolangh/agent-mission-control/releases/latest/download/amc-darwin-arm64
curl -LO https://github.com/rgolangh/agent-mission-control/releases/latest/download/SHA256SUMS
shasum -a 256 --check --ignore-missing SHA256SUMS
chmod +x amc-darwin-arm64
./amc-darwin-arm64 install --dry-run
./amc-darwin-arm64 install
amc doctor
```

This one installs no app: there is no bundle next to the binary. `amc install`
says so, and `amc doctor` lists it as a note rather than a problem.

**From source:** `make macos-app && make install` builds the app, stages it at
the repository root (where `amc install` looks for it) and runs
`./amc install --enable`. `amc install` only finds the app next to the `amc`
it is running, so a `go install`ed binary installs none.

Things that differ from Linux:

- `~/.local/bin` is **not** on the default zsh `PATH`. Add it before hooks can
  run `amc`: `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`.
- Anything downloaded through a browser is quarantined by Gatekeeper. Use
  `curl` (as above), or clear the attribute after extracting — the tarball's
  members carry it:

  ```bash
  xattr -d com.apple.quarantine amc
  xattr -dr com.apple.quarantine "Agent Mission Control.app"
  ```

  Right-click → **Open** on the app once does the same for it. Neither the
  binaries nor the app are Developer ID signed or notarised: the arm64 binary
  carries the Go linker's ad-hoc signature, the amd64 one is unsigned, and the
  app is ad-hoc signed by its build.
- `amc install` writes `~/.local/bin/amc`, the LaunchAgent
  `~/Library/LaunchAgents/io.github.rgolangh.agent-mission-control.plist`
  (which starts the daemon at login and restarts it if it fails) and logs to
  `~/Library/Logs/agent-mission-control.log`.
- The menu-bar app goes into `~/Applications`. "Launch at login" in its menu is
  a per-app login item (`SMAppService`), which macOS only accepts from
  `~/Applications` or `/Applications`. A rebuild changes the app's ad-hoc
  signature and macOS then drops the registration: switch the toggle off before
  re-installing the app, and on again after.
- An app you already keep in `~/Applications` is not overwritten: `amc install`
  refuses (it did not write it) unless you pass `--force`. To install
  everything else without touching it, name the other components:
  `amc install --only daemon,opencode,claude-code`.
- The app talks to the daemon over `127.0.0.1:4200` with the Bearer token in
  the runtime directory, exactly like the other UIs. Quitting it leaves the
  daemon running. `--print-state` and `--render-panel /tmp/panel.png` are there
  for when it shows something odd ([ui/macos](ui/macos/README.md)).
- There is no `XDG_RUNTIME_DIR` on macOS, so runtime files live in
  `~/Library/Caches/agent-mission-control/run`. If you do set
  `XDG_RUNTIME_DIR`, the LaunchAgent reads it from the plist: re-run
  `amc install` after changing it. A socket path over 103 bytes cannot bind;
  `amc doctor` points this out.
- Restart the daemon with
  `launchctl kickstart -k gui/$(id -u)/io.github.rgolangh.agent-mission-control`,
  and read the log with `tail -f ~/Library/Logs/agent-mission-control.log`.
- The agent appears in System Settings → General → Login Items, where it can be
  disabled. Re-enable it there and run `amc install` again.
- The tarball also contains a portable plist if you prefer
  `launchctl bootstrap gui/$(id -u) …` over `amc install`; `amc install` is the
  supported route.

`install` puts in place, for your user only:
- the binary, in `~/.local/bin` (not with a package: that one is in `/usr/bin`);
- a systemd user service, which it starts (with a package: enables the packaged
  one), or a launchd LaunchAgent on macOS;
- the OpenCode bridge plugin, if OpenCode is installed;
- the Claude Code hooks plugin, if Claude Code is installed
  (with a package, these two and the Omarchy widget are links to the package's files);
- the desktop UI it detects: the omarchy-shell widget (unless `omarchy plugin
  add` manages it), the GNOME Shell extension (unless packaged), or on macOS
  the menu-bar app (when the bundle sits next to the `amc` you ran).

It only adds files and never edits your existing configuration. It refuses to
overwrite anything it didn't write (unless `--force`) and leaves symlinks
alone. Commands that change another tool's settings, like enabling a shell
extension, are printed for you to run, or run with `--enable`. Use
`--only opencode,claude-code` to pick components. `amc uninstall`
removes exactly what was installed and unchanged.

## Use

```bash
amc list                   # every workflow (also: amc status)
amc get <id>               # pending questions + history (also: amc show)
amc answer <id> <choice>   # option label or number; for permissions: once | always | reject
amc send <id> <text...>    # follow-up message to a finished or stuck agent
```

`amc send` refuses to send while a structured question or approval is pending.
Use `amc get <id>` to inspect it, then `amc answer <id> <choice>` to respond.
This keeps a follow-up from accidentally approving a request or bypassing a question.
It is also refused for stale workflows (their server is unreachable) and for
Claude Code workflows, which are observe-only through the daemon: answer those
in their terminal. (The macOS menu-bar app can type a follow-up into a Claude
Code session running in iTerm2, through AppleScript.)

Completed (`done` or `failed`) workflows from any adapter are removed from AMC
after 10 hours without activity. Running, waiting and stuck workflows are not
expired. Configure the retention with `amc serve -completed-idle-after=24h`;
`0` disables expiration. This removes only AMC's workflow record, not the
session stored by the agent tool.

The list survives a daemon restart: it is kept in
`~/.local/state/agent-mission-control/state.json` (macOS: `~/Library/Application
Support/agent-mission-control/`), readable by you only. It holds titles,
directories, statuses and the latest one-line message, never transcripts or
pending questions. After a restart, workflows that were running or waiting show
as `stale`, and can't be answered, until their agent reports again; sessions
whose terminal closed meanwhile are dropped. `amc serve -state-file ""` keeps
nothing on disk. A headless `claude -p` run keeps its final verdict, marked
`(exited)`, until the same retention expires it.

The daemon has no separate config file. To
change the systemd user service, inspect its current command with
`systemctl --user cat agent-mission-control.service`, then run
`systemctl --user edit agent-mission-control.service` and override `ExecStart`
(clear the old value first) with that command plus the desired flag. Restart
the service after saving the override.

MCP (e.g. Claude Code): `claude mcp add agent-mission-control -- amc mcp`.
Tools: `list_workflows`, `get_workflow`, `answer_workflow`, `resolve_permission`
(`once` / `reject` only), `send_to_workflow`.

## Security

agent-mission-control can approve agent permissions, which run commands as you, so
access is locked to your user:
- **Unix socket:** the CLI, hooks and MCP use a socket only your user can reach.
- **Token on TCP:** the widget's TCP port needs a per-start bearer token.
- **Bridge:** the OpenCode bridge needs a token and is protected against DNS rebinding.
- **Agent text is untrusted:** it's rendered as plain text, never passed to a shell, and labelled untrusted for MCP clients.

Read [SECURITY.md](SECURITY.md) before allow-listing MCP tools. The full
analysis is in [docs/threat-model.md](docs/threat-model.md).

## Status

Early and moving fast; interfaces may change. Tested against OpenCode 1.18
and 2.2 and Claude Code 2.1 on Linux. macOS: the full suite (including the
darwin `netstat`/`ps` discovery test and the launchd installer tests) runs on
macOS in CI; OpenCode/Codex integration is covered by the fake-server
integration tests, not by a live agent session yet; the launchd lifecycle has
not been exercised by a real install on a machine. Planned: more adapters
(GitHub PRs, Jira) linked to the sessions that produced them, and a shared
web view.

Using it day to day? Share install friction, workflow misclassifications, and
which agent/desktop combinations you use in a
[field-feedback issue](https://github.com/rgolangh/agent-mission-control/issues/new).
Please don't attach raw agent transcripts or logs; they may contain secrets.

## Development

```bash
go vet ./... && go test -race ./...
QT_QPA_PLATFORM=offscreen qs -p ui/omarchy/test   # headless widget harness
```

## License

[Apache-2.0](LICENSE)
