# Agent Mission Control: macOS menu-bar app

A menu-bar item for macOS 13 and later, with the same job as the
[Omarchy bar widget](../omarchy/README.md) and the
[GNOME Shell extension](../gnome/README.md):

- **Menu-bar item:** counts the coding-agent workflows that need you (waiting
  on an answer, stuck or failed), and shows a distinct dimmed glyph while the
  daemon cannot be reached.
- **Panel:** one card per workflow, most urgent first, with **All**, **Needs
  you**, **Waiting** and **Running** views (`Ctrl+1`–`Ctrl+4`; `Ctrl+R`
  refreshes). Answer a question with one click, approve or reject a
  permission, type a free-text answer, or send a finished or stuck agent a
  follow-up. A card whose agent is not stale and whose process ids the daemon
  knows has a terminal button that brings that window forward (a card whose
  agent runs under a background host — e.g. Orca's terminal daemon — says so
  instead, because there is no window). Cards show
  status, title, age, location, the last message, a static running mark while
  the agent works, and a stale marker. The panel opens on **Needs you**
  whenever something needs you, so a waiting agent is never buried under the
  idle ones in **All**.
- **iTerm2 follow-ups:** a Claude Code session running in iTerm2 gets a
  follow-up box even though the daemon cannot deliver to Claude Code
  (observe-only server-side): the app types the text into the session
  through AppleScript and submits it with a newline.
- **Notifications:** a macOS notification when an agent starts needing you,
  and one for a cached-token expiry warning. A toggle in the footer switches
  them on — asking macOS the first time — and, once macOS has answered,
  sends the user to System Settings, which is the only place an app's
  notifications can be turned off. The panel says when notifications are off
  or unavailable.
- **Daemon down:** the panel says why (not installed, not set up, stopped,
  token missing or refused, not answering) with one action: open the
  releases page, copy `amc install --enable`, or start the LaunchAgent.
- **Launch at login:** a toggle in the panel, backed by `SMAppService`, which
  macOS accepts only from `~/Applications` or `/Applications`.
- **Quit:** in the panel's footer. Quitting the app never stops the daemon.

It is a thin client of the agent-mission-control daemon. Unlike the GNOME and
Omarchy UIs it does not draw anything of its own: all text is the daemon's,
rendered as plain text, and answering never changes what the panel shows —
the next poll shows what the agent actually did.

## Install

The release tarball carries the app next to `amc`; `amc install` copies it
into `~/Applications` and offers to open it:

```bash
tar -xzf amc-X.Y.Z-darwin-arm64.tar.gz
cd amc-X.Y.Z-darwin-arm64
./amc install --dry-run     # shows the app going into ~/Applications
./amc install --enable      # daemon, LaunchAgent, integrations, and the app
```

From source, `make macos-app && make install` builds the app, stages it at
the repository root (where `amc install` looks for it) and installs it. A
`go install`ed `amc` installs no app: there is no bundle next to the binary,
and `amc install` says so.

An app you already keep in `~/Applications` is not overwritten — `amc install`
refuses, because it did not write it, unless you pass `--force`. To install
everything but the app, name the other components:
`amc install --only daemon,opencode,claude-code`.

The app is **ad-hoc signed**, not Developer ID signed or notarised: enough for
it to run locally and for macOS to recognise it, not enough to survive a
different machine without clearing quarantine. If macOS refuses to open it
after downloading the tarball, clear the attribute on the app bundle and on
the `amc` binary — they were extracted from the same archive:

```bash
xattr -dr com.apple.quarantine "Agent Mission Control.app"
xattr -d com.apple.quarantine amc
```

Alternatively, right-click the app and choose **Open** once; macOS then
remembers it.

## Launch at login

The toggle uses `SMAppService.mainApp`, so there is no launchd plist of the
app's own. macOS only accepts a login item from a bundle in `~/Applications`
or `/Applications`, so a copy run from `ui/macos/build/` or the repository
root disables the toggle and the footer explains where to move it.

A rebuild changes the app's ad-hoc signature, and macOS then drops the login
item registration. Switch the toggle off before re-installing the app, and on
again afterwards. If macOS asks for approval, the footer links to System
Settings › General › Login Items.

## How it talks to the daemon

Same contract as the other two UIs:

- `GET http://127.0.0.1:4200/workflows` every 2 seconds (ages tick every 15
  seconds), with `Authorization: Bearer <token>`.
- `POST /workflows/{source_id}/answer` and `POST /workflows/{source_id}/send`
  for answers and follow-ups.
