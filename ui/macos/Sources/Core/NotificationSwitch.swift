// NotificationSwitch.swift - the panel's notifications switch.
//
// macOS gives an app no way to turn its own notifications off: only System
// Settings can. So the switch is honest about what it can do - it asks for
// permission while macOS has not answered, and sends the user to the pane in
// every other case - and the decision table lives here, where test.sh can
// check it without touching the notification centre.

import Foundation

/// NotificationPermission is the app's view of macOS's notification
/// authorization, without dragging UserNotifications into Core.
enum NotificationPermission: Equatable {
	case notDetermined
	case authorized
	case denied
	/// failed carries what the request said (an unsigned or unpackaged app).
	case failed(String)
}

enum NotificationSwitch {
	/// Action is what moving the switch has to do.
	enum Action: Equatable {
		case none
		/// request is the one prompt macOS shows.
		case request
		/// openSettings is System Settings › Notifications.
		case openSettings
	}

	/// isOn is the switch's position: macOS has granted notifications.
	static func isOn(_ permission: NotificationPermission) -> Bool {
		permission == .authorized
	}

	/// action is what moving the switch to `turningOn` must ask for. Turning
	/// it off is System Settings' job, never the app's.
	static func action(turningOn: Bool, permission: NotificationPermission) -> Action {
		if turningOn {
			switch permission {
			case .notDetermined: return .request
			case .authorized: return .none
			case .denied, .failed: return .openSettings
			}
		}
		switch permission {
		case .notDetermined: return .none
		case .authorized, .denied, .failed: return .openSettings
		}
	}

	/// hint is the switch's tooltip: what a tap will do, in the state it is in.
	static func hint(_ permission: NotificationPermission) -> String {
		switch permission {
		case .notDetermined: return "Ask macOS for permission to notify you"
		case .authorized:
			return "MacOS notifications are on; turning this off opens System Settings"
		case .denied: return "Notifications are off in System Settings"
		case .failed(let reason): return "Notifications unavailable: \(reason)"
		}
	}
}
