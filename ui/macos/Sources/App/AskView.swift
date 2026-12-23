// AskView.swift - the pending ask inside a card.
//
// Mirrors ui/omarchy/Widget.qml and ui/gnome/extension.js: one question renders
// its options inline (multi-select collects picks then sends them), several
// questions are answered in the agent's terminal, and an observe-only source
// (Claude Code) lists the options but sends nothing. The request itself is
// Core's WorkflowActions, through AppModel.

import SwiftUI

struct AskView: View {
	@ObservedObject var model: AppModel
	let workflow: Workflow
	let ask: Ask
	/// question is nil when the ask holds several questions.
	let question: AskQuestion?
	/// canInput is capabilities.can_receive_input && !stale.
	let canInput: Bool

	@State private var picked: [String] = []
	@State private var typed = ""

	private var isBusy: Bool { model.busy.contains(workflow.id) }

	var body: some View {
		VStack(alignment: .leading, spacing: 5) {
			if let question {
				singleQuestion(question)
			} else {
				severalQuestions
			}
		}
	}

	// MARK: - One question

	@ViewBuilder
	private func singleQuestion(_ question: AskQuestion) -> some View {
		if !question.header.isEmpty {
			Text(Model.clean(question.header, max: 80))
				.font(.caption.weight(.semibold))
		}
		Text(Model.clean(question.question, max: 400))
			.font(.caption)
			.fixedSize(horizontal: false, vertical: true)

		if canInput {
			if !question.options.isEmpty {
				FlowLayout(spacing: 6) {
					// Options are identified by position, not text: an ask may
					// repeat a label, and ForEach ids must be unique.
					ForEach(Array(question.options.enumerated()), id: \.offset) { _, option in
						optionChip(option, question: question)
					}
					if question.multiple {
						sendSelected(question)
					}
				}
			}
			if question.freeText {
				TextField("or type an answer, Enter to send", text: $typed)
					.textFieldStyle(.roundedBorder)
					.font(.caption)
					.disabled(isBusy)
					.onSubmit(flushTyped)
			}
		} else {
			terminalOnly(options: question.options)
		}
	}

	private func optionChip(_ option: String, question: AskQuestion) -> some View {
		let selected = picked.contains(option)
		// A permission ask's "reject" is the one reply worth marking.
		let emphasized = ask.kind == .permission && option == "reject"
		return Button {
			if question.multiple {
				picked = Model.togglePick(picked, option, question.options)
			} else {
				model.answer(workflow, askID: ask.id, choice: option)
			}
		} label: {
			Text(Model.clean(option, max: 60))
				.font(.caption)
				.padding(.horizontal, 8)
				.padding(.vertical, 3)
				.background(
					Capsule().fill(selected ? Color.accentColor.opacity(0.30) : Color.gray.opacity(0.15))
				)
				.overlay(
					Capsule().stroke(emphasized ? Color.red : (selected ? Color.accentColor : .clear))
				)
		}
		.buttonStyle(.plain)
		.disabled(isBusy)
	}

	private func sendSelected(_ question: AskQuestion) -> some View {
		Button("Send selected") {
			model.answerMulti(workflow, askID: ask.id, picks: picked)
		}
		.font(.caption)
		.buttonStyle(.borderless)
		.disabled(isBusy || picked.isEmpty)
		.opacity(isBusy || picked.isEmpty ? 0.5 : 1)
	}

	private func flushTyped() {
		let text = typed.trimmingCharacters(in: .whitespacesAndNewlines)
		guard !text.isEmpty else { return }
		typed = ""
		model.answer(workflow, askID: ask.id, choice: text)
	}

	// MARK: - Several questions, or observe-only

	private var severalQuestions: some View {
		VStack(alignment: .leading, spacing: 3) {
			ForEach(Array(ask.questions.enumerated()), id: \.offset) { _, question in
				Text("• " + Model.clean(question.question, max: 200))
					.font(.caption)
					.fixedSize(horizontal: false, vertical: true)
			}
			terminalNote
		}
	}

	@ViewBuilder
	private func terminalOnly(options: [String]) -> some View {
		if !options.isEmpty {
			Text(Model.clean("Options: " + options.joined(separator: " · "), max: 300))
				.font(.caption2)
				.foregroundStyle(.secondary)
				.fixedSize(horizontal: false, vertical: true)
		}
		terminalNote
	}

	/// terminalNote says where the answer goes instead. The terminal button is
	/// in the card's title row, next to the age.
	private var terminalNote: some View {
		Text(terminalNoteText)
			.font(.caption2)
			.foregroundStyle(.secondary)
			.fixedSize(horizontal: false, vertical: true)
	}

	private var terminalNoteText: String {
		let note = "Answer in its terminal" + (workflow.pids.isEmpty ? "" : " (the terminal button jumps there)")
		if ask.questions.count > 1 { return "Neither this panel nor amc can answer several questions at once. " + note + "." }
		return note + "."
	}
}

/// FlowLayout wraps chips onto as many lines as the card needs; SwiftUI has no
/// built-in wrapping stack before macOS 15's FlowLayout, and a fixed grid would
/// stretch short labels.
struct FlowLayout: Layout {
	var spacing: CGFloat = 6

	func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
		let width = proposal.width ?? .infinity
		let rows = arrange(subviews: subviews, width: width)
		let height = rows.reduce(0) { $0 + $1.height } + spacing * CGFloat(max(0, rows.count - 1))
		let used = rows.map(\.width).max() ?? 0
		return CGSize(width: min(used, width), height: height)
	}

	func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
		var y = bounds.minY
		for row in arrange(subviews: subviews, width: bounds.width) {
			var x = bounds.minX
			for item in row.items {
				let size = subviews[item].sizeThatFits(.unspecified)
				subviews[item].place(
					at: CGPoint(x: x, y: y), proposal: ProposedViewSize(size))
				x += size.width + spacing
			}
			y += row.height + spacing
		}
	}

	private struct Row {
		var items: [Int] = []
		var width: CGFloat = 0
		var height: CGFloat = 0
	}

	private func arrange(subviews: Subviews, width: CGFloat) -> [Row] {
		var rows: [Row] = []
		var row = Row()
		for index in subviews.indices {
			let size = subviews[index].sizeThatFits(.unspecified)
			let needed = row.items.isEmpty ? size.width : row.width + spacing + size.width
			if needed > width, !row.items.isEmpty {
				rows.append(row)
				row = Row()
			}
			row.width += (row.items.isEmpty ? 0 : spacing) + size.width
			row.height = max(row.height, size.height)
			row.items.append(index)
		}
		if !row.items.isEmpty { rows.append(row) }
		return rows
	}
}
