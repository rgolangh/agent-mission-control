// DaemonStateTests.swift - the explanation the panel shows when the daemon
// does not answer, and the launchctl commands its actions run.

import Foundation

private let context = DaemonContext(
	url: "http://127.0.0.1:4200",
	tokenPath: "/tmp/rt/agent-mission-control/token",
	plistPath: "/Users/test/Library/LaunchAgents/io.github.rgolangh.agent-mission-control.plist",
	logPath: "/Users/test/Library/Logs/agent-mission-control.log",
	uid: 501)

private let nothing = InstallProbe(installed: false, unit: false, socket: false)
private let setup = InstallProbe(installed: true, unit: true, socket: true)

private func state(
	status: Int, token: Bool = false, probe: InstallProbe = nothing
) -> DaemonState {
	DaemonState.table(status: status, token: token, probe: probe, context: context)
}

func runDaemonStateTests() {
	runSuite("Daemon state while up") {
		let up = state(status: 200, token: true, probe: setup)
		expectEqual(up.state, .up)
		expectEqual(up.summary, "")
		expectEqual(up.hint, "")
		expect(up.action == nil, "no action needed")
	}

	runSuite("Daemon state when refused or broken") {
		let denied = state(status: 401, token: true, probe: setup)
		expectEqual(denied.state, .unauthorized)
		expectEqual(denied.action?.kind, "restart")
		expectEqual(
			denied.action?.argv,
			["launchctl", "kickstart", "-k", "gui/501/io.github.rgolangh.agent-mission-control"])
		expect(denied.hint.contains(context.tokenPath), "hint names the token path")
		expect(denied.hint.contains("launchctl kickstart -k gui/501/io.github.rgolangh.agent-mission-control"),
			"hint carries a pasteable restart")

		let broken = state(status: 500, token: true, probe: setup)
		expectEqual(broken.state, .error)
		expectEqual(broken.summary, "daemon returned 500")
		expect(broken.hint.contains(context.logPath), "hint names the log file")
		expectEqual(broken.action?.kind, "restart")

		let unreachable = state(status: 0, token: true, probe: setup)
		expectEqual(unreachable.state, .unreachable)
		expect(unreachable.summary.contains(context.url), "hint names the URL")
		expectEqual(unreachable.action?.kind, "restart")

		let noToken = state(status: 0, token: false, probe: InstallProbe(installed: true, unit: true, socket: true))
		expectEqual(noToken.state, .noToken)
		expect(noToken.hint.contains(context.tokenPath), "hint names the token path")
		expectEqual(noToken.action?.kind, "restart")
	}

	runSuite("Daemon state when not installed, set up or running") {
		let missing = state(status: 0)
		expectEqual(missing.state, .notInstalled)
		expectEqual(
			missing.action,
			.open(url: "https://github.com/rgolangh/agent-mission-control/releases"))
		expectEqual(missing.action?.label, "Open releases")

		let notSetUp = state(status: 0, probe: InstallProbe(installed: true, unit: false, socket: false))
		expectEqual(notSetUp.state, .notSetUp)
		expectEqual(notSetUp.action, .copy(text: "amc install --enable"))
		expectEqual(notSetUp.action?.label, "Copy command")

		let stopped = state(status: 0, probe: InstallProbe(installed: true, unit: true, socket: false))
		expectEqual(stopped.state, .notRunning)
		expectEqual(stopped.action?.label, "Start daemon")
		expectEqual(
			stopped.action?.argv,
			["launchctl", "bootstrap", "gui/501", context.plistPath], "bootstrap argv")

		// A socket left behind by an older run with no readable token is the
		// token problem, not a missing setup - the same order as model.js.
		let staleSocket = state(status: 0, probe: InstallProbe(installed: true, unit: false, socket: true))
		expectEqual(staleSocket.state, .noToken)
	}

	runSuite("Daemon state wording") {
		let states: [DaemonState] = [
			state(status: 200, token: true, probe: setup),
			state(status: 401, token: true, probe: setup),
			state(status: 500, token: true, probe: setup),
			state(status: 0, token: true, probe: setup),
			state(status: 0, probe: InstallProbe(installed: true, unit: true, socket: true)),
			state(status: 0),
			state(status: 0, probe: InstallProbe(installed: true, unit: false, socket: false)),
			state(status: 0, probe: InstallProbe(installed: true, unit: true, socket: false)),
		]
		for s in states {
			let hint = s.hint
			expect(!hint.contains("distro package"), "\(s.state.rawValue): no distro wording")
			expect(!hint.contains("systemctl"), "\(s.state.rawValue): no systemd command")
			expect(!hint.contains("~/"), "\(s.state.rawValue): no unexpanded tilde in a command")
		}
	}

	runSuite("Daemon actions") {
		let recorder = RecordingCommands()
		let runner = DaemonActionRunner(commands: recorder)

		let restart = DaemonAction.restart(
			argv: ["launchctl", "kickstart", "-k", "gui/501/io.github.rgolangh.agent-mission-control"])
		expectEqual(try? runner.run(restart).get(), .ran, "restart runs")
		expectEqual(recorder.calls, [restart.argv ?? []], "restart argv recorded once")

		let start = DaemonAction.start(
			argv: DaemonCommands.start(
				uid: 501, plistPath: "/Users/amit/Library/LaunchAgents/io.github.rgolangh.agent-mission-control.plist"))
		expectEqual(start.argv?.first, "launchctl", "start is launchctl, never a shell")
		expectEqual(start.argv?[1], "bootstrap", "start bootstraps the agent")
		expectEqual(try? runner.run(start).get(), .ran, "start runs")
		expectEqual(recorder.calls.count, 2, "start argv recorded once")
		expect(recorder.calls.allSatisfy { $0.first == "launchctl" }, "no shell in any argv")

		let copy = DaemonAction.copy(text: "amc install --enable")
		expectEqual(try? runner.run(copy).get(), .appEffect, "copy is the app's job")
		expectEqual(recorder.calls.count, 2, "copy runs no command")

		let open = DaemonAction.open(url: "https://example.com")
		expectEqual(try? runner.run(open).get(), .appEffect, "open is the app's job")
		expectEqual(open.argv == nil, true, "open has no argv")

		let failing = RecordingCommands(error: TestFailure.refused)
		let result = DaemonActionRunner(commands: failing).run(restart)
		if case .failure = result {
			expect(true, "failures surface")
		} else {
			expect(false, "expected a failure")
		}
	}
}

private enum TestFailure: Error, Equatable { case refused }

private final class RecordingCommands: CommandRunning {
	var calls: [[String]] = []
	private let error: Error?

	init(error: Error? = nil) { self.error = error }

	func run(_ argv: [String]) -> Result<Void, Error> {
		calls.append(argv)
		if let error { return .failure(error) }
		return .success(())
	}
}
