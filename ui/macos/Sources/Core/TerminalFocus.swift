// TerminalFocus.swift - bringing the agent's terminal forward.
//
// Mirrors ui/gnome/extension.js (_focus) and ui/omarchy/Widget.qml
// (focusTerminal): a workflow's `pids` runs nearest-first (agent, shell,
// terminal), and the nearest entry that owns a real app is where the user can
// type. On GNOME the check is "owns a window"; on macOS it is the activation
// policy - helper processes are .accessory and have no window of their own.
//
// This is the one Core file that imports AppKit: the process table and the
// activation call are the platform's, and everything above hands in a lookup
// so the tests never touch a real process.

import AppKit
import Foundation

enum TerminalFocus {
	/// Target is what the card's jump button should do.
	enum Target: Equatable {
		case activate(pid: Int)
		case none

		var pid: Int? {
			switch self {
			case .activate(let pid): return pid
			case .none: return nil
			}
		}
	}

	/// App is what the panel needs to know about one process.
	struct App: Equatable {
		let pid: Int
		let name: String
		/// regular is true for an app with a Dock icon and windows: a terminal,
		/// an editor. Helpers, agents and background services are not.
		let regular: Bool
	}

	/// target walks the chain nearest-first and returns the first app the user
	/// could actually type in. The panel's own pid is skipped: bringing itself
	/// forward would hide whatever it was covering.
	static func target(
		pids: [Int], lookup: (Int) -> App?, ownPID: Int = currentPID
	) -> Target {
		for pid in pids {
			guard pid != ownPID else { continue }
			guard let app = lookup(pid), app.regular else { continue }
			return .activate(pid: pid)
		}
		return .none
	}

	/// activate brings an app forward. A pid that has exited since the poll is
	/// the common case, not an error: the card just says so.
	static func activate(pid: Int) -> Bool {
		guard let app = NSRunningApplication(processIdentifier: pid_t(pid)) else {
			return false
		}
		// Without yielding, a status-bar app may keep the activation and the
		// terminal only flashes its menu bar (macOS 14+).
		if #available(macOS 14.0, *) {
			NSApp?.yieldActivation(to: app)
		}
		return app.activate(options: [.activateAllWindows])
	}


	/// explain is the feedback for a focus attempt that did not land, nil
	/// when the terminal came forward. It distinguishes three cases the old
	/// single string conflated: no chain at all, a chain that only contains
	/// helper processes (the agent runs under a background host such as
	/// Orca's terminal daemon — there is no window anywhere), and a target
	/// that was alive at poll time but failed to activate. Foundation-only:
	/// the lookup is injected so the tests never touch a real process table.
	static func explain(
		pids: [Int], lookup: (Int) -> App?, ownPID: Int = currentPID,
		activationFailed: Bool
	) -> String? {
		guard !pids.isEmpty else { return "no terminal to focus" }
		guard case .none = target(pids: pids, lookup: lookup, ownPID: ownPID) else {
			return activationFailed ? "that terminal is gone" : nil
		}
		return "agent runs in a background host — no terminal window to focus"
	}

	/// currentPID is the app's own process, the one a chain must never select.
	static var currentPID: Int { Int(ProcessInfo.processInfo.processIdentifier) }

	/// running app is the real lookup: NSRunningApplication carries the
	/// activation policy, and a name for the card's tooltip.
	static func running(pid: Int) -> App? {
		guard let app = NSRunningApplication(processIdentifier: pid_t(pid)) else {
			return nil
		}
		return App(
			pid: pid,
			name: app.localizedName ?? "",
			regular: app.activationPolicy == .regular)
	}
}
