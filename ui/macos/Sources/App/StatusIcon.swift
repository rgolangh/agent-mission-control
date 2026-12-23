// StatusIcon.swift - the menu-bar item itself.
//
// A MenuBarExtra label is snapshotted and compared, so nothing here animates:
// the state is the SF Symbol, the count and the opacity, all decided by
// StatusGlyph (Sources/Core/StatusGlyph.swift) and unit-tested there.

import SwiftUI

struct StatusIcon: View {
	@ObservedObject var model: AppModel

	var body: some View {
		let glyph = model.glyph
		HStack(spacing: 2) {
			Image(systemName: glyph.symbol)
			if let badge = glyph.badge {
				Text(badge).font(.system(size: 11, weight: .semibold))
			}
		}
		.opacity(glyph.dimmed ? 0.5 : 1)
		.accessibilityLabel("Agent Mission Control: \(model.summary)")
	}
}
