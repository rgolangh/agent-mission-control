// StatusGlyph.swift - what the menu-bar item shows.
//
// The symbol names the most urgent thing the daemon reported, the badge counts
// that thing, and a failed poll dims the whole item (ui/omarchy/Widget.qml:250
// does the same with its dim colour). No animation: the labels are snapshotted
// and compared, so the bar must be a pure function of the last poll.

import Foundation

enum StatusGlyph {
	struct Presentation: Equatable {
		/// symbol is an SF Symbol name.
		let symbol: String
		/// badge is the count next to the symbol; nil when the symbol is
		/// about activity rather than attention.
		let badge: String?
		let dimmed: Bool
	}

	static func presentation(workflows: [Workflow], reachable: Bool) -> Presentation {
		// A number the app cannot refresh is worse than none: while the
		// daemon is down the bar says so and nothing else.
		guard reachable else {
			return Presentation(symbol: "wifi.slash", badge: nil, dimmed: true)
		}
		let counts = Model.counts(workflows)
		if counts.needsInput > 0 {
			return attention("questionmark.circle.fill", counts.needsInput)
		}
		if counts.stuck > 0 {
			return attention("exclamationmark.triangle.fill", counts.stuck)
		}
		if counts.failed > 0 {
			return attention("xmark.octagon.fill", counts.failed)
		}
		if counts.running > 0 {
			return Presentation(symbol: "ellipsis.circle", badge: nil, dimmed: false)
		}
		return Presentation(symbol: "checkmark.circle", badge: nil, dimmed: false)
	}

	private static func attention(_ symbol: String, _ count: Int) -> Presentation {
		Presentation(symbol: symbol, badge: "\(count)", dimmed: false)
	}
}
