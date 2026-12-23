// DownView.swift - the panel when the daemon does not answer.
//
// The summary and hint come from Core's DaemonState table (the same wording as
// the Omarchy panel); the one action is Core's DaemonAction, run through
// DaemonActionRunner. Commands are argv arrays from DaemonCommands and go to
// Process without a shell, so nothing in them is word-split or expanded.

import AppKit
import SwiftUI

struct DownView: View {
	@ObservedObject var model: AppModel

	var body: some View {
		VStack(alignment: .leading, spacing: 7) {
			HStack(alignment: .firstTextBaseline, spacing: 5) {
				Image(systemName: "exclamationmark.triangle.fill")
					.foregroundStyle(.red)
				Text(model.daemonState.summary)
					.font(.callout.weight(.semibold))
					.lineLimit(2)
			}
			// Selectable monospaced text: the hint is a command to copy.
			Text(model.daemonState.hint)
				.font(.system(.caption2, design: .monospaced))
				.foregroundStyle(.secondary)
				.textSelection(.enabled)
				.fixedSize(horizontal: false, vertical: true)
			if let action = model.daemonState.action {
				HStack(spacing: 6) {
					Button(action.label) { model.runDaemonAction(action) }
						.disabled(model.downBusy)
					if model.downBusy {
						ProgressView().controlSize(.small)
					}
				}
			}
			if let feedback = model.downFeedback {
				Text(feedback)
					.font(.caption2)
					.foregroundStyle(.secondary)
					.textSelection(.enabled)
					.fixedSize(horizontal: false, vertical: true)
			}
		}
		.padding(10)
		.frame(maxWidth: .infinity, alignment: .leading)
		.background(RoundedRectangle(cornerRadius: 8).fill(Color.red.opacity(0.08)))
	}
}

/// ProcessCommands is CommandRunning over Process: one fixed argv, stderr kept
/// for the panel. launchctl is quick, so this waits on the main thread; the
/// alternative (a thread hop) would make the button's result arrive later than
/// the re-poll that follows it.
struct ProcessCommands: CommandRunning {
	func run(_ argv: [String]) -> Result<Void, Error> {
		guard !argv.isEmpty else { return .failure(CommandError.failed(status: -1, message: "")) }
		let process = Process()
		process.executableURL = URL(fileURLWithPath: "/usr/bin/env")
		process.arguments = argv
		let errors = Pipe()
		process.standardError = errors
		// Not a pipe: nothing reads stdout, and an unread pipe whose buffer fills
		// would block the command.
		process.standardOutput = FileHandle.nullDevice
		do {
			try process.run()
		} catch {
			return .failure(error)
		}
		// Drain stderr before waiting: the same buffer limit blocks a command
		// that writes more than the pipe holds, and the read returns once it
		// exits.
		let data = errors.fileHandleForReading.readDataToEndOfFile()
		process.waitUntilExit()
		guard process.terminationStatus != 0 else { return .success(()) }
		let text = String(data: data, encoding: .utf8)?
			.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
		return .failure(CommandError.failed(status: process.terminationStatus, message: text))
	}
}

/// CommandError carries what the command said, which is what the card shows.
enum CommandError: Error, LocalizedError, Equatable {
	case failed(status: Int32, message: String)

	var errorDescription: String? {
		switch self {
		case .failed(let status, let message):
			let exit = status < 0 ? "failed" : "exit \(status)"
			return message.isEmpty ? exit : "\(message) (\(exit))"
		}
	}
}
