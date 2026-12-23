// PanelViews.swift - the panel's four view buttons and their number keys.
//
// A thin speller over Model.WorkflowFilter: the labels, the counts and the
// filtering all come from Model, so the buttons, the menu and the shortcuts
// cannot disagree.

import Foundation

enum PanelView: String, CaseIterable {
	case all
	case needsYou = "needs-you"
	case waiting
	case running

	/// view is the Model filter that filters and labels this button.
	var view: WorkflowFilter {
		switch self {
		case .all: return .all
		case .needsYou: return .needsYou
		case .waiting: return .waiting
		case .running: return .running
		}
	}

	var label: String { view.label }

	/// shortcut is the digit the panel binds next to Ctrl for this view. It is
	/// the inverse of forShortcut, kept next to it so the two cannot drift.
	var shortcut: String {
		switch self {
		case .all: return "1"
		case .needsYou: return "2"
		case .waiting: return "3"
		case .running: return "4"
		}
	}

	/// count is the number shown on the button.
	func count(in counts: ViewCounts) -> Int {
		switch self {
		case .all: return counts.all
		case .needsYou: return counts.needsYou
		case .waiting: return counts.waiting
		case .running: return counts.running
		}
	}

	/// forShortcut maps the number keys the panel binds: 1 all, 2 needs you,
	/// 3 waiting, 4 running. Anything else selects nothing.
	static func forShortcut(_ key: String) -> PanelView? {
		switch key {
		case "1": return .all
		case "2": return .needsYou
		case "3": return .waiting
		case "4": return .running
		default: return nil
		}
	}

	/// refreshShortcut polls the daemon again (Ctrl+R in the Omarchy panel).
	static let refreshShortcut = "r"
}
