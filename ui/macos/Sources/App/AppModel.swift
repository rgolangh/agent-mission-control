// AppModel.swift - the app's observable state and the daemon it talks to.
//
// Everything here is a thin adapter over Sources/Core: the poller does the
// talking and the decisions, WorkflowActions turns a tap into a request, and
// this class only mirrors their results into @Published properties and keeps
// the 2 s poll timer and the 15 s age ticker. Polling is synchronous on the
// main thread - the daemon is on loopback, and an answer is microseconds; a
// daemon that is not there refuses the connection immediately.

import AppKit
import Foundation
import SwiftUI

@MainActor
final class AppModel: ObservableObject {
	/// CardFeedback is one card's last action result. The panel shows it under
	/// the card it came from, never as an alert.
	struct CardFeedback: Equatable {
		let text: String
		let isError: Bool
	}

	@Published private(set) var workflows: [Workflow] = []
	@Published private(set) var daemonState = DaemonState(
		state: .up, summary: "", hint: "", action: nil)
	@Published private(set) var reachable = false
	@Published private(set) var loaded = false
	@Published var view: PanelView = .all
	/// feedback is the last action's message, per workflow id.
	@Published private(set) var feedback: [String: CardFeedback] = [:]
	/// busy holds the workflow ids with a request in flight.
	@Published private(set) var busy: Set<String> = []
	/// now drives the card ages; ticked every 15 s like the other two UIs.
	@Published private(set) var now = Date()

	/// notifications is what the menu says about the permission; only start()
	/// asks, so the diagnostics modes never touch UNUserNotificationCenter.
	@Published private(set) var notifications = Notifier.Authorization.notDetermined
	/// launchAtLogin and loginHint mirror Core's LoginItemController; they are
	/// stored so the panel does not reach for SMAppService while drawing.
	@Published private(set) var launchAtLogin = false
	@Published private(set) var loginHint: String?
	/// loginError is a failed toggle, shown until the next successful one.
	@Published private(set) var loginError: String?
	/// downFeedback and downBusy belong to the daemon-down card's one action.
	@Published private(set) var downFeedback: String?
	@Published private(set) var downBusy = false

	let environment: AppEnvironment
	private let poller: Poller
	private var timer: Timer?
	private var ageTimer: Timer?
	/// notifier stays nil until start(): --print-state and --render-panel must
	/// not touch the notification centre at all.
	private var notifier: Notifier?
	private var planner = NotificationPlanner()
	private let loginItem: LoginItemController
	private let commands = ProcessCommands()

	// WorkflowActions needs a refresh closure, which cannot capture self before
	// init finishes; lazy is the smallest way to break that cycle.
	private lazy var actions = WorkflowActions(client: environment.client) { [weak self] in
		self?.poll()
	}

	/// The default address honours --url and AMC_URL: a menu-bar app started by
	/// launchd or Finder keeps the shell session's AMC_URL, and a diagnostic
	/// run passes --url. Both fall back to the daemon's default port.
	/// notifications is a rendering seam: the panel drivers show the denied and
	/// failed states a machine only reaches interactively (changing the user's
	/// Notification Center settings to check a caption is not an option). The
	/// app itself never passes it.
	init(
		baseURL: URL = LaunchOptions.parse(
			Array(CommandLine.arguments.dropFirst()),
			environment: ProcessInfo.processInfo.environment
		).baseURL,
		source: WorkflowSource? = nil,
		notifications: Notifier.Authorization? = nil
	) {
		let environment = AppEnvironment.live(baseURL: baseURL)
		self.environment = environment
		self.poller = environment.makePoller(source: source)
		// Bundle.main is this app's bundle; Core then decides whether that
		// location may own a login item.
		self.loginItem = LoginItemController(
			service: LoginItemAdapter(),
			bundlePath: Bundle.main.bundlePath,
			home: environment.home)
		if let notifications {
			self.notifications = notifications
		}
	}

	// MARK: - What the views read

	var summary: String { Model.summary(workflows) }
	var viewCounts: ViewCounts { Model.viewCounts(workflows) }
	var glyph: StatusGlyph.Presentation {
		StatusGlyph.presentation(workflows: workflows, reachable: reachable)
	}

