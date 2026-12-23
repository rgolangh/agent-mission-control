// DaemonActions.swift - what the panel can do about a daemon that is not up.
//
// The launchctl command lines are built here, as argv arrays, so the app
// adapter can run them through Process without a shell: nothing is word-split
// or interpreted, whatever the home directory is called.

import Foundation

enum DaemonCommands {
	/// restart runs the job again; launchd writes a fresh token on every start.
	static func restart(uid: Int) -> [String] {
		["launchctl", "kickstart", "-k", "\(Launchd.domain(uid: uid))/\(Launchd.label)"]
	}

	/// start loads the LaunchAgent the way `amc install` does.
	static func start(uid: Int, plistPath: String) -> [String] {
		["launchctl", "bootstrap", Launchd.domain(uid: uid), plistPath]
	}
}

/// DaemonAction is one button on the panel's daemon-down card.
enum DaemonAction: Equatable {
	case start(argv: [String])
	case restart(argv: [String])
	/// copy puts a command on the clipboard for the user to paste in a terminal.
	case copy(text: String)
	/// open shows a URL in the browser.
	case open(url: String)

	var label: String {
		switch self {
		case .start: return "Start daemon"
		case .restart: return "Restart daemon"
		case .copy: return "Copy command"
		case .open: return "Open releases"
		}
	}

	/// kind names the effect, as the other UIs do: start/restart/copy/open.
	var kind: String {
		switch self {
		case .start: return "start"
		case .restart: return "restart"
		case .copy: return "copy"
		case .open: return "open"
		}
	}

	/// argv is the command to run, nil for the actions the app performs itself.
	var argv: [String]? {
		switch self {
		case .start(let argv), .restart(let argv): return argv
		case .copy, .open: return nil
		}
	}
}

/// CommandRunning runs one fixed argv. The app's adapter uses Process; tests
/// record what would have run.
protocol CommandRunning {
	func run(_ argv: [String]) -> Result<Void, Error>
}

struct DaemonActionRunner {
	/// Outcome tells the app whether it still owes an effect: copy and open
	/// need the pasteboard and NSWorkspace, which only the app has.
	enum Outcome: Equatable {
		case ran
		case appEffect
	}

	let commands: CommandRunning

	func run(_ action: DaemonAction) -> Result<Outcome, Error> {
		guard let argv = action.argv else { return .success(.appEffect) }
		return commands.run(argv).map { .ran }
	}
}
