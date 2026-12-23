// LoginItemAdapter.swift - ServiceManagement's side of launch at login.
//
// Core's LoginItemController owns the policy (when the toggle is offered, what
// the hint says, what a failure means); this adapter only translates. macOS 13
// is the floor, so `SMAppService.mainApp` is always available and no launchd
// plist of our own is written.

import Foundation
import ServiceManagement

struct LoginItemAdapter: LoginService {
	var status: LoginItemStatus {
		switch SMAppService.mainApp.status {
		case .enabled: return .enabled
		case .notRegistered: return .disabled
		case .requiresApproval: return .requiresApproval
		case .notFound: return .unavailable("macOS cannot find this app's bundle")
		@unknown default: return .unavailable("macOS returned an unknown login item state")
		}
	}

	func register() throws { try SMAppService.mainApp.register() }

	func unregister() throws { try SMAppService.mainApp.unregister() }

	/// openSettings shows the Login Items pane, where a pending approval is
	/// granted (macOS does not raise a prompt of its own for ad-hoc apps).
	static func openSettings() {
		SMAppService.openSystemSettingsLoginItems()
	}
}
