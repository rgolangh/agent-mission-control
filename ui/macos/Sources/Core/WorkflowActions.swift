// WorkflowActions.swift - the only place that turns a tap in the panel into a
// request. Mirrors ui/gnome/app.js and ui/omarchy/Api.qml: the path holds the
// workflow's source id (percent-encoded), and the body carries exactly the
// fields the daemon knows - it decodes with DisallowUnknownFields, so an extra
// key fails the whole request.
//
// Every action polls afterwards: the daemon's answer is what the panel shows,
// not an assumption about what the answer did.

import Foundation

struct WorkflowActions {
	struct Outcome: Equatable {
		let ok: Bool
		/// message is the daemon's own error text, or a sentence about why
		/// nothing answered; empty when the action succeeded.
		let message: String
	}

	let client: Posting
	let refresh: () -> Void

	/// answer replies to a single-choice question ("Yes", "2", a typed line).
	func answer(_ workflow: Workflow, askID: String, choice: String) -> Outcome {
		dispatch(workflow, "answer", JSONBody.answer(askID: askID, choice: choice))
	}

	/// answerMulti replies to a multi-select question; the daemon wants the
	/// picks nested in an array of answers, one entry per question.
	func answerMulti(_ workflow: Workflow, askID: String, picks: [String]) -> Outcome {
		dispatch(workflow, "answer", JSONBody.answerMulti(askID: askID, picks: picks))
	}

	/// send types a follow-up into an idle agent.
	func send(_ workflow: Workflow, text: String) -> Outcome {
		dispatch(workflow, "send", JSONBody.followUp(text: text))
	}

	private func dispatch(_ workflow: Workflow, _ verb: String, _ body: Data) -> Outcome {
		let path = "/workflows/\(Client.encodeRef(workflow.sourceID))/\(verb)"
		let result = client.post(path, body: body)
		refresh()
		return outcome(result)
	}

	private func outcome(_ result: CallResult) -> Outcome {
		if result.status == 0 {
			return Outcome(ok: false, message: "daemon unreachable")
		}
		if (200...299).contains(result.status) {
			return Outcome(ok: true, message: "")
		}
		return Outcome(ok: false, message: errorMessage(result.body))
	}

	/// errorMessage is the daemon's `{"error": ...}` text, or "" when the body
	/// is something else - a proxy's HTML error page says nothing useful.
	private func errorMessage(_ body: Data?) -> String {
		guard let body,
			let failure = try? JSONDecoder().decode(Failure.self, from: body)
		else { return "" }
		return failure.error
	}

	private struct Failure: Decodable {
		let error: String
	}
}

/// JSONBody writes the three request bodies by hand. The key set is fixed and
/// tiny, and writing them literally keeps the key order exact (sortedKeys
/// would put `answers` before `ask_id`); each value is still quoted by
/// JSONEncoder, so escaping matches what the daemon expects.
private enum JSONBody {
	static func answer(askID: String, choice: String) -> Data {
		Data("{\"ask_id\":\(quote(askID)),\"choice\":\(quote(choice))}".utf8)
	}

	static func answerMulti(askID: String, picks: [String]) -> Data {
		let list = picks.map(quote).joined(separator: ",")
		return Data("{\"ask_id\":\(quote(askID)),\"answers\":[[\(list)]]}".utf8)
	}

	static func followUp(text: String) -> Data {
		Data("{\"text\":\(quote(text))}".utf8)
	}

	/// quote renders one value as a JSON string literal, escaping quotes,
	/// backslashes and control characters the way JSONEncoder does.
	private static func quote(_ value: String) -> String {
		guard let data = try? JSONEncoder().encode(value) else { return "\"\"" }
		return String(decoding: data, as: UTF8.self)
	}
}
