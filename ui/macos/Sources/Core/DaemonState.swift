// DaemonState.swift - why the daemon does not answer, as the panel explains it.
//
// The case table mirrors ui/omarchy/Api.qml (daemonState) and model.js with
// macOS wording: the daemon is a LaunchAgent, not a systemd unit, so the
// commands and the log path are launchd's.

import Foundation

/// DaemonContext is the machine-specific text every hint needs: the address
/// the app talks to, the token it reads and the launchd job it names.
struct DaemonContext: Equatable {
	let url: String
	let tokenPath: String
	let plistPath: String
	let logPath: String
	let uid: Int
}

struct DaemonState: Equatable {
	enum State: String {
		case up
		case unauthorized
		case error
		case unreachable
		case noToken = "no-token"
		case notInstalled = "not-installed"
		case notSetUp = "not-set-up"
		case notRunning = "not-running"
	}

	let state: State
	/// summary is the panel's headline.
	let summary: String
	/// hint is the explanation under it: what to look at, what to run.
	let hint: String
	let action: DaemonAction?

	/// table maps what the app observed - the HTTP status (0 when no request
	/// was made), whether a token was read, and the disk probe - to the
	/// explanation to show.
	static func table(
		status: Int, token: Bool, probe: InstallProbe, context: DaemonContext
	) -> DaemonState {
		let restart = DaemonAction.restart(argv: DaemonCommands.restart(uid: context.uid))
		let restartCommand = restart.argv?.joined(separator: " ") ?? ""
		let logs = "Logs: \(context.logPath)"

		switch true {
		case status == 200:
			return DaemonState(state: .up, summary: "", hint: "", action: nil)
		case status == 401:
			return DaemonState(
				state: .unauthorized,
				summary: "daemon refused the token",
				hint: "The token in \(context.tokenPath) doesn't match the daemon at \(context.url). "
					+ "Every start writes a fresh one:\n\(restartCommand)",
				action: restart)
		case status != 0:
			return DaemonState(
				state: .error, summary: "daemon returned \(status)",
				hint: logs, action: restart)
		// A daemon started (it wrote the token) but nothing answers on TCP.
		case token:
			return DaemonState(
				state: .unreachable,
				summary: "daemon not answering at \(context.url)",
				hint: "It may have crashed, or listen elsewhere (serve -listen).\n"
					+ "\(restartCommand)\n\(logs)",
				action: restart)
		case probe.socket:
			return DaemonState(
				state: .noToken,
				summary: "can't read the daemon's token",
				hint: "Expected \(context.tokenPath) (rewritten on every start, readable only by you). "
					+ "A restart writes it:\n\(restartCommand)",
				action: restart)
		case !probe.installed && !probe.unit:
			return DaemonState(
				state: .notInstalled,
				summary: "amc is not installed",
				hint: "Install a release from\n\(Launchd.releases)\nthen run: amc install --enable",
				action: .open(url: Launchd.releases))
		case !probe.unit:
			return DaemonState(
				state: .notSetUp,
				summary: "amc is installed but not set up",
				hint: "Run: amc install --enable\n(installs the login item and starts the daemon)",
				action: .copy(text: "amc install --enable"))
		default:
			let start = DaemonCommands.start(uid: context.uid, plistPath: context.plistPath)
			return DaemonState(
				state: .notRunning,
				summary: "daemon is not running",
				hint: "Start it: \(start.joined(separator: " "))\n\(logs)",
				action: .start(argv: start))
		}
	}
}
