// WorkflowActionsTests.swift - the requests the panel sends when the user
// answers an ask or types a follow-up. The bodies must carry no keys the
// daemon does not know: it rejects unknown fields.

import Foundation

final class RecordingPoster: Posting {
	var status = 200
	var responseBody: Data?
	private(set) var calls: [(path: String, body: Data)] = []

	func post(_ path: String, body: Data) -> CallResult {
		calls.append((path, body))
		return CallResult(status: status, body: responseBody, tokenPresent: true)
	}
}

private func workflow(_ sourceID: String) -> Workflow {
	Workflow(id: "abcdef-0000", adapter: "opencode", sourceID: sourceID, status: .needsInput)
}

private func bodyText(_ data: Data) -> String {
	String(decoding: data, as: UTF8.self)
}

func runWorkflowActionsTests() {
	runSuite("Answer bodies") {
		let poster = RecordingPoster()
		var refreshes = 0
		let actions = WorkflowActions(client: poster, refresh: { refreshes += 1 })

		let single = actions.answer(workflow("abcdef"), askID: "a1", choice: "Yes")
		expectEqual(single, WorkflowActions.Outcome(ok: true, message: ""))
		expectEqual(poster.calls.count, 1)
		expectEqual(poster.calls[0].path, "/workflows/abcdef/answer")
		expectEqual(bodyText(poster.calls[0].body), #"{"ask_id":"a1","choice":"Yes"}"#)

		let multi = actions.answerMulti(workflow("abcdef"), askID: "a1", picks: ["Red", "Blue"])
		expectEqual(multi.ok, true)
		expectEqual(poster.calls[1].path, "/workflows/abcdef/answer")
		expectEqual(bodyText(poster.calls[1].body), #"{"ask_id":"a1","answers":[["Red","Blue"]]}"#)

		let sent = actions.send(workflow("abcdef"), text: "go on")
		expectEqual(sent.ok, true)
		expectEqual(poster.calls[2].path, "/workflows/abcdef/send")
		expectEqual(bodyText(poster.calls[2].body), #"{"text":"go on"}"#)

		expectEqual(refreshes, 3, "every action refreshes")
	}

	runSuite("Answer paths use the encoded source id") {
		let poster = RecordingPoster()
		let actions = WorkflowActions(client: poster, refresh: {})
		_ = actions.answer(workflow("sess/1"), askID: "a1", choice: "Yes")
		expectEqual(poster.calls[0].path, "/workflows/sess%2F1/answer", "slash encoded")

		let colon = Workflow(id: "x", sourceID: "ses:1", status: .needsInput)
		_ = actions.send(colon, text: "hi")
		expectEqual(poster.calls[1].path, "/workflows/ses%3A1/send", "source id, not id, in the path")
	}

	runSuite("Answer failures") {
		let poster = RecordingPoster()
		poster.status = 500
		poster.responseBody = Data(#"{"error":"ask already answered"}"#.utf8)
		let actions = WorkflowActions(client: poster, refresh: {})

		let refused = actions.answer(workflow("abcdef"), askID: "a1", choice: "Yes")
		expectEqual(refused, WorkflowActions.Outcome(ok: false, message: "ask already answered"))

		poster.status = 0
		poster.responseBody = nil
		let offline = actions.send(workflow("abcdef"), text: "hi")
		expectEqual(offline, WorkflowActions.Outcome(ok: false, message: "daemon unreachable"))

		poster.status = 409
		let unknown = actions.send(workflow("abcdef"), text: "hi")
		expectEqual(unknown, WorkflowActions.Outcome(ok: false, message: ""), "no error body, no message")
	}
}
