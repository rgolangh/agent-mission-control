// Model.swift - the panel's pure logic: urgency order, counts, view filters,
// answer eligibility and the formatting helpers. Ported from ui/gnome/model.js
// (itself a mirror of ui/omarchy/Api.qml) so the three UIs agree on what the
// same daemon payload means. No AppKit, no I/O: everything here is tested by
// Tests/ModelTests.swift.

import Foundation

/// WorkflowFilter is the panel's four views. It is not named View because the
/// app compiles Sources/Core and Sources/App as one module alongside SwiftUI,
/// whose View protocol would shadow it.
enum WorkflowFilter: String, CaseIterable {
	case all
	case needsYou = "needs-you"
	case waiting
	case running

	/// label is the view's name in English, used by the menu and the shortcuts.
	var label: String {
		switch self {
		case .all: return "All"
		case .needsYou: return "Needs you"
		case .waiting: return "Waiting"
		case .running: return "Running"
		}
	}
}

struct StatusCounts: Equatable {
	var needsInput = 0
	var stuck = 0
	var failed = 0
	var running = 0
	var done = 0

	/// attention is everything the bar's badge counts: needs input, stuck, failed.
	var attention: Int { needsInput + stuck + failed }
}

struct ViewCounts: Equatable {
	let all: Int
	let needsYou: Int
	let waiting: Int
	let running: Int
}

struct FirstQuestion {
	let ask: Ask?
	let question: AskQuestion?
	/// several marks an ask with more than one question: the panel sends the
	/// user to the agent's terminal instead of rendering it.
	let several: Bool
}

enum Model {
	/// urgencyRank orders the list: what needs you first, then what might, then
	/// what is busy, then what is finished; anything unknown comes last.
	static func urgencyRank(_ w: Workflow) -> Int {
		switch w.status {
		case .needsInput: return 0
		case .stuck: return 1
		case .failed: return 2
		case .running: return 3
		case .done: return 4
		case .unknown: return 5
		}
	}

	/// sortByUrgency sorts most-urgent-first, newest first inside a group. The
	/// timestamp strings compare lexicographically because the daemon emits one
	/// fixed layout from a single machine; the index tiebreaker keeps it stable.
	static func sortByUrgency(_ workflows: [Workflow]) -> [Workflow] {
		workflows.enumerated()
			.sorted { a, b in
				let ra = urgencyRank(a.element), rb = urgencyRank(b.element)
				if ra != rb { return ra < rb }
				let ua = a.element.updatedAt ?? "", ub = b.element.updatedAt ?? ""
				if ua != ub { return ua > ub }
				return a.offset < b.offset
			}
			.map(\.element)
	}

	/// counts tallies by status, ignoring stale workflows: their state is no
	/// longer current, so they must not drive the badge or the summary.
	static func counts(_ workflows: [Workflow]) -> StatusCounts {
		var c = StatusCounts()
		for w in workflows where !w.stale {
			switch w.status {
			case .needsInput: c.needsInput += 1
			case .stuck: c.stuck += 1
			case .failed: c.failed += 1
			case .running: c.running += 1
			case .done: c.done += 1
			case .unknown: break
			}
		}
		return c
	}

	/// summary is the panel's one-line answer to "what is going on?".
	static func summary(_ workflows: [Workflow]) -> String {
		let c = counts(workflows)
		var parts: [String] = []
		if c.needsInput > 0 { parts.append("\(c.needsInput) waiting on you") }
		if c.stuck > 0 { parts.append("\(c.stuck) stuck") }
		if c.failed > 0 { parts.append("\(c.failed) failed") }
		if c.running > 0 { parts.append("\(c.running) running") }
		if parts.isEmpty {
			parts.append(workflows.isEmpty ? "no workflows" : "nothing needs you")
		}
		return parts.joined(separator: " · ")
	}

	static func needsYou(_ w: Workflow) -> Bool {
		guard !w.stale else { return false }
		return w.status == .needsInput || w.status == .stuck || w.status == .failed
	}

	/// filter returns the workflows of a view. Every view but .all hides stale
	/// workflows: they cannot be acted on.
	static func filter(_ workflows: [Workflow], _ view: WorkflowFilter = .all) -> [Workflow] {
		switch view {
		case .all: return workflows
		case .needsYou: return workflows.filter(needsYou)
		case .waiting: return workflows.filter { !$0.stale && $0.status == .needsInput }
		case .running: return workflows.filter { !$0.stale && $0.status == .running }
		}
	}

