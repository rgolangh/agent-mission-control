// Notifier.swift - the app's one door to UNUserNotificationCenter.
//
// What a notification says is Core's NotificationText; this file only asks for
// permission, reports what macOS answers, and posts. An ad-hoc-signed app can
// be refused (the request throws), so the error is kept as text for the menu
// instead of being swallowed. Duplicate identifiers are dropped here as well as
// by Core's planner: a post is cheap, but a repeated banner is not.

import Foundation
// UserNotifications is not annotated for concurrency: its completion handlers
// are not @Sendable, which the compiler flags without this.
@preconcurrency import UserNotifications

@MainActor
final class Notifier {
	/// authorization is Core's NotificationPermission: the state the menu
	/// explains and the switch acts on.
	typealias Authorization = NotificationPermission

	private let center = UNUserNotificationCenter.current()
	private let banner = BannerDelegate()

	init() {
		// Without a delegate macOS drops banners for an app that is frontmost;
		// the menu bar item is usually not, but the panel can be open.
		center.delegate = banner
	}

	/// request asks once, then reports the resulting state.
	func request(_ done: @escaping (Authorization) -> Void) {
		center.requestAuthorization(options: [.alert, .sound]) { [center] _, error in
			if let error {
				DispatchQueue.main.async { done(.failed(error.localizedDescription)) }
				return
			}
			center.getNotificationSettings { settings in
				DispatchQueue.main.async { done(Self.authorization(settings.authorizationStatus)) }
			}
		}
	}

	/// refresh reports the current state without asking again.
	func refresh(_ done: @escaping (Authorization) -> Void) {
		center.getNotificationSettings { settings in
			DispatchQueue.main.async { done(Self.authorization(settings.authorizationStatus)) }
		}
	}

	/// post delivers one notification. Core's planner already emits each
	/// transition once; remembering identifiers here instead dropped a second
	/// stuck (or failed) transition that reused the first one's signature.
	func post(_ message: NotificationMessage) {
		let content = UNMutableNotificationContent()
		content.title = message.title
		content.body = message.body
		content.sound = .default
		center.add(UNNotificationRequest(
			identifier: message.identifier, content: content, trigger: nil))
	}

	private static func authorization(_ status: UNAuthorizationStatus) -> Authorization {
		switch status {
		case .authorized, .provisional, .ephemeral: return .authorized
		case .denied: return .denied
		case .notDetermined: return .notDetermined
		@unknown default: return .notDetermined
		}
	}
}

/// BannerDelegate makes a notification visible even while the panel is open.
private final class BannerDelegate: NSObject, UNUserNotificationCenterDelegate {
	func userNotificationCenter(
		_ center: UNUserNotificationCenter,
		willPresent notification: UNNotification
	) async -> UNNotificationPresentationOptions {
		[.banner, .sound]
	}
}