	/// visible is the list for the selected view, in urgency order.
	var visible: [Workflow] {
		Model.filter(workflows, view.view)
	}

	// MARK: - Polling

	func start() {
		guard timer == nil else { return }
		let notifier = Notifier()
		self.notifier = notifier
		notifier.request { [weak self] authorization in
			// Notifier answers on the main queue; assumeIsolated is the promise.
			MainActor.assumeIsolated { self?.notifications = authorization }
		}
		refreshLoginItem()
		poll()
		// The timers fire on the main run loop, so assumeIsolated is a promise
		// the run loop already keeps - it is only needed to reach @MainActor.
		// .common keeps polling while the menu is open: the default mode stops
		// timers during menu tracking.
		let timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
			MainActor.assumeIsolated { self?.poll() }
		}
		let ageTimer = Timer.scheduledTimer(withTimeInterval: 15, repeats: true) { [weak self] _ in
			MainActor.assumeIsolated { self?.now = Date() }
		}
		RunLoop.main.add(timer, forMode: .common)
		RunLoop.main.add(ageTimer, forMode: .common)
		self.timer = timer
		self.ageTimer = ageTimer
	}

	/// poll fetches off the main thread and applies the result on it: the
	/// transport is synchronous by design (the headless modes and the tests
	/// share it), and a hung daemon must not beachball the app while a
	/// request is parked on it.
	func poll() {
		poller.refreshAsync(onMain: applyPoll)
	}

	private func applyPoll() {
		workflows = poller.workflows
		daemonState = poller.daemonState
		reachable = poller.reachable
		loaded = poller.loaded
		view = Model.defaultView(workflows, current: view)
		notifyNews()
	}

	/// notifyNews turns this poll's transitions into banners. Core's planner
	/// keeps the state (silent first poll, one per change); the notifier keeps
	/// the delivered identifiers.
	private func notifyNews() {
		guard let notifier else { return }
		for message in planner.plan(workflows, now: Date()) {
			notifier.post(message)
		}
	}

	func select(_ view: PanelView) {
		self.view = view
	}

	// MARK: - Actions

	func answer(_ workflow: Workflow, askID: String, choice: String) {
		perform(workflow) { [weak self] in
			// AppModel is alive whenever a card can call this, but the
			// outcome type has no failure case for "no model": the daemon
			// path simply reports failed.
			self?.actions.answer(workflow, askID: askID, choice: choice)
				?? WorkflowActions.Outcome(ok: false, message: "failed")
		}
	}

	func answerMulti(_ workflow: Workflow, askID: String, picks: [String]) {
		guard !picks.isEmpty else { return }
		perform(workflow) { [weak self] in
			self?.actions.answerMulti(workflow, askID: askID, picks: picks)
				?? WorkflowActions.Outcome(ok: false, message: "failed")
		}
	}

	func send(_ workflow: Workflow, text: String) {
		let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
		guard !trimmed.isEmpty else { return }
		if itermSend(workflow, text: trimmed) { return }
		perform(workflow) { [weak self] in
			self?.actions.send(workflow, text: trimmed)
				?? WorkflowActions.Outcome(ok: false, message: "failed")
		}
	}

	/// focus brings the agent's terminal forward. A pid that has exited since
	/// the poll is the common case, so it is feedback, not an error path;
	/// an agent under a background host has no window at all, which is also
	/// a normal condition, not an error.
	func focus(_ workflow: Workflow) {
		let activated: Bool
		switch TerminalFocus.target(pids: workflow.pids, lookup: TerminalFocus.running) {
		case .activate(let pid):
			activated = TerminalFocus.activate(pid: pid)
		case .none:
			activated = false
		}
		if let why = TerminalFocus.explain(
			pids: workflow.pids, lookup: TerminalFocus.running, activationFailed: !activated)
		{
			feedback[workflow.id] = CardFeedback(
				text: why, isError: why == "that terminal is gone")
		}
	}

	/// beginAction/endAction mark a card busy around an out-of-band action
	/// (the iTerm2 send), keeping @Published mutations inside AppModel.
	func beginAction(_ id: String) { busy.insert(id) }
	func endAction(_ id: String, _ failure: String?) {
		busy.remove(id)
		feedback[id] = failure.map { CardFeedback(text: $0, isError: true) }
	}

	/// perform runs one action with the card marked busy, then keeps whatever
	/// the daemon said. WorkflowActions polls on its own, so the list is fresh
	/// by the time the message lands. The action runs off the main thread for
	/// the same reason poll fetches off it.
	private func perform(_ workflow: Workflow, _ action: @escaping () -> WorkflowActions.Outcome) {
		let id = workflow.id
		beginAction(id)
		actionQueue.async { [weak self] in
			let outcome = action()
			DispatchQueue.main.async {
				self?.endAction(id, outcome.ok ? nil : outcome.message.isEmpty ? "failed" : outcome.message)
			}
		}
	}

	private let actionQueue = DispatchQueue(label: "amc.actions", qos: .userInitiated)

	// MARK: - Daemon down

	/// runDaemonAction runs the down card's one action: launchctl through
	/// ProcessCommands, or the app's own pasteboard/workspace effect.
	func runDaemonAction(_ action: DaemonAction) {
		switch action {
		case .copy(let text):
			NSPasteboard.general.clearContents()
			NSPasteboard.general.setString(text, forType: .string)
			downFeedback = "copied"
			return
		case .open(let url):
			if let url = URL(string: url) { NSWorkspace.shared.open(url) }
			return
		case .start, .restart:
			break
		}
		downBusy = true
		downFeedback = nil
		let result = DaemonActionRunner(commands: commands).run(action)
		downBusy = false
		switch result {
		case .success:
			downFeedback = "ran; the panel re-checks in a moment."
			schedulePoll(after: 1.5)
		case .failure(let error):
			downFeedback = error.localizedDescription
		}
	}

	/// schedulePoll re-polls once, so a started daemon turns the card back into
	/// the list without the user reopening the menu.
	private func schedulePoll(after delay: TimeInterval) {
		let timer = Timer.scheduledTimer(withTimeInterval: delay, repeats: false) { [weak self] _ in
			MainActor.assumeIsolated { self?.poll() }
		}
		RunLoop.main.add(timer, forMode: .common)
	}

	// MARK: - Launch at login

	/// refreshLoginItem mirrors Core's controller into published state.
	func refreshLoginItem() {
		launchAtLogin = loginItem.isEnabled
		loginHint = loginItem.hint
	}

	/// canRegisterLoginItem is Core's bundle-location policy: a copy outside
	/// ~/Applications and /Applications cannot own a login item.
	var canRegisterLoginItem: Bool { loginItem.canRegister }

	var loginNote: String? { loginError ?? loginHint }

	var loginNeedsApproval: Bool { loginItem.canRegister && loginItem.status == .requiresApproval }

	func setLaunchAtLogin(_ enabled: Bool) {
		loginError = loginItem.toggle(enabled)
		refreshLoginItem()
	}

	func openLoginItemSettings() { LoginItemAdapter.openSettings() }

	// MARK: - Notifications

	/// notificationNote is the menu's line about notifications: nil while they
	/// are on, or until the first request has answered.
	var notificationNote: String? {
		switch notifications {
		case .notDetermined, .authorized: return nil
		case .denied: return "Notifications are off."
		case .failed(let reason): return "Notifications unavailable: \(reason)"
		}
	}

	var notificationsNeedSettings: Bool {
		switch notifications {
		case .denied, .failed: return true
		case .notDetermined, .authorized: return false
		}
	}

	/// requestNotifications asks again: macOS prompts once, so this is for the
	/// notDetermined state after a prompt was dismissed.
	func requestNotifications() {
		guard let notifier else { return }
		notifier.request { [weak self] authorization in
			MainActor.assumeIsolated { self?.notifications = authorization }
		}
	}

	func openNotificationSettings() {
		guard
			let url = URL(
				string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension")
		else { return }
		NSWorkspace.shared.open(url)
	}
}
