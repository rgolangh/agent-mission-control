// PollerTests.swift - the poll loop: in-flight guarding, sorting, and the
// daemon state a failed poll exposes. What is new since the last poll is
// NotificationPlanner's job and is tested in NotificationTextTests.swift.

import Foundation

private let pollerContext = DaemonContext(
	url: "http://127.0.0.1:4200",
	tokenPath: "/tmp/rt/agent-mission-control/token",
	plistPath: "/Users/test/Library/LaunchAgents/io.github.rgolangh.agent-mission-control.plist",
	logPath: "/Users/test/Library/Logs/agent-mission-control.log",
	uid: 501)

private let nothingOnDisk = InstallProbe(installed: false, unit: false, socket: false)

private func wf(
	_ id: String, _ status: WorkflowStatus, stale: Bool = false, pending: [Ask] = []
) -> Workflow {
	Workflow(
		id: id, status: status, pending: pending,
		stale: stale, updatedAt: "2026-11-17T10:00:00Z")
}

private func ok(_ workflows: [Workflow]) -> WorkflowsResult {
	WorkflowsResult(status: 200, workflows: workflows, tokenPresent: true)
}

final class FakeSource: WorkflowSource {
	var queued: [WorkflowsResult] = []
	var onCall: (() -> Void)?
	private(set) var calls = 0

	func push(_ result: WorkflowsResult) { queued.append(result) }

	func workflows() -> WorkflowsResult {
		calls += 1
		onCall?()
		return queued.isEmpty ? WorkflowsResult(status: 0, workflows: nil, tokenPresent: false) : queued.removeFirst()
	}
}

private func makePoller(
	_ source: FakeSource, probe: @escaping () -> InstallProbe = { nothingOnDisk }
) -> Poller {
	Poller(source: source, context: pollerContext, probe: probe)
}

func runPollerTests() {
	runSuite("Poller keeps workflows sorted") {
		let source = FakeSource()
		let poller = makePoller(source)
		source.push(ok([wf("done", .done), wf("waiting", .needsInput), wf("running", .running)]))
		poller.refresh()
		expectEqual(poller.workflows.map(\.id), ["waiting", "running", "done"])
		expectEqual(poller.reachable, true)
		expectEqual(poller.loaded, true)
		expectEqual(poller.error, "")
	}

	runSuite("Poller drops a refresh while one is in flight") {
		let source = FakeSource()
		let poller = makePoller(source)
		source.push(ok([wf("a", .running)]))
		source.onCall = { poller.refresh() }
		poller.refresh()
		expectEqual(source.calls, 1, "the nested refresh is dropped")
	}

	runSuite("Poller explains a failed poll") {
		let source = FakeSource()
		let poller = makePoller(source)

		source.push(WorkflowsResult(status: 401, workflows: nil, tokenPresent: true))
		poller.refresh()
		expectEqual(poller.daemonState.state, .unauthorized)
		expectEqual(poller.tokenPresent, true)
		expectEqual(poller.reachable, false)
		expectEqual(poller.loaded, true)
		expectEqual(poller.error, poller.daemonState.summary)

		source.push(WorkflowsResult(status: 0, workflows: nil, tokenPresent: true))
		poller.refresh()
		expectEqual(poller.daemonState.state, .unreachable)

		source.push(WorkflowsResult(status: 0, workflows: nil, tokenPresent: false))
		poller.refresh()
		expectEqual(poller.daemonState.state, .notInstalled, "no token, nothing installed")

		let installed = makePoller(source, probe: { InstallProbe(installed: true, unit: false, socket: false) })
		source.push(WorkflowsResult(status: 0, workflows: nil, tokenPresent: false))
		installed.refresh()
		expectEqual(installed.daemonState.state, .notSetUp)
	}
}

func runPanelViewTests() {
	runSuite("Panel views and shortcuts") {
		expectEqual(PanelView.forShortcut("1"), .all)
		expectEqual(PanelView.forShortcut("2"), .needsYou)
		expectEqual(PanelView.forShortcut("3"), .waiting)
		expectEqual(PanelView.forShortcut("4"), .running)
		expectEqual(PanelView.forShortcut("5"), nil)
		expectEqual(PanelView.forShortcut(""), nil)
		expectEqual(PanelView.refreshShortcut, "r")

		// The panel binds Ctrl+<shortcut> from this property, so it must round-trip.
		for view in PanelView.allCases {
			expectEqual(PanelView.forShortcut(view.shortcut), view)
		}
		expectEqual(PanelView.all.shortcut, "1")
		expectEqual(PanelView.running.shortcut, "4")

		expectEqual(PanelView.all.label, "All")
		expectEqual(PanelView.needsYou.label, "Needs you")
		expectEqual(PanelView.waiting.label, "Waiting")
		expectEqual(PanelView.running.label, "Running")

		let counts = ViewCounts(all: 7, needsYou: 2, waiting: 1, running: 3)
		expectEqual(PanelView.all.count(in: counts), 7)
		expectEqual(PanelView.needsYou.count(in: counts), 2)
		expectEqual(PanelView.waiting.count(in: counts), 1)
		expectEqual(PanelView.running.count(in: counts), 3)
	}
}
