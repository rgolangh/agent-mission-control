// Poller.swift - the poll loop behind the panel.
//
// Mirrors ui/omarchy/Api.qml: one request at a time (a poll that arrives while
// one is in flight is dropped, not queued). What is new since the last poll is
// Core's NotificationPlanner's job, not the poller's: this type only holds the
// latest answer and the daemon state that explains a failed one.

import Foundation

final class Poller {
	let source: WorkflowSource
	let context: DaemonContext
	let probe: () -> InstallProbe

	private(set) var workflows: [Workflow] = []
	private(set) var reachable = false
	/// loaded is true once a poll has finished at all, successful or not.
	private(set) var loaded = false
	/// error is the one-line explanation shown with the list; "" while the
	/// daemon answers.
	private(set) var error = ""
	private(set) var daemonState = DaemonState(
		state: .up, summary: "", hint: "", action: nil)
	private(set) var tokenPresent = false

	private var inFlight = false

	init(source: WorkflowSource, context: DaemonContext, probe: @escaping () -> InstallProbe) {
		self.source = source
		self.context = context
		self.probe = probe
	}

	func refresh() {
		guard !inFlight else { return }
		inFlight = true
		defer { inFlight = false }
		apply(source.workflows())
	}

	/// refreshAsync is refresh off the caller's thread. The panel calls it
	/// from a main-run-loop timer: a daemon that accepts but never answers
	/// would hold the main thread for the transport's full timeout and
	/// beachball the app, menu open or not. The completion runs on main.
	func refreshAsync(onMain completion: @escaping () -> Void) {
		guard !inFlight else { return }
		inFlight = true
		workQueue.async { [weak self] in
			guard let self else { return }
			self.apply(self.source.workflows())
			self.inFlight = false
			DispatchQueue.main.async(execute: completion)
		}
	}

	private let workQueue = DispatchQueue(label: "amc.poller", qos: .userInitiated)

	private func apply(_ result: WorkflowsResult) {
		loaded = true
		tokenPresent = result.tokenPresent

		guard result.status == 200, let workflows = result.workflows else {
			reachable = false
			daemonState = DaemonState.table(
				status: result.status, token: result.tokenPresent,
				probe: needsDiskProbe(result) ? probe() : .unknown, context: context)
			error = daemonState.summary
			return
		}

		self.workflows = Model.sortByUrgency(workflows)
		reachable = true
		error = ""
		daemonState = DaemonState.table(
			status: result.status, token: result.tokenPresent, probe: .unknown, context: context)
	}

	/// needsDiskProbe is true only when the explanation depends on the disk:
	/// no token and no answer. Every other case is explained by the status.
	private func needsDiskProbe(_ result: WorkflowsResult) -> Bool {
		result.status == 0 && !result.tokenPresent
	}
}

extension InstallProbe {
	/// unknown is for the states that are explained without touching the disk.
	/// DaemonState.table only reads it when nothing answered and there is no
	/// token, which is the one case that passes a real probe.
	static let unknown = InstallProbe(installed: false, unit: false, socket: false)
}
