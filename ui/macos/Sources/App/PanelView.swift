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
			list.frame(maxHeight: 520)
			Divider()
			footer
		}
		.padding(12)
		.frame(width: 380)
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
				}
			}
		}
	}

	private var emptyText: String {
		if model.view != .all, !model.workflows.isEmpty { return "Nothing in \(model.view.label)." }
		return "No workflows yet. Start an agent with opencode --port N and amc serve -discover."
	}

	// MARK: - Footer

	private var footer: some View {
		VStack(alignment: .leading, spacing: 4) {
			if let note = model.notificationNote {
				HStack(spacing: 6) {
					Text(note)
						.font(.caption2)
						.foregroundStyle(.secondary)
					Spacer(minLength: 4)
					if model.notificationsNeedSettings {
						Button("Open Settings") { model.openNotificationSettings() }
							.font(.caption2)
							.buttonStyle(.borderless)
					}
				}
			}
			if let note = model.loginNote {
				HStack(spacing: 6) {
					Text(note)
						.font(.caption2)
						.foregroundStyle(model.loginError == nil ? Color.secondary : Color.red)
						.fixedSize(horizontal: false, vertical: true)
					Spacer(minLength: 4)
					if model.loginNeedsApproval {
						Button("Open Login Items") { model.openLoginItemSettings() }
							.font(.caption2)
							.buttonStyle(.borderless)
					}
				}
			}
			HStack(spacing: 6) {
				Text("\(model.workflows.count) workflows")
					.font(.caption2)
					.foregroundStyle(.secondary)
				Spacer()
				Toggle(
					"Notifications",
					isOn: Binding(
						get: { model.notificationsOn }, set: { model.setNotifications($0) })
				)
				.toggleStyle(.switch)
				.controlSize(.mini)
				.font(.caption2)
				.help(model.notificationsHint)
				Toggle(
					"Launch at login",
					isOn: Binding(
						get: { model.launchAtLogin }, set: { model.setLaunchAtLogin($0) })
				)
				.toggleStyle(.switch)
				.controlSize(.mini)
				.font(.caption2)
				.disabled(!model.canRegisterLoginItem)
				.help(model.canRegisterLoginItem ? "Start Agent Mission Control at login" : (model.loginHint ?? ""))
				Button("Quit") { NSApp.terminate(nil) }
					.font(.caption)
					.buttonStyle(.borderless)
			}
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
			}
		}
		.padding(12)
		.frame(width: 380, alignment: .leading)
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
