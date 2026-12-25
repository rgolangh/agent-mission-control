// PanelView.swift - the dropdown panel and its rendering-only twin.
//
// The panel follows ui/omarchy/Widget.qml: a title, the summary line, the four
// views with their counts, then the cards. Ctrl+1-4 switch views and Ctrl+R
// refreshes, with the keys spelled by Core's PanelView so the buttons and the
// shortcuts cannot disagree.
//
// MenuPanel is the product UI. PanelSnapshot is what --render-panel draws:
// ImageRenderer renders ScrollView, Picker, TextField and Toggle blank, so the
// snapshot is a static, non-scrolling, control-free rendition for evidence.
// The real panel is still checked by hand.

import AppKit
import SwiftUI

struct MenuPanel: View {
	@ObservedObject var model: AppModel

	var body: some View {
		VStack(alignment: .leading, spacing: 8) {
			header
			Divider()
			list.frame(minHeight: 360, maxHeight: 640)
			Divider()
			footer
		}
		.padding(12)
		.frame(width: 500)
	}

	// MARK: - Header

	private var header: some View {
		VStack(alignment: .leading, spacing: 6) {
			HStack(alignment: .firstTextBaseline) {
				Text("Agent Mission Control").font(.headline)
				Spacer()
				if model.busy.isEmpty {
					Button {
						model.poll()
					} label: {
						Image(systemName: "arrow.clockwise").font(.caption)
					}
					.buttonStyle(.plain)
					.keyboardShortcut(
						KeyEquivalent(Character(PanelView.refreshShortcut)), modifiers: .control)
					.help("Refresh (⌃R)")
				} else {
					ProgressView().controlSize(.small)
				}
			}
			Text(summaryText)
				.font(.caption)
				.foregroundStyle(model.reachable ? Color.secondary : Color.red)
				.lineLimit(2)
			viewPicker
		}
	}

	private var summaryText: String {
		if !model.loaded { return "connecting…" }
		if !model.reachable { return model.daemonState.summary }
		return model.summary
	}

	private var viewPicker: some View {
		HStack(spacing: 4) {
			ForEach(PanelView.allCases, id: \.self) { view in
				viewButton(view)
			}
			Spacer()
		}
	}

	private func viewButton(_ view: PanelView) -> some View {
		let selected = model.view == view
		let count = view.count(in: model.viewCounts)
		return Button {
			model.select(view)
		} label: {
			HStack(spacing: 3) {
				Text(view.label)
				if count > 0 {
					Text("\(count)").foregroundStyle(selected ? Color.primary : Color.secondary)
				}
			}
			.font(.caption)
			.padding(.horizontal, 8)
			.padding(.vertical, 3)
			.background(
				Capsule().fill(selected ? Color.accentColor.opacity(0.25) : Color.gray.opacity(0.12)))
		}
		.buttonStyle(.plain)
		.keyboardShortcut(KeyEquivalent(Character(view.shortcut)), modifiers: .control)
		.help("\(view.label) (⌃\(view.shortcut))")
	}

	// MARK: - List

	@ViewBuilder
	private var list: some View {
		if !model.loaded {
			Text("connecting…")
				.font(.caption)
				.foregroundStyle(.secondary)
				.frame(maxWidth: .infinity, alignment: .leading)
		} else if !model.reachable {
			DownView(model: model)
		} else if model.visible.isEmpty {
			Text(emptyText)
				.font(.caption)
				.foregroundStyle(.secondary)
				.fixedSize(horizontal: false, vertical: true)
				.frame(maxWidth: .infinity, alignment: .leading)
		} else {
			ScrollView {
				LazyVStack(alignment: .leading, spacing: 8) {
					ForEach(model.visible) { workflow in
						WorkflowCard(model: model, workflow: workflow, now: model.now)
					}
				// The list reserves space so the panel keeps a stable
				// height; empty slots make the reserve read as capacity
				// for more agents, not as a failed load. Two slots mark
				// the reserve without turning it into a void.
				if model.visible.count < 2 {
					GhostCards(count: 2 - model.visible.count)
				}
				}
			}
		}
	}

	private var emptyText: String {
		if model.view != .all, !model.workflows.isEmpty { return "Nothing in \(model.view.label)." }
		return "No workflows yet. Start an agent with opencode --port N and amc serve -discover."
	}

	// MARK: - Footer

	/// footer is one toolbar row: the count on the left, a gear menu on the
	/// right holding the toggles and their status notes. One line for notes
	/// keeps the footer from eating the list.
	private var footer: some View {
		HStack(spacing: 6) {
			Text("\(model.workflows.count) workflows")
				.font(.caption2)
				.foregroundStyle(.secondary)
			if let note = footerNote {
				Text(note)
					.font(.caption2)
					.lineLimit(2)
					.foregroundStyle(footerNoteIsError ? Color.red : Color.secondary)
					.fixedSize(horizontal: false, vertical: true)
			}
			Spacer(minLength: 4)
			Menu {
				Toggle(
					"Notifications",
					isOn: Binding(
						get: { model.notificationsOn }, set: { model.setNotifications($0) })
				)
				.help(model.notificationsHint)
				Toggle(
					"Launch at login",
					isOn: Binding(
						get: { model.launchAtLogin }, set: { model.setLaunchAtLogin($0) })
				)
				.disabled(!model.canRegisterLoginItem)
				.help(model.canRegisterLoginItem ? "Start Agent Mission Control at login" : (model.loginHint ?? ""))
				Divider()
				if model.notificationsNeedSettings {
					Button("Open Notification Settings…") { model.openNotificationSettings() }
				}
				if model.loginNeedsApproval {
					Button("Open Login Items…") { model.openLoginItemSettings() }
				}
				Divider()
				Button("Quit") { NSApp.terminate(nil) }
			} label: {
				Image(systemName: "gearshape")
			}
			.menuStyle(.borderlessButton)
			.menuIndicator(.hidden)
			.fixedSize()
		}
	}