- The token is read from the daemon's runtime directory, with the same
  permission guard as `internal/paths`: a token other users could read
  (`mode & 077 != 0`) is ignored, not trusted. The app re-reads it, so a
  daemon restart's new token is picked up.

There is no `XDG_RUNTIME_DIR` on macOS, so the runtime directory is resolved
in the daemon's order:

1. `XDG_RUNTIME_DIR` in the app's own environment (`$XDG_RUNTIME_DIR/agent-mission-control`);
2. otherwise, the `XDG_RUNTIME_DIR` baked into the LaunchAgent's
   `EnvironmentVariables` — a Finder-launched app does not inherit it, only
   the daemon's job does. Change it with `amc install` again;
3. otherwise `~/Library/Caches/agent-mission-control/run`.

A socket path over 103 bytes cannot bind; `amc doctor` points this out.

## Diagnostics

The binary itself answers what the panel would show, without a window, a run
loop or a daemon of its own:

```bash
"Agent Mission Control.app/Contents/MacOS/AgentMissionControl" --print-state
# exit 0: the daemon answered; exit 1: it did not

"Agent Mission Control.app/Contents/MacOS/AgentMissionControl" \
  --render-panel /tmp/panel.png --fixture Tests/fixtures/workflows.json
```

`--print-state` polls once and prints the same summary the panel shows.
`--render-panel` writes a PNG of a static snapshot of the panel (the real
panel uses `ScrollView` and controls, which `ImageRenderer` draws blank).
`--fixture <json>` serves a saved `/workflows` body in place of the daemon in
either mode; unreadable fixture or failed rendering exits 2. Unknown
arguments are ignored, as Finder passes one of Apple's own.

The menu-bar app always talks to `http://127.0.0.1:4200`: the bearer token
goes with every request, so it does not follow an inherited variable.
`--url <url>` and `AMC_URL` override the address of the two diagnostics modes
only; the flag wins over the variable, and only a loopback `http(s)` URL
(`127.0.0.0/8`, `localhost`, `::1`) is accepted — anything else falls back to
the default.

## Build and test

Only the Xcode Command Line Tools are needed. There is deliberately no
SwiftPM package and no XCTest: the Command Line Tools ship neither a working
`PackageDescription` nor XCTest, so the app is one `swiftc` invocation per
architecture and the tests are a plain harness with its own `main.swift`.

```bash
./build.sh              # build/Agent Mission Control.app, arm64, ad-hoc signed
./build.sh --universal  # arm64 + x86_64, lipo'd (the release tarball's app)
./test.sh               # compiles Sources/Core + Tests and runs them
```

`build.sh` fills the bundle version from `packaging/version.sh`, so a
hyphenated prerelease falls back to `0.0.0` rather than producing a bundle
macOS will not load. The signature pins no identity, so a rebuild invalidates
any login-item registration (see above).

`test.sh` compiles `Sources/Core` and `Tests` only. `Sources/App` holds
`@main` and the SwiftUI views, and is not part of the harness: everything
testable lives in `Core`, and the App layer is a thin set of adapters.
`swiftc -swift-version 5` is used throughout; `Core` is Foundation-only apart
from `TerminalFocus`, which needs AppKit's process table.

The menu-bar icon is static on purpose: a `MenuBarExtra` label is snapshotted
and compared, so it is a pure function of the last poll — an SF Symbol, a
count badge and an opacity for the down state. No animation.

## Layout

| Path | What |
|---|---|
| `Sources/Core/` | Foundation-only logic: the workflow model and urgency rules, views and formatting, HTTP client and poller, answer/follow-up dispatch, daemon-state table and actions, login-item policy, status glyph, notification text, terminal focus. Covered by `test.sh` |
| `Sources/App/` | `@main` entry and diagnostics modes, SwiftUI menu-bar item and panel, AppKit/ServiceManagement/UserNotifications adapters |
| `Tests/` | Plain-Swift harness (`main.swift`) and `fixtures/workflows.json` |
| `Info.plist` | Bundle identity; `LSUIElement` (no Dock icon, no menu bar), macOS 13 floor, local-networking ATS exception |
| `build.sh`, `test.sh` | Build the signed bundle, build and run the tests |

The files in `Core` mirror `ui/gnome/model.js` and `ui/omarchy/Widget.qml`
where they can: urgency order, view filtering, summaries, the daemon-down
table and the terminal-focus chain all decide the same things, in the same
order, so the three UIs never disagree about a workflow.
