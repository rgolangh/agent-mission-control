// AppModel+Notifications.swift - the panel's notifications switch.
//
// Core's NotificationSwitch owns the decision table; this binds it to the
// app's one Notifier. It lives in its own file to keep AppModel under the
// project's 300-line limit.

import AppKit

extension AppModel {
	var notificationsOn: Bool { NotificationSwitch.isOn(notifications) }
	var notificationsHint: String { NotificationSwitch.hint(notifications) }

	/// setNotifications moves the switch. macOS only lets the user disable an
	/// app's notifications in System Settings, so "off" opens the pane and the
	/// switch flips back on the next permission read.
	func setNotifications(_ on: Bool) {
		switch NotificationSwitch.action(turningOn: on, permission: notifications) {
		case .none: return
		case .request: requestNotifications()
		case .openSettings: openNotificationSettings()
		}
	}
}