	/// footerNote is the one status line the footer shows: a login problem
	/// first (it blocks a feature), then a notification problem.
	private var footerNote: String? {
		model.loginNote ?? model.notificationNote
	}

	private var footerNoteIsError: Bool { model.loginError != nil }
}

/// GhostCards are placeholder rows that make the list's reserved space read
/// as capacity for more agents — a dashed slot outline plus a label, the
/// pattern for "empty slot", never the skeleton bars of a loading state.
/// Tertiary throughout so they never compete with real cards; no interaction.
private struct GhostCards: View {
	let count: Int

	var body: some View {
		ForEach(0..<count, id: \.self) { _ in
			HStack(spacing: 8) {
				Text("— empty slot —")
					.font(.caption)
					.foregroundStyle(.tertiary)
				Spacer()
			}
			.padding(.vertical, 10)
			.padding(.horizontal, 10)
			.background(
				RoundedRectangle(cornerRadius: 8)
					.strokeBorder(
						Color.gray.opacity(0.18),
						style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
			.accessibilityHidden(true)
		}
	}
}

/// GhostSnapshotCards is the rendering-only twin of GhostCards for
/// --render-panel: dashed slot outlines with the same label.
private struct GhostSnapshotCards: View {
	let count: Int

	var body: some View {
		ForEach(0..<count, id: \.self) { _ in
			HStack(spacing: 8) {
				Text("— empty slot —")
					.font(.caption)
					.foregroundStyle(Color.gray.opacity(0.45))
				Spacer()
			}
			.padding(.vertical, 10)
			.padding(.horizontal, 10)
			.background(
				RoundedRectangle(cornerRadius: 8)
					.strokeBorder(
						Color.gray.opacity(0.18),
						style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
		}
	}
}

// MARK: - Rendering-only snapshot

/// PanelSnapshot is the --render-panel content: the same header and card stack,
/// drawn without any control ImageRenderer cannot render.
struct PanelSnapshot: View {
	let model: AppModel

	var body: some View {
		VStack(alignment: .leading, spacing: 8) {
			Text("Agent Mission Control").font(.headline)
			Text(model.reachable ? model.summary : model.daemonState.summary)
				.font(.caption)
				.foregroundStyle(model.reachable ? Color.secondary : Color.red)
			HStack(spacing: 4) {
				ForEach(PanelView.allCases, id: \.self) { view in
					Text("\(view.label) \(view.count(in: model.viewCounts))")
						.font(.caption2)
						.padding(.horizontal, 8)
						.padding(.vertical, 3)
						.background(
							Capsule().fill(
								model.view == view
									? Color.accentColor.opacity(0.25) : Color.gray.opacity(0.12)))
				}
			}
			Divider()
			VStack(alignment: .leading, spacing: 8) {
				if model.workflows.isEmpty {
					Text("no workflows").font(.caption).foregroundStyle(.secondary)
				}
				ForEach(model.workflows) { workflow in
					SnapshotCard(workflow: workflow, home: model.environment.home)
				}
			if model.workflows.count < 2 {
				GhostSnapshotCards(count: 2 - model.workflows.count)
			}
			}
			.frame(minHeight: 360, alignment: .top)
		}
		.padding(12)
		.frame(width: 500, alignment: .leading)
		.background(Color(nsColor: .windowBackgroundColor))
	}
}

/// SnapshotCard draws a card with Text and shapes only.
private struct SnapshotCard: View {
	let workflow: Workflow
	let home: String

	var body: some View {
		let first = Model.firstQuestion(workflow)
		VStack(alignment: .leading, spacing: 4) {
			HStack(spacing: 6) {
				Image(systemName: StatusStyle.symbol(workflow))
					.foregroundStyle(StatusStyle.color(workflow))
				Text(Model.clean(workflow.label, max: 120))
					.font(.callout.weight(.semibold))
				Spacer(minLength: 4)
				Text(Model.statusLabel(workflow))
					.font(.caption)
					.foregroundStyle(StatusStyle.color(workflow))
			}
			if !workflow.location.isEmpty {
				Text(Model.tilde(workflow.location, home: home))
					.font(.caption2)
					.foregroundStyle(.secondary)
			}
			if let question = first.question {
				Text(Model.clean(question.header.isEmpty ? question.question : question.header, max: 200))
					.font(.caption)
				if !question.options.isEmpty {
					Text(Model.clean(question.options.joined(separator: "  ·  "), max: 300))
						.font(.caption)
						.padding(.horizontal, 8)
						.padding(.vertical, 3)
						.background(Capsule().fill(Color.gray.opacity(0.15)))
				}
			} else if let ask = first.ask {
				Text("\(ask.questions.count) questions · answer in its terminal")
					.font(.caption)
					.foregroundStyle(.secondary)
			} else if !workflow.message.isEmpty {
				Text(Model.clean(workflow.message, max: 300))
					.font(.caption)
					.foregroundStyle(.secondary)
			}
		}
		.padding(10)
		.frame(maxWidth: .infinity, alignment: .leading)
		.background(
			RoundedRectangle(cornerRadius: 8).fill(
				Model.needsYou(workflow) ? Color.red.opacity(0.10) : Color.gray.opacity(0.08)))
	}
}
