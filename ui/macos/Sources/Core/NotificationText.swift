// NotificationText.swift - what the app's notifications say, and when one fires.
//
// The wording is the Omarchy widget's (ui/omarchy/Widget.qml onNeedsYou and
// onCacheWarning), including the cache disclaimer. The wording lives here, in
// Core, so it is testable; Notifier only hands a NotificationMessage to
// UNUserNotificationCenter. Unlike Omarchy - where the text would land in an
// argv every local user can read through /proc - macOS notifications are
// delivered inside the app, so the title and question can be included.

import Foundation

/// NotificationMessage is one notification, ready to post. The identifier
/// makes a repeated poll replace nothing: the same state keeps the same id,
/// a new ask or a new cache reading gets a new one.
struct NotificationMessage: Equatable {
	let identifier: String
	let title: String
	let body: String
}

enum NotificationText {
	/// attention is the notification for an agent that started waiting on you,
	/// nil for anything that is not news (running, done, stale).
	static func attention(_ workflow: Workflow) -> NotificationMessage? {
		guard Model.needsYou(workflow) else { return nil }
		let heading: String
		switch workflow.status {
		case .needsInput: heading = "Agent needs you"
		case .stuck: heading = "Agent is stuck"
		case .failed: heading = "Agent failed"
		default: return nil
		}
		let label = Model.clean(workflow.label, max: 80)
		// The first question when there is exactly one; otherwise the
		// workflow's own message, so a multi-question ask still says something.
		let question = Model.clean(Model.firstQuestion(workflow).question?.question ?? "")
		let body = question.isEmpty ? Model.clean(workflow.message) : question
		return NotificationMessage(
			identifier: "attention:\(workflow.id):\(signature(workflow))",
			title: "\(heading): \(label)",
			body: body.isEmpty ? "Open Agent Mission Control in the bar to see which one." : body)
	}

	/// cacheWarning is the estimate notice for cached context that may have
	/// expired already, nil while the estimate still holds.
	static func cacheWarning(_ workflow: Workflow, now: Date) -> NotificationMessage? {
		guard !workflow.stale, let usage = workflow.tokenUsage else { return nil }
		guard usage.cachedInput > 0, usage.warningAfterSeconds > 0,
			let observed = usage.observedDate
		else { return nil }
		guard now >= observed.addingTimeInterval(TimeInterval(usage.warningAfterSeconds)) else {
			return nil
		}
		let overdue = usage.assumedLifetimeSeconds > 0
			&& now >= observed.addingTimeInterval(TimeInterval(usage.assumedLifetimeSeconds))
		let sentence = overdue
			? "Cache may already be cold."
			: "Cache may expire soon; send a follow-up if needed."
		return NotificationMessage(
			identifier: "cache:\(workflow.id):\(usage.observedAt ?? "")",
			title: "Agent cache estimate: \(Model.clean(workflow.label, max: 80))",
			body: sentence + " This is an estimate; actual expiry is unknown.")
	}

	/// signature is the state a notification announces: the status plus the
	/// pending ask ids, so a new ask while the agent still waits is news.
	fileprivate static func signature(_ workflow: Workflow) -> String {
		let asks = workflow.pending.map(\.id).joined(separator: ",")
		return "\(workflow.status.rawValue):\(asks)"
	}
}

/// NotificationPlanner decides what to notify on each poll. It mirrors
/// Api.qml's _noticeTransitions: silent on the first poll (so opening the app
/// does not replay everything already waiting), one notification per state
/// change, and one cache warning per cache reading.
struct NotificationPlanner {
	private var signatures: [String: String] = [:]
	private var cacheNotices: [String: String] = [:]
	private var primed = false

	mutating func plan(_ workflows: [Workflow], now: Date) -> [NotificationMessage] {
		var messages: [NotificationMessage] = []
		var seen: [String: String] = [:]
		for workflow in workflows {
			let signature = NotificationText.signature(workflow)
			seen[workflow.id] = signature
			if primed, let message = NotificationText.attention(workflow),
				signatures[workflow.id] != signature
			{
				messages.append(message)
			}
			if let observed = workflow.tokenUsage?.observedAt,
				cacheNotices[workflow.id] != observed,
				let message = NotificationText.cacheWarning(workflow, now: now)
			{
				cacheNotices[workflow.id] = observed
				messages.append(message)
			}
		}
		signatures = seen
		primed = true
		return messages
	}
}
