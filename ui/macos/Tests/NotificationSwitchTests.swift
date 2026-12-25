// NotificationSwitchTests.swift - the notifications switch's decision table.
//
// macOS only lets the user (in System Settings) turn an app's notifications
// off, so the switch can ask once and open the pane after that. These cases
// pin which tap does which, so the panel never offers a control that silently
// does nothing.

import Foundation

func runNotificationSwitchTests() {
	runSuite("Notifications switch shows the permission") {
		expect(NotificationSwitch.isOn(.authorized), "authorized: on")
		expect(!NotificationSwitch.isOn(.notDetermined), "not asked yet: off")
		expect(!NotificationSwitch.isOn(.denied), "denied: off")
		expect(!NotificationSwitch.isOn(.failed("no bundle")), "failed: off")
	}

	runSuite("Notifications switch asks before macOS has answered") {
		expectEqual(
			NotificationSwitch.action(turningOn: true, permission: .notDetermined), .request,
			"turning it on asks once")
		expectEqual(
			NotificationSwitch.action(turningOn: false, permission: .notDetermined), .none,
			"nothing to turn off yet")
	}

	runSuite("Notifications switch leaves changes to System Settings") {
		expectEqual(
			NotificationSwitch.action(turningOn: true, permission: .denied), .openSettings,
			"denied: the user has to change it in System Settings")
		expectEqual(
			NotificationSwitch.action(turningOn: true, permission: .failed("no bundle")),
			.openSettings, "a failed request: same route")
		expectEqual(
			NotificationSwitch.action(turningOn: false, permission: .authorized), .openSettings,
			"turning it off is System Settings' job, not the app's")
		expectEqual(
			NotificationSwitch.action(turningOn: false, permission: .denied), .openSettings,
			"already off, but the pane explains why")
		expectEqual(
			NotificationSwitch.action(turningOn: true, permission: .authorized), .none,
			"already on: nothing to do")
	}

	runSuite("Notifications switch explains itself") {
		expect(
			NotificationSwitch.hint(.notDetermined).lowercased().contains("ask") == true,
			"not determined: says it will ask")
		expect(
			NotificationSwitch.hint(.authorized).lowercased().contains("system settings") == true,
			"authorized: says off is in System Settings")
		expect(
			NotificationSwitch.hint(.denied).lowercased().contains("system settings") == true,
			"denied: says where to change it")
		expect(
			NotificationSwitch.hint(.failed("no bundle")).lowercased().contains("no bundle") == true,
			"failed: keeps the reason")
	}
}
