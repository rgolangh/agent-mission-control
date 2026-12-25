// StatusGlyphTests.swift - what the menu bar shows. The badge is the count of
// the thing the glyph is about, and nothing counts while the daemon is down:
// a number the app cannot refresh is worse than no number.

import Foundation

private func wf(_ id: String, _ status: WorkflowStatus, stale: Bool = false) -> Workflow {
	Workflow(id: id, status: status, stale: stale)
}

private func glyph(_ workflows: [Workflow], reachable: Bool = true) -> StatusGlyph.Presentation {
	StatusGlyph.presentation(workflows: workflows, reachable: reachable)
}

func runStatusGlyphTests() {
	runSuite("Status glyph follows the most urgent thing") {
		let busy = glyph([
			wf("a", .running), wf("b", .failed), wf("c", .stuck), wf("d", .needsInput),
		])
		expectEqual(busy.symbol, "questionmark.circle.fill")
		expectEqual(busy.badge, "1", "the badge counts what the glyph means")
		expectEqual(busy.dimmed, false)

		expectEqual(glyph([wf("a", .stuck), wf("b", .failed)]).symbol, "exclamationmark.triangle.fill")
		expectEqual(glyph([wf("a", .stuck), wf("b", .failed)]).badge, "1")

		expectEqual(glyph([wf("a", .failed)]).symbol, "xmark.octagon.fill")
		expectEqual(glyph([wf("a", .failed)]).badge, "1")
	}

	runSuite("Status glyph when nothing needs you") {
		let running = glyph([wf("a", .running), wf("b", .running)])
		expectEqual(running.symbol, "ellipsis.circle")
		expect(running.badge == nil, "counts are for attention, not activity")

		let quiet = glyph([wf("a", .done)])
		expectEqual(quiet.symbol, "checkmark.circle")
		expect(quiet.badge == nil, "no badge")
		expectEqual(glyph([]).symbol, "checkmark.circle", "no workflows")

		let stale = glyph([wf("a", .needsInput, stale: true)])
		expectEqual(stale.symbol, "checkmark.circle", "a stale ask is not something to answer")
	}

	runSuite("Status glyph while the daemon is down") {
		let down = glyph([wf("a", .needsInput)], reachable: false)
		expectEqual(down.symbol, "wifi.slash")
		expectEqual(down.dimmed, true, "the bar dims it like the other panels")
		expect(down.badge == nil, "no stale count")

		// A fresh poll that found nothing is not "down".
		expectEqual(glyph([], reachable: true).dimmed, false)
	}
}
