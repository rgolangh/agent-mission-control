// Diagnostics.swift - the text behind `--print-state`.
//
// This is the headless answer to "what does the app see?": the daemon state
// first (so a verification script can match on `daemon: up`), then one line
// per workflow in the order the panel would show them. Agent text is data:
// the lines are stripped of control characters and flattened, so a title
// cannot forge a second line.

import Foundation

enum Diagnostics {
	/// text is what `--print-state` prints.
	static func text(state: DaemonState, workflows: [Workflow], now: Date = Date()) -> String {
		var lines = ["daemon: \(state.state.rawValue)"]
		guard state.state == .up else {
			if !state.summary.isEmpty { lines.append("reason: \(state.summary)") }
			return lines.joined(separator: "\n")
		}

		let counts = Model.counts(workflows)
		lines.append("needs-you: \(counts.attention) running: \(counts.running)")
		if workflows.isEmpty {
			lines.append("no workflows")
			return lines.joined(separator: "\n")
		}
		for workflow in Model.sortByUrgency(workflows) {
			lines.append(line(workflow, now: now))
		}
		return lines.joined(separator: "\n")
	}

	/// line is `- [status] adapter source_id title (updated 2m)`.
	private static func line(_ workflow: Workflow, now: Date) -> String {
		var text = "- [\(Model.statusLabel(workflow))] \(workflow.adapter) "
			+ "\(workflow.sourceID) \(workflow.label)"
		let age = Model.age(workflow.updatedAt, now: now)
		if !age.isEmpty { text += " (updated \(age))" }
		return oneLine(text)
	}

	/// oneLine strips control characters and turns line breaks into spaces, so
	/// every workflow is exactly one output line.
	private static func oneLine(_ text: String) -> String {
		Model.clean(text, max: 300)
			.replacingOccurrences(of: "\n", with: " ")
			.replacingOccurrences(of: "\r", with: " ")
			.replacingOccurrences(of: "\t", with: " ")
	}
}
