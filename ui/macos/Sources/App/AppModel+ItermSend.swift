// AppModel+ItermSend.swift - the iTerm2 follow-up.
//
// Claude Code cannot receive through the daemon (observe-only), but a session
// the hook reported as running in iTerm2 can be typed into like a terminal.
// It lives in its own file to keep AppModel under the project's 300-line
// limit.

import Foundation

extension AppModel {
	/// itermSend types the text into the workflow's iTerm2 session and
	/// reports the outcome as card feedback. False when the workflow cannot
	/// be sent to this way, so the caller falls back to the daemon's send.
	func itermSend(_ workflow: Workflow, text: String) -> Bool {
		guard !Model.canFollowUp(workflow), Model.canItermSend(workflow),
			let terminal = workflow.terminal
		else { return false }
		beginAction(workflow.id)
		let id = workflow.id
		let sessionID = terminal.target
		// osascript waitUntilExit would park the main thread the same way the
		// daemon transport does, so it runs beside it.
		DispatchQueue.global(qos: .userInitiated).async { [weak self] in
			let ok = ItermText.send(sessionID: sessionID, text: text)
			DispatchQueue.main.async {
				self?.endAction(id, ok ? nil : "iTerm2 did not take it (not running? tab closed?)")
			}
		}
		return true
	}
}