	/// viewCounts is the per-view number shown on each view button.
	static func viewCounts(_ workflows: [Workflow]) -> ViewCounts {
		let c = counts(workflows)
		return ViewCounts(
			all: workflows.count, needsYou: c.attention,
			waiting: c.needsInput, running: c.running)
	}

	/// defaultView moves the panel to Needs you when attention arrives while
	/// the panel is on All: idle agents pile up there and bury the one that
	/// waits. The user's own pick (any view but All) is never overridden, and
	/// stale workflows cannot pull the view because they cannot be acted on.
	static func defaultView(_ workflows: [Workflow], current: PanelView) -> PanelView {
		if current == .all, workflows.contains(where: needsYou) {
			return .needsYou
		}
		return current
	}

	/// age renders how long ago a workflow last reported: "now" under a minute,
	/// then minutes, hours and days. `now` is a parameter so it is testable, and
	/// an absent or unparseable timestamp yields "" (no age shown).
	static func age(_ updatedAt: String?, now: Date) -> String {
		guard let date = RFC3339.parse(updatedAt ?? "") else { return "" }
		let s = max(0, Int(((now.timeIntervalSince(date))).rounded()))
		if s < 60 { return "now" }
		if s < 3600 { return "\(s / 60)m" }
		if s < 86_400 { return "\(s / 3600)h" }
		return "\(s / 86_400)d"
	}

	/// tilde shortens a path under the user's home to "~/…".
	static func tilde(_ path: String, home: String) -> String {
		guard !path.isEmpty, !home.isEmpty, path.hasPrefix(home) else { return path }
		return "~" + path.dropFirst(home.count)
	}

	/// statusLabel is the status the way the panel spells it, marked stale.
	static func statusLabel(_ w: Workflow) -> String {
		let label = w.status.label
		return w.stale ? "\(label) · stale" : label
	}

	/// firstQuestion returns the oldest pending ask and, when it holds exactly
	/// one question, that question. Several-question asks are answered in the
	/// agent's terminal, so `question` is nil for them.
	static func firstQuestion(_ w: Workflow) -> FirstQuestion {
		let ask = w.pending.first
		let count = ask?.questions.count ?? 0
		return FirstQuestion(
			ask: ask, question: count == 1 ? ask?.questions[0] : nil, several: count > 1)
	}

	static func canInput(_ w: Workflow) -> Bool {
		w.canReceiveInput && !w.stale
	}

	/// canFollowUp is true once the agent is idle and not waiting on an ask: the
	/// daemon refuses a send while one is pending.
	static func canFollowUp(_ w: Workflow) -> Bool {
		canInput(w) && w.pending.isEmpty && w.status != .running
	}

	/// canItermSend is the iTerm2 follow-up: a Claude Code session the hook
	/// reported as running in iTerm2, idle and not waiting on an ask, can be
	/// typed into through AppleScript even though the daemon cannot deliver
	/// to it (claude-code is observe-only server-side).
	static func canItermSend(_ w: Workflow) -> Bool {
		!w.stale && w.terminal?.kind == "iterm2" && w.pending.isEmpty && w.status != .running
	}

	/// togglePick flips an option in a multi-select pick list, keeping the
	/// question's option order so the answer reads the way the agent listed it.
	static func togglePick(_ picked: [String], _ option: String, _ options: [String]) -> [String] {
		var chosen = Set(picked)
		if chosen.contains(option) {
			chosen.remove(option)
		} else {
			chosen.insert(option)
		}
		return options.filter { chosen.contains($0) }
	}

	/// clean strips C0/C1 control characters (except tab, newline and carriage
	/// return), bidi overrides and zero-width characters - agent text is data,
	/// never formatting - then caps the length with a trailing ellipsis.
	static func clean(_ text: String?, max: Int = 300) -> String {
		let stripped = String(String.UnicodeScalarView((text ?? "").unicodeScalars.filter { !isStripped($0) }))
		guard stripped.count > max, max > 1 else { return stripped }
		return String(stripped.prefix(max - 1)) + "…"
	}

	/// isStripped matches adapter.CleanText: C0 (minus tab/LF/CR), C1, the
	/// bidi control characters and the zero-width ones.
	private static func isStripped(_ s: Unicode.Scalar) -> Bool {
		switch s.value {
		case 0x00...0x08, 0x0B...0x1F, 0x7F...0x9F,
		0x061C, 0x200B, 0x200E, 0x200F, 0x202A...0x202E, 0x2060,
		0x2066...0x2069, 0xFEFF:
			return true
		default:
			return false
		}
	}
}
