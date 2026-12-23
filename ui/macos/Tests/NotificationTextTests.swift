// NotificationTextTests.swift - what a notification says, and when one fires.
//
// The wording mirrors ui/omarchy/Widget.qml (onNeedsYou, onCacheWarning): the
// same headings, the same cache sentences, and the same "this is an estimate"
// disclaimer. The transition rules mirror Api.qml's _noticeTransitions: a
// notification fires when an agent starts waiting on you, or when a new ask
// arrives, never on every poll.

import Foundation

func runNotificationTextTests() {
	runSuite("Notification text: agent needs you") {
		let ask = Ask(id: "per_1", kind: .permission, questions: [AskQuestion(question: "Allow bash?", options: ["once", "reject"])])
		let wf = Workflow(
			id: "opencode:ses_1", status: .needsInput, message: "waiting on approval",
			title: "Fix login bug", pending: [ask])
		let message = NotificationText.attention(wf)
		expectEqual(message?.title, "Agent needs you: Fix login bug", "needs_input title")
		expectEqual(message?.body, "Allow bash?", "the question is the body")
		expectEqual(
			message?.identifier, "attention:opencode:ses_1:needs_input:per_1", "identifier names the ask")

		let stuck = Workflow(id: "opencode:ses_2", status: .stuck, message: "quiet for 10m", title: "Docs")
		expectEqual(NotificationText.attention(stuck)?.title, "Agent is stuck: Docs", "stuck title")
		expectEqual(NotificationText.attention(stuck)?.body, "quiet for 10m", "the message is the body")

		let failed = Workflow(id: "opencode:ses_3", status: .failed, message: "exit 1", title: "Release")
		expectEqual(NotificationText.attention(failed)?.title, "Agent failed: Release", "failed title")
	}

	runSuite("Notification text: nothing to say") {
		for status in [WorkflowStatus.running, .done, .unknown] {
			let wf = Workflow(id: "opencode:ses_1", status: status, title: "Busy")
			expect(NotificationText.attention(wf) == nil, "\(status.rawValue): no notification")
		}
		let stale = Workflow(id: "opencode:ses_1", status: .needsInput, stale: true, staleReason: "gone")
		expect(NotificationText.attention(stale) == nil, "a stale workflow is not news")
	}

	runSuite("Notification text: fallbacks and cleaning") {
		let untitled = Workflow(id: "opencode:ses_9", status: .needsInput, message: "")
		expectEqual(
			NotificationText.attention(untitled)?.title, "Agent needs you: opencode:ses_9",
			"an untitled workflow is named by its source id")
		expectEqual(
			NotificationText.attention(untitled)?.body,
			"Open Agent Mission Control in the bar to see which one.",
			"no question and no message: point at the panel")

		let long = Workflow(
			id: "opencode:ses_1", status: .needsInput, title: String(repeating: "x", count: 200))
		let capped = NotificationText.attention(long)?.title ?? ""
		expect(capped.hasSuffix("…"), "a long title is ellipsized")
		expect(capped.count <= "Agent needs you: ".count + 80, "title stays within 80 characters")

		let spoofed = Workflow(
			id: "opencode:ses_1", status: .needsInput, title: "safe\u{202E}evil",
			pending: [Ask(id: "a1", questions: [AskQuestion(question: "pick\u{202E}\u{200B}this")])])
		let message = NotificationText.attention(spoofed)
		expect(!(message?.title.contains("\u{202E}") ?? true), "bidi overrides are stripped from the title")
		expect(!(message?.body.contains("\u{202E}") ?? true), "bidi overrides are stripped from the body")
		expect(!(message?.body.contains("\u{200B}") ?? true), "zero-width characters are stripped too")
	}

	runSuite("Notification text: cache estimate") {
		let observed = "2026-11-17T12:00:00Z"
		let now = RFC3339.parse("2026-11-17T12:30:00Z")!
		let usage = TokenUsage(
			cachedInput: 12_000, observedAt: observed,
			warningAfterSeconds: 300, assumedLifetimeSeconds: 3600)
		let soon = NotificationText.cacheWarning(
			Workflow(id: "opencode:ses_1", status: .running, tokenUsage: usage), now: now)
		expectEqual(
			soon?.title, "Agent cache estimate: opencode:ses_1",
			"cache title names the workflow")
		expectEqual(
			soon?.body,
			"Cache may expire soon; send a follow-up if needed. This is an estimate; actual expiry is unknown.",
			"near expiry wording")
		expectEqual(soon?.identifier, "cache:opencode:ses_1:\(observed)", "one notice per observation")

		let late = RFC3339.parse("2026-11-17T13:30:00Z")!
		expectEqual(
			NotificationText.cacheWarning(
				Workflow(id: "opencode:ses_1", status: .running, tokenUsage: usage), now: late)?.body,
			"Cache may already be cold. This is an estimate; actual expiry is unknown.",
			"overdue wording")

		// Not news yet, nothing cached, or no estimate to go on.
		let early = RFC3339.parse("2026-11-17T12:01:00Z")!
		expect(
			NotificationText.cacheWarning(
				Workflow(id: "w", status: .running, tokenUsage: usage), now: early) == nil,
			"before the warning threshold")
		let cold = TokenUsage(cachedInput: 0, observedAt: observed, warningAfterSeconds: 300)
		expect(
			NotificationText.cacheWarning(Workflow(id: "w", status: .running, tokenUsage: cold), now: now) == nil,
			"nothing cached, no warning")
		let noThreshold = TokenUsage(cachedInput: 10, observedAt: observed, warningAfterSeconds: 0)
		expect(
			NotificationText.cacheWarning(
				Workflow(id: "w", status: .running, tokenUsage: noThreshold), now: now) == nil,
			"no threshold, no warning")
		let noReading = TokenUsage(cachedInput: 10, observedAt: nil, warningAfterSeconds: 300)
		expect(
			NotificationText.cacheWarning(
				Workflow(id: "w", status: .running, tokenUsage: noReading), now: now) == nil,
			"no reading, no warning")
	}

	runSuite("Notification planner") {
		var planner = NotificationPlanner()
		let waiting = Workflow(
			id: "opencode:ses_1", status: .needsInput, title: "Fix login",
			pending: [Ask(id: "per_1", questions: [AskQuestion(question: "Allow?")])])

		expectEqual(planner.plan([waiting], now: Date()).count, 0, "the first poll is silent (no replay)")
		expectEqual(planner.plan([waiting], now: Date()).count, 0, "the same state does not re-notify")

		let newAsk = Workflow(
			id: "opencode:ses_1", status: .needsInput, title: "Fix login",
			pending: [Ask(id: "per_2", questions: [AskQuestion(question: "Allow again?")])])
		expectEqual(planner.plan([newAsk], now: Date()).count, 1, "a new ask notifies")

		let running = Workflow(id: "opencode:ses_1", status: .running, title: "Fix login")
		expectEqual(planner.plan([running], now: Date()).count, 0, "going quiet notifies nothing")
		expectEqual(planner.plan([waiting], now: Date()).count, 1, "coming back to needs-you notifies again")

		var cachePlanner = NotificationPlanner()
		_ = cachePlanner.plan([], now: Date())
		let observed = "2026-11-17T12:00:00Z"
		let usage = TokenUsage(
			cachedInput: 10, observedAt: observed, warningAfterSeconds: 300,
			assumedLifetimeSeconds: 3600)
		let cached = Workflow(id: "opencode:ses_2", status: .running, tokenUsage: usage)
		let now = RFC3339.parse("2026-11-17T12:30:00Z")!
		expectEqual(cachePlanner.plan([cached], now: now).count, 1, "a cache warning is planned")
		expectEqual(
			cachePlanner.plan([cached], now: now).count, 0, "the same observation warns once")
	}
}
