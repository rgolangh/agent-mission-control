// LoginItemController.swift - the launch-at-login toggle's decisions.
//
// SMAppService itself is the App's adapter (Sources/App/LoginItemAdapter.swift):
// Core cannot import ServiceManagement without dragging a UI framework into
// every test. What stays here is the policy - when the toggle is offered, what
// the menu explains, and what a failed register() tells the user - so it can be
// tested against a fake. The bundle-path rule keeps a build-directory copy from
// registering a login item that would point at a deleted build.

import Foundation

/// LoginItemStatus is SMAppService's status, without the framework.
enum LoginItemStatus: Equatable {
	case enabled
	case disabled
	/// Registered, but macOS wants the user to approve it in System Settings.
	case requiresApproval
	/// SMAppService cannot manage this app (no bundle, unknown state).
	case unavailable(String)
}

protocol LoginService {
	var status: LoginItemStatus { get }
	func register() throws
	func unregister() throws
}

struct LoginItemController {
	let service: LoginService
	let bundlePath: String
	let home: String

	var status: LoginItemStatus { service.status }
	var isEnabled: Bool { status == .enabled }

	/// canRegister is false for a copy outside the Applications folders: the
	/// login item would be removed along with the build directory.
	var canRegister: Bool { Self.allowed(bundlePath: bundlePath, home: home) }

	/// hint explains why the toggle is unusable or what it is waiting for;
	/// nil when the toggle speaks for itself.
	var hint: String? {
		guard canRegister else {
			return "Move Agent Mission Control.app to ~/Applications (or /Applications) "
				+ "to use launch at login."
		}
		switch status {
		case .requiresApproval:
			return "Approve Agent Mission Control in System Settings › General › Login Items "
				+ "to start it at login."
		case .unavailable(let reason):
			return "Launch at login unavailable: \(reason)"
		case .enabled, .disabled:
			return nil
		}
	}

	/// toggle turns the login item on or off. The return value is the failure
	/// to show under the toggle; nil means it worked.
	func toggle(_ enabled: Bool) -> String? {
		guard canRegister else { return hint }
		do {
			if enabled {
				try service.register()
			} else {
				try service.unregister()
			}
			return nil
		} catch {
			if let text = (error as? LocalizedError)?.errorDescription, !text.isEmpty {
				return text
			}
			return error.localizedDescription
		}
	}

	/// allowed reports whether the bundle sits directly in one of the
	/// Applications folders - not a look-alike with the same prefix.
	static func allowed(bundlePath: String, home: String) -> Bool {
		let trimmed = home.hasSuffix("/") ? String(home.dropLast()) : home
		return bundlePath.hasPrefix("/Applications/")
			|| bundlePath.hasPrefix(trimmed + "/Applications/")
	}
}
