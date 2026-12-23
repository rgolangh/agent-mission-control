// ItermTextTests.swift - the AppleScript the panel sends keystrokes with, and
// when a card may offer a send box at all.
//
// The script itself is only ever built from a validated session id and
// user-typed text; the escaping rules here are what keep quotes, backslashes
// and newlines from breaking out of the AppleScript string literal.

import Foundation

private func itermWF(
	_ id: String, _ status: WorkflowStatus, terminal: ItermTerminal? = nil,
	stale: Bool = false, pending: [Ask] = [], canInput: Bool = false
) -> Workflow {
	Workflow(
		id: id, status: status, canReceiveInput: canInput, pending: pending,
		stale: stale, terminal: terminal)
}

func runItermTextTests() {
	runSuite("ItermText script generation") {
		let script = ItermText.script(sessionID: "w0t2p1:809486BF", text: "next step")
		expectEqual(
			script.contains("if (id of s as text) is \"809486BF\""),
			true, "the script matches the bare UUID, not the pane-prefixed id")
		expectEqual(ItermText.uuid("w0t2p1:809486BF"), "809486BF", "uuid strips the prefix")
		expectEqual(ItermText.uuid("809486BF"), "809486BF", "uuid passes a bare id through")
		expectEqual(
			script.contains("write s text \"next step\" & return"),
			true, "the text plus a return submits the line")

		let quoted = ItermText.script(sessionID: "w0t2p1:809486BF", text: "say \"hi\"")
		expectEqual(quoted.contains("say \\\"hi\\\""), true, "quotes are escaped")

		let backslash = ItermText.script(sessionID: "w0t2p1:809486BF", text: "a\\b")
		expectEqual(backslash.contains("a\\\\b"), true, "backslashes are escaped")

		let multiline = ItermText.script(sessionID: "w0t2p1:809486BF", text: "one\ntwo")
		expectEqual(multiline.contains("one\\ntwo") || multiline.contains("\" & return & \""),
			true, "newlines do not break the literal")
	}

	runSuite("Model.canItermSend") {
		let t = ItermTerminal(kind: "iterm2", address: "", target: "w0t2p1:ABC")
		let kitty = ItermTerminal(kind: "kitty", address: "unix:/tmp/k", target: "7")

		expectEqual(Model.canItermSend(itermWF("a", .done, terminal: t)), true, "idle iTerm session")
		expectEqual(Model.canItermSend(itermWF("b", .done, terminal: nil)), false, "no terminal")
		expectEqual(Model.canItermSend(itermWF("c", .running, terminal: t)), false, "running")
		expectEqual(Model.canItermSend(itermWF("d", .done, terminal: t, stale: true)), false, "stale")
		expectEqual(Model.canItermSend(itermWF("e", .done, terminal: t, pending: [Ask(id: "1", questions: [singleQ])])), false, "an ask is pending: answer it, don't talk over it")
		expectEqual(Model.canItermSend(itermWF("f", .done, terminal: kitty)), false, "kitty is not typable here")
	}

	runSuite("Workflow decodes the terminal") {
		let body = """
		{"workflows":[{"id":"x","adapter":"claude-code","source_id":"x","status":"done",
		"message":"","title":"","location":"","capabilities":{"can_receive_input":false},
		"pending":[],"stale":false,"terminal":{"kind":"iterm2","address":"","target":"w0t2p1:ABC"}}]}
		"""
		let decoded = try JSONDecoder().decode(WorkflowsResponse.self, from: Data(body.utf8))
		expectEqual(decoded.workflows.first?.terminal?.kind, "iterm2", "terminal kind")
		expectEqual(decoded.workflows.first?.terminal?.target, "w0t2p1:ABC", "terminal target")
	}
}

private let singleQ = AskQuestion(question: "Which database?")
