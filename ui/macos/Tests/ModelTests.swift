// ModelTests.swift - the panel's pure logic, checked against ui/gnome/model.js.
//
// Every case here mirrors a function in model.js so the two UIs agree on what
// the bar/panel shows for the same daemon payload.

import Foundation

private func wf(
	_ id: String, _ status: WorkflowStatus, updated: String? = nil,
	stale: Bool = false, canInput: Bool = true, pending: [Ask] = []
) -> Workflow {
	Workflow(
		id: id, status: status, canReceiveInput: canInput, pending: pending,
		stale: stale, updatedAt: updated)
}

private let singleQuestion = AskQuestion(question: "Which database?")

private let isoTimestamp: DateFormatter = {
	let f = DateFormatter()
	f.locale = Locale(identifier: "en_US_POSIX")
	f.timeZone = TimeZone(secondsFromGMT: 0)
	f.dateFormat = "yyyy-MM-dd'T'HH:mm:ss'Z'"
	return f
}()

func runModelTests() {
	runSuite("Model urgency ordering") {
		// Deliberately out of order: needs_input, stuck, failed, running (newest
		// first), done, then anything the app does not recognise last.
		let workflows = [
			wf("done", .done, updated: "2026-11-17T12:00:00Z"),
			wf("running-old", .running, updated: "2026-11-17T10:00:00Z"),
			wf("unknown", .unknown, updated: "2026-11-17T13:00:00Z"),
			wf("failed", .failed, updated: "2026-11-17T11:00:00Z"),
			wf("running-new", .running, updated: "2026-11-17T11:30:00Z"),
			wf("stuck", .stuck, updated: "2026-11-17T11:00:00Z"),
			wf("waiting", .needsInput, updated: "2026-11-17T11:00:00Z"),
		]
		expectEqual(
			Model.sortByUrgency(workflows).map(\.id),
			["waiting", "stuck", "failed", "running-new", "running-old", "done", "unknown"],
			"sorted ids")
	}

	runSuite("Model counts and summary") {
		let response = try JSONDecoder().decode(WorkflowsResponse.self, from: fixture("workflows"))
		let c = Model.counts(response.workflows)
		expectEqual(c.needsInput, 1, "fixture needs_input")
		expectEqual(c.running, 1, "fixture running")
		expectEqual(c.attention, 1, "fixture attention")
		expectEqual(Model.summary(response.workflows), "1 waiting on you · 1 running")

		// The plan's worked example: one waiting, two running.
		let mixed = response.workflows + [wf("second-running", .running, updated: "2026-11-17T12:00:00Z")]
		expectEqual(Model.summary(mixed), "1 waiting on you · 2 running")

		expectEqual(Model.summary([wf("finished", .done)]), "nothing needs you")
		expectEqual(Model.summary([]), "no workflows")

		// Stale workflows keep their place in the list but not in the counts.
		let staleOnly = [wf("gone", .failed, stale: true)]
		expectEqual(Model.counts(staleOnly).attention, 0, "stale not counted")
		expectEqual(Model.summary(staleOnly), "nothing needs you")
	}

	runSuite("Model view filters") {
		let workflows = [
			wf("stale-failed", .failed, stale: true),
			wf("stale-waiting", .needsInput, stale: true),
			wf("stale-running", .running, stale: true),
			wf("failed", .failed),
			wf("waiting", .needsInput),
			wf("running", .running),
			wf("done", .done),
		]
		expectEqual(Model.filter(workflows, .needsYou).map(\.id), ["failed", "waiting"])
		expectEqual(Model.filter(workflows, .waiting).map(\.id), ["waiting"])
		expectEqual(Model.filter(workflows, .running).map(\.id), ["running"])
		expectEqual(Model.filter(workflows, .all).count, 7, "all keeps stale workflows")

		let vc = Model.viewCounts(workflows)
		expectEqual(vc.all, 7, "viewCounts.all")
		expectEqual(vc.needsYou, 2, "viewCounts.needsYou")
		expectEqual(vc.waiting, 1, "viewCounts.waiting")
		expectEqual(vc.running, 1, "viewCounts.running")
	}

	runSuite("Model answer eligibility") {
		let idle = wf("idle", .done)
		expect(Model.canInput(idle), "idle can receive input")
		expect(Model.canFollowUp(idle), "idle can take a follow-up")

		let pendingAsk = Ask(id: "ask-1", questions: [singleQuestion])
		expect(!Model.canFollowUp(wf("asked", .needsInput, pending: [pendingAsk])), "pending ask blocks follow-up")
		expect(!Model.canFollowUp(wf("busy", .running)), "running blocks follow-up")
		expect(!Model.canFollowUp(wf("mute", .done, canInput: false)), "no capability blocks follow-up")
		expect(!Model.canFollowUp(wf("stale", .done, stale: true)), "stale blocks follow-up")
		expect(!Model.canInput(wf("stale", .done, stale: true)), "stale blocks input")
	}

	runSuite("Model first question") {
		let none = Model.firstQuestion(wf("empty", .running))
		expect(none.ask == nil, "no ask")
		expect(none.question == nil, "no question")
		expect(!none.several, "not several")

		let first = Ask(id: "ask-1", questions: [singleQuestion])
		let second = Ask(id: "ask-2", questions: [singleQuestion])
		let one = Model.firstQuestion(wf("one", .needsInput, pending: [first, second]))
		expectEqual(one.ask?.id ?? "", "ask-1", "first pending ask wins")
		expectEqual(one.question?.question ?? "", "Which database?", "single question is rendered")
		expect(!one.several, "single question is not several")

		let many = Ask(id: "ask-3", questions: [
			singleQuestion, AskQuestion(question: "Which region?")
		])
		let several = Model.firstQuestion(wf("many", .needsInput, pending: [many]))
		expect(several.question == nil, "several-question ask is answered in the terminal")
		expect(several.several, "several")
	}

	runSuite("Model togglePick") {
		expectEqual(Model.togglePick(["b"], "a", ["a", "b", "c"]), ["a", "b"])
		expectEqual(Model.togglePick(["a", "b"], "a", ["a", "b", "c"]), ["b"], "unpick")
		expectEqual(Model.togglePick(["c"], "a", ["a", "b", "c"]), ["a", "c"], "question order kept")
	}

	runSuite("Model clean") {
		expectEqual(Model.clean("safe \u{202E}text\u{00A0}after"), "safe text\u{00A0}after", "bidi override dropped, nbsp kept")
		expectEqual(Model.clean("nul\u{0000}gone"), "nulgone", "NUL dropped")
		expectEqual(Model.clean("tab\tand\nnewline"), "tab\tand\nnewline", "tab and newline kept")
		expectEqual(Model.clean(nil), "", "nil is empty")

		let long = String(repeating: "x", count: 400)
		let cleaned = Model.clean(long)
		expectEqual(cleaned.count, 300, "truncated to max")
		expect(cleaned.hasSuffix("…"), "truncation is marked")
		expectEqual(Model.clean(String(repeating: "x", count: 300)).count, 300, "exact max untouched")
	}

	runSuite("Model age") {
		let now = Date(timeIntervalSince1970: 1_800_000_000)
		let stamp = isoTimestamp.string(from: now)
		func at(_ seconds: Double) -> String { Model.age(stamp, now: now.addingTimeInterval(seconds)) }

		expectEqual(at(0), "now")
		expectEqual(at(59), "now", "under a minute")
		expectEqual(at(60), "1m", "one minute boundary")
		expectEqual(at(300), "5m")
		expectEqual(at(3599), "59m", "under an hour")
		expectEqual(at(3600), "1h", "one hour boundary")
		expectEqual(at(3 * 3600), "3h")
		expectEqual(at(86_399), "23h", "under a day")
		expectEqual(at(86_400), "1d", "one day boundary")
		expectEqual(at(2 * 86_400), "2d")
		expectEqual(at(-30), "now", "clock skew clamps to now")
		expectEqual(Model.age("yesterday", now: now), "", "unparseable is empty")
		expectEqual(Model.age(nil, now: now), "", "absent is empty")
	}

	runSuite("Model labels and paths") {
		expectEqual(Model.statusLabel(wf("a", .needsInput)), "needs input")
		expectEqual(Model.statusLabel(wf("b", .failed, stale: true)), "failed · stale")
		expectEqual(Model.tilde("/Users/amit/code", home: "/Users/amit"), "~/code")
		expectEqual(Model.tilde("/opt/elsewhere", home: "/Users/amit"), "/opt/elsewhere")
		expectEqual(Model.tilde("", home: "/Users/amit"), "")
	}

	runSuite("Model default view") {
		// Attention arrives: the panel leaves All so the cause is in front of
		// the user instead of buried in the full list.
		expectEqual(
			Model.defaultView([wf("done", .done), wf("waiting", .needsInput)], current: .all),
			.needsYou, "attention moves the default view off All")
		// Nothing needs you: All stays All.
		expectEqual(
			Model.defaultView([wf("done", .done), wf("busy", .running)], current: .all),
			.all, "no attention keeps All")
		// The user picked a view: their choice wins over the default.
		expectEqual(
			Model.defaultView([wf("waiting", .needsInput)], current: .running),
			.running, "an explicit view is never overridden")
		// Stale workflows cannot be acted on, so they do not move the view.
		expectEqual(
			Model.defaultView([wf("waiting", .needsInput, stale: true)], current: .all),
			.all, "stale attention does not move the view")
		// A stuck agent counts as attention too.
		expectEqual(
			Model.defaultView([wf("hung", .stuck)], current: .all),
			.needsYou, "stuck is attention")
	}
}
