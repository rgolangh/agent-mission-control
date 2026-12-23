// DiagnosticsTests.swift - the text `--print-state` prints. It is the headless
// answer to "what does the app see?", so it names the daemon's state first and
// then one line per workflow, in the order the panel would show them.

import Foundation

private let now = RFC3339.parse("2026-11-17T12:00:00Z") ?? Date()

private let context = DaemonContext(
	url: "http://127.0.0.1:4200", tokenPath: "/tmp/rt/agent-mission-control/token",
	plistPath: "/Users/test/Library/LaunchAgents/io.github.rgolangh.agent-mission-control.plist",
	logPath: "/Users/test/Library/Logs/agent-mission-control.log", uid: 501)

private func up() -> DaemonState {
	DaemonState.table(
		status: 200, token: true, probe: InstallProbe(installed: true, unit: true, socket: true),
		context: context)
}

private func down(_ status: Int = 0, token: Bool = false) -> DaemonState {
	DaemonState.table(
		status: status, token: token,
		probe: InstallProbe(installed: true, unit: true, socket: false), context: context)
}

private func asked(
	_ id: String, _ status: WorkflowStatus, source: String, title: String,
	updated: String?
) -> Workflow {
	Workflow(
		id: id, adapter: "opencode", sourceID: source, status: status, title: title,
		updatedAt: updated)
}

func runDiagnosticsTests() {
	runSuite("Diagnostics list the workflows") {
		let workflows = [
			asked("a", .needsInput, source: "sess-1", title: "Fix the login bug",
				updated: "2026-11-17T11:58:00Z"),
			asked("b", .running, source: "sess-2", title: "Refactor the poller",
				updated: "2026-11-17T11:55:00Z"),
		]
		let text = Diagnostics.text(state: up(), workflows: workflows, now: now)
		expectEqual(
			text,
			"""
			daemon: up
			needs-you: 1 running: 1
			- [needs input] opencode sess-1 Fix the login bug (updated 2m)
			- [running] opencode sess-2 Refactor the poller (updated 5m)
			""")
	}

	runSuite("Diagnostics fall back to the source id") {
		let untitled = asked("a", .done, source: "sess-9", title: "", updated: nil)
		expectEqual(
			Diagnostics.text(state: up(), workflows: [untitled], now: now),
			"""
			daemon: up
			needs-you: 0 running: 0
			- [done] opencode sess-9 sess-9
			""", "no timestamp, no age")
	}

	runSuite("Diagnostics say when there is nothing") {
		expectEqual(
			Diagnostics.text(state: up(), workflows: [], now: now),
			"daemon: up\nneeds-you: 0 running: 0\nno workflows")
	}

	runSuite("Diagnostics explain a daemon that is down") {
		expectEqual(
			Diagnostics.text(state: down(), workflows: [], now: now),
			"daemon: not-running\nreason: daemon is not running",
			"the state, then why")
		expectEqual(
			Diagnostics.text(state: down(401, token: true), workflows: [], now: now),
			"daemon: unauthorized\nreason: daemon refused the token")

		// Workflows from the last good poll are not shown: they are not current.
		let stale = [asked("a", .needsInput, source: "s", title: "t", updated: nil)]
		let text = Diagnostics.text(state: down(), workflows: stale, now: now)
		expect(!text.contains("- [needs input]"), "no workflow lines while down")
	}
}
