// ItermText.swift - typing text into a Claude Code session running in iTerm2.
//
// Claude Code is a TUI with no input API, but iTerm2 can type into any of its
// sessions through AppleScript (`write s text`). The hook reports the session
// (ITERM_SESSION_ID) through the workflow's `terminal`, and the app turns the
// user's follow-up into one keystroke line. Sending is text-then-newline: the
// same thing as typing in the terminal.

import Foundation

/// ItermTerminal is the daemon's `terminal` field for an iTerm2 session.
/// Mirrors internal/terminal.Terminal; only iterm2 carries a target the app
/// can type into, so anything else decodes but is never offered a send box.
struct ItermTerminal: Decodable, Equatable {
	let kind: String
	let address: String
	let target: String

	private enum CodingKeys: String, CodingKey {
		case kind, address, target
	}

	init(kind: String, address: String, target: String) {
		self.kind = kind
		self.address = address
		self.target = target
	}

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
		address = try c.decodeIfPresent(String.self, forKey: .address) ?? ""
		target = try c.decodeIfPresent(String.self, forKey: .target) ?? ""
	}
}

enum ItermText {
	/// script is the AppleScript that writes one line into the session.
	/// The session id arrives validated (no control characters) from the
	/// daemon; the text is escaped as an AppleScript string literal. The
	/// trailing return submits the line the way typing Enter would.
	/// ITERM_SESSION_ID is "w0t2p1:<UUID>" but iTerm's AppleScript `id` is
	/// the bare UUID, so the pane prefix is compared separately.
	static func script(sessionID: String, text: String) -> String {
		"""
		tell application "iTerm2"
			repeat with w in windows
				repeat with t in tabs of w
					repeat with s in sessions of t
						if (id of s as text) is \(appleScriptString(uuid(sessionID))) then
							write s text \(appleScriptString(text)) & return
							return
						end if
					end repeat
				end repeat
			end repeat
		end tell
		"""
	}

	/// uuid strips the pane prefix from an ITERM_SESSION_ID
	/// ("w0t2p1:809486BF…" → "809486BF…"): iTerm's AppleScript session id
	/// is the bare UUID. An id without a colon passes through unchanged.
	static func uuid(_ sessionID: String) -> String {
		guard let colon = sessionID.lastIndex(of: ":") else { return sessionID }
		return String(sessionID[sessionID.index(after: colon)...])
	}

	/// appleScriptString wraps s in quotes, escaping backslashes first, then
	/// double quotes; newlines become `return` concatenations because a
	/// literal newline would break the script line.
	static func appleScriptString(_ s: String) -> String {
		let escaped = s
			.replacingOccurrences(of: "\\", with: "\\\\")
			.replacingOccurrences(of: "\"", with: "\\\"")
			.replacingOccurrences(of: "\n", with: "\" & return & \"")
		return "\"\(escaped)\""
	}

	/// send runs the script. False when osascript is missing, fails, or
	/// iTerm2 answers an error (not running, session gone): all the same
	/// thing to the user — the text did not land.
	@discardableResult
	static func send(sessionID: String, text: String) -> Bool {
		let process = Process()
		process.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
		process.arguments = ["-e", script(sessionID: sessionID, text: text)]
		process.standardOutput = FileHandle.nullDevice
		process.standardError = FileHandle.nullDevice
		do {
			try process.run()
		} catch {
			return false
		}
		process.waitUntilExit()
		return process.terminationStatus == 0
	}
}
