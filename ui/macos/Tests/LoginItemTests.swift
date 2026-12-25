// LoginItemTests.swift - the launch-at-login toggle's decisions.
//
// SMAppService itself is an App-side adapter; everything the menu decides -
// whether the toggle is offered, what the hint says, and what a failed
// register() tells the user - is Core logic and is tested here against a fake.

import Foundation

func runLoginItemTests() {
	runSuite("Login item: toggle") {
		let service = FakeLoginService(status: .disabled)
		let item = LoginItemController(
			service: service, bundlePath: "/Users/amit/Applications/Agent Mission Control.app",
			home: "/Users/amit")
		expect(item.canRegister, "a bundle in ~/Applications may register")
		expect(!item.isEnabled, "starts disabled")

		expectEqual(item.toggle(true), nil, "enabling succeeds")
		expectEqual(service.calls, ["register"], "register ran once")
		expect(item.isEnabled, "enabled after registering")

		expectEqual(item.toggle(false), nil, "disabling succeeds")
		expectEqual(service.calls, ["register", "unregister"], "unregister ran")
		expect(!item.isEnabled, "disabled after unregistering")
	}

	runSuite("Login item: failures and approval") {
		let refused = FakeLoginService(status: .disabled, error: LoginRefused())
		let item = LoginItemController(
			service: refused, bundlePath: "/Applications/Agent Mission Control.app", home: "/Users/amit")
		expectEqual(item.toggle(true), "operation not permitted", "a failed register surfaces its message")
		expect(!item.isEnabled, "a failed register leaves it off")

		let approval = FakeLoginService(status: .requiresApproval)
		let waiting = LoginItemController(
			service: approval, bundlePath: "/Applications/Agent Mission Control.app", home: "/Users/amit")
		let hint = waiting.hint ?? ""
		expect(hint.contains("System Settings"), "approval hint points at System Settings")
		expect(hint.contains("Login Items"), "approval hint names Login Items")
		expect(!waiting.isEnabled, "a pending approval is not on yet")
	}

	runSuite("Login item: where the bundle lives") {
		let devService = FakeLoginService(status: .disabled)
		let dev = LoginItemController(
			service: devService,
			bundlePath: "/Users/amit/code/side-projects/agent-mission-control/ui/macos/build/Agent Mission Control.app",
			home: "/Users/amit")
		expect(!dev.canRegister, "a build-directory copy may not register")
		let hint = dev.hint ?? ""
		expect(hint.contains("~/Applications"), "the hint says where to move the app")
		expect(hint.contains("/Applications"), "the hint mentions the system folder too")

		expectEqual(dev.toggle(true), hint, "toggling a dev build only explains itself")
		expectEqual(devService.calls.count, 0, "no SMAppService call for a dev build")

		expect(
			LoginItemController(
				service: FakeLoginService(status: .disabled),
				bundlePath: "/Applications-evil/Agent Mission Control.app", home: "/Users/amit"
			).canRegister == false, "a look-alike prefix is not /Applications")
		expect(
			LoginItemController(
				service: FakeLoginService(status: .disabled),
				bundlePath: "/Users/amit/Applications-old/Agent Mission Control.app", home: "/Users/amit"
			).canRegister == false, "a look-alike prefix is not ~/Applications")
		expect(
			LoginItemController(
				service: FakeLoginService(status: .disabled),
				bundlePath: "/Applications/Agent Mission Control.app", home: "/Users/amit"
			).canRegister, "/Applications is allowed")
	}

	runSuite("Login item: unavailable status") {
		let gone = LoginItemController(
			service: FakeLoginService(status: .unavailable("the app bundle was not found")),
			bundlePath: "/Applications/Agent Mission Control.app", home: "/Users/amit")
		expect(!gone.isEnabled, "unavailable is not enabled")
		expect((gone.hint ?? "").contains("not found"), "the hint carries the reason")
	}
}

private struct LoginRefused: Error, LocalizedError {
	var errorDescription: String? { "operation not permitted" }
}

final class FakeLoginService: LoginService {
	private(set) var calls: [String] = []
	var status: LoginItemStatus
	private let error: Error?

	init(status: LoginItemStatus, error: Error? = nil) {
		self.status = status
		self.error = error
	}

	func register() throws {
		calls.append("register")
		if let error { throw error }
		status = .enabled
	}

	func unregister() throws {
		calls.append("unregister")
		if let error { throw error }
		status = .disabled
	}
}
