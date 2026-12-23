// WorkflowCard.swift - one workflow in the panel.
//
// The card hierarchy follows ui/omarchy/Widget.qml (title row, location,
// message, ask block, follow-up, feedback); every decision - which ask to
// answer, whether typing is allowed, how to spell a status - comes from
// Sources/Core, so this file only binds state and draws.

import SwiftUI

/// StatusStyle is the card's symbol and colour per state, the same mapping the
/// Omarchy panel uses (question/pause/times circle, dim when stale).
enum StatusStyle {
	static func symbol(_ workflow: Workflow) -> String {
		switch workflow.status {
		case .needsInput: return "questionmark.circle.fill"
		case .stuck: return "pause.circle.fill"
		case .failed: return "xmark.circle.fill"
		case .done: return "checkmark.circle.fill"
		case .running: return "ellipsis.circle"
		case .unknown: return "questionmark.circle"
		}
	}

	static func color(_ workflow: Workflow) -> Color {
		if workflow.stale { return .secondary }
		switch workflow.status {
		case .needsInput, .stuck, .failed: return .red
		case .done, .unknown: return .secondary
		case .running: return .primary
		}
	}
}

struct WorkflowCard: View {
	@ObservedObject var model: AppModel
	let workflow: Workflow
	let now: Date

	/// followUp is the card's own input line; cleared on submit, like the
	/// other two panels.
	@State private var followUp = ""

	private var first: FirstQuestion { Model.firstQuestion(workflow) }
	private var feedback: AppModel.CardFeedback? { model.feedback[workflow.id] }
	private var isBusy: Bool { model.busy.contains(workflow.id) }

	var body: some View {
		VStack(alignment: .leading, spacing: 5) {
			titleRow
			if !workflow.location.isEmpty {
				Text(Model.clean(Model.tilde(workflow.location, home: model.environment.home), max: 200))
					.font(.caption2)
					.foregroundStyle(.secondary)
					.lineLimit(1)
					.truncationMode(.middle)
			}
			// The ask block replaces the message when a single question is
			// pending: the question is the message then.
			if first.question == nil, !messageText.isEmpty {
				Text(Model.clean(messageText, max: 400))
					.font(.caption)
					.foregroundStyle(.secondary)
					.lineLimit(3)
					.fixedSize(horizontal: false, vertical: true)
			}
			if let ask = first.ask {
				AskView(
					model: model, workflow: workflow, ask: ask, question: first.question,
					canInput: Model.canInput(workflow)
				)
				// A new ask starts with no picks and no typed half-answer.
				.id(ask.id)
			}
			if Model.canFollowUp(workflow) || Model.canItermSend(workflow) {
				TextField(followUpPlaceholder, text: $followUp)
					.textFieldStyle(.roundedBorder)
					.font(.caption)
					.disabled(isBusy)
					.onSubmit {
						model.send(workflow, text: followUp)
						followUp = ""
					}
			}
			if let feedback {
				Text(Model.clean(feedback.text, max: 300))
					.font(.caption2)
					.foregroundStyle(feedback.isError ? Color.red : Color.secondary)
					.fixedSize(horizontal: false, vertical: true)
			}
		}
		.padding(10)
		.frame(maxWidth: .infinity, alignment: .leading)
		.background(background)
		.overlay(
			RoundedRectangle(cornerRadius: 8).stroke(borderColor, lineWidth: 1)
		)
		.clipShape(RoundedRectangle(cornerRadius: 8))
		.opacity(workflow.stale ? 0.6 : 1)
	}

	// MARK: - Pieces

	private var titleRow: some View {
		HStack(spacing: 6) {
			Image(systemName: StatusStyle.symbol(workflow))
				.foregroundStyle(StatusStyle.color(workflow))
			Text(Model.clean(workflow.title.isEmpty ? workflow.sourceID : workflow.title, max: 120))
				.font(.callout.weight(.semibold))
				.lineLimit(1)
				.truncationMode(.tail)
			Spacer(minLength: 4)
			if !workflow.stale, !workflow.pids.isEmpty {
				Button {
					model.focus(workflow)
				} label: {
					Image(systemName: "terminal").font(.caption)
				}
				.buttonStyle(.plain)
				.help("Bring the agent's terminal forward")
			}
			if workflow.status == .running, !workflow.stale {
				runningMark
			}
			Text(statusLine)
				.font(.caption)
				.foregroundStyle(StatusStyle.color(workflow))
				.lineLimit(1)
		}
	}

	/// runningMark is the Omarchy and GNOME panels' three-capsule running
	/// indicator, drawn static like the menu-bar icon rather than animated.
	private var runningMark: some View {
		HStack(spacing: 2) {
			ForEach(0..<3, id: \.self) { _ in
				Capsule().fill(Color.secondary).frame(width: 2, height: 8)
			}
		}
		.help("Running")
	}

	private var statusLine: String {
		let age = Model.age(workflow.updatedAt, now: now)
		let label = Model.statusLabel(workflow)
		return age.isEmpty ? label : "\(label) · \(age)"
	}

	private var messageText: String {
		workflow.stale ? (workflow.staleReason.isEmpty ? "source unreachable" : workflow.staleReason)
			: workflow.message
	}

	private var followUpPlaceholder: String {
		switch workflow.status {
		case .done: return "follow up…"
		case .needsInput: return "reply…"
		default: return "tell it how to continue…"
		}
	}

	private var needsYou: Bool { Model.needsYou(workflow) }

	private var background: Color {
		needsYou ? Color.red.opacity(0.10) : Color.gray.opacity(0.08)
	}

	private var borderColor: Color {
		guard needsYou else { return .clear }
		return Color.red.opacity(workflow.status == .needsInput ? 0.45 : 0.25)
	}
}
