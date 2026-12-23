// WorkflowTests.swift - decoding the daemon's /workflows payload and the
// timestamp format it actually emits.

import Foundation

func runWorkflowTests() {
	runSuite("Workflow decoding") {
		let decoded = try JSONDecoder().decode(WorkflowsResponse.self, from: fixture("workflows"))
		expectEqual(decoded.workflows.count, 2)
		guard decoded.workflows.count == 2 else { return }

		let ask = decoded.workflows[0]
		expectEqual(ask.status, .needsInput)
		expectEqual(ask.title, "/implement auth")
		expectEqual(ask.pending.count, 1)
		expectEqual(ask.pending[0].kind, .question)
		expectEqual(ask.pending[0].questions[0].options, ["Postgres", "SQLite", "MySQL"])
		expectEqual(ask.pending[0].questions[0].header, "Database")
		expect(ask.pending[0].questions[0].freeText, "free_text is decoded")
		expectEqual(ask.pids, [30927, 1720, 1693, 1682])
		expectEqual(ask.tokenUsage?.cachedInput, 23000)

		let running = decoded.workflows[1]
		expectEqual(running.status, .running)
		expectEqual(running.pending, [], "no pending asks")
		expectEqual(running.sourceID, "abcdef")
		expect(running.updatedDate != nil, "updated_at parses")
	}

	runSuite("Workflow defaults for a sparse payload") {
		// Unknown fields (here at two levels) must be ignored: adapters add
		// fields over time, and the app must not break when they do.
		let json = """
		{"workflows":[{"id":"x","adapter":"a","source_id":"s",
		"capabilities":{"can_receive_input":true,"extra":1},"surprise":"yes"}]}
		"""
		let decoded = try JSONDecoder().decode(WorkflowsResponse.self, from: Data(json.utf8))
		guard let w = decoded.workflows.first else { return expect(false, "decoded one workflow") }
		expectEqual(w.status, .unknown, "missing status")
		expectEqual(w.pending, [], "missing pending")
		expectEqual(w.pids, [], "missing pids")
		expectEqual(w.stale, false, "missing stale")
		expectEqual(w.message, "", "missing message")
		expectEqual(w.title, "", "missing title")
		expect(w.tokenUsage == nil, "missing token_usage")
		expect(w.updatedDate == nil, "missing updated_at")
	}

	runSuite("RFC3339 timestamps") {
		// The daemon marshals local times, so offsets and variable fraction
		// lengths are the normal case, not an edge case.
		let cases: [(String, Bool)] = [
			("2026-11-17T11:18:21Z", true),
			("2026-11-17T11:18:21.1Z", true),
			("2026-11-17T11:18:21.123456789Z", true),
			("2026-11-17T11:18:21.106444+02:00", true),
			("2026-11-17T11:13:43.7791+02:00", true),
			("2026-11-17T11:18:21-05:30", true),
			("", false),
			("yesterday", false),
			("0001-01-01T00:00:00Z", false),
		]
		for (input, wantDate) in cases {
			expectEqual(RFC3339.parse(input) != nil, wantDate, "parse(\(input.debugDescription))")
		}

		// The same instant in two offsets is the same instant, and a
		// sub-second fraction is preserved.
		let utc = RFC3339.parse("2026-11-17T09:18:21Z")
		let local = RFC3339.parse("2026-11-17T11:18:21+02:00")
		expect(utc != nil && local != nil && utc == local, "offset normalises to UTC")
		if let a = utc, let b = local {
			expectEqual(a.timeIntervalSince1970, b.timeIntervalSince1970, "same instant")
		}
		if let f = RFC3339.parse("2026-11-17T11:18:21.5Z") {
			expect(abs(f.timeIntervalSince1970 - (RFC3339.parse("2026-11-17T11:18:21Z")!.timeIntervalSince1970 + 0.5)) < 0.0001,
				"fraction is applied")
		}
	}
}
