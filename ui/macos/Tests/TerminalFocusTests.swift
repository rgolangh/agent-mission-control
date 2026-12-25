// TerminalFocusTests.swift - which app the "jump to the agent" button brings
// forward. A workflow's pids run nearest-first (agent, shell, terminal), and
// helper processes in between are not somewhere the user can type.

import Foundation

private func app(_ pid: Int, _ name: String, regular: Bool = true) -> TerminalFocus.App {
	TerminalFocus.App(pid: pid, name: name, regular: regular)
}

/// lookup builds the injected process table: unknown pids answer nil, the way
/// NSRunningApplication(processIdentifier:) does for a dead process.
private func lookup(_ apps: [Int: TerminalFocus.App]) -> (Int) -> TerminalFocus.App? {
	{ apps[$0] }
}

func runTerminalFocusTests() {
	runSuite("Terminal focus picks the nearest regular app") {
		let chain = lookup([
			100: app(100, "opencode", regular: false),
			200: app(200, "zsh", regular: false),
			300: app(300, "Terminal"),
		])
		expectEqual(
			TerminalFocus.target(pids: [100, 200, 300], lookup: chain, ownPID: 1),
			.activate(pid: 300), "the terminal is three hops up")

		// Two candidates: the nearer one is the agent's own window.
		let nested = lookup([
			400: app(400, "tmux"),
			500: app(500, "iTerm2"),
		])
		expectEqual(
			TerminalFocus.target(pids: [400, 500], lookup: nested, ownPID: 1),
			.activate(pid: 400), "nearest wins")

		// A terminal straight away: no walking needed.
		expectEqual(
			TerminalFocus.target(pids: [300], lookup: chain, ownPID: 1),
			.activate(pid: 300))
	}

	runSuite("Terminal focus finds nothing") {
		expectEqual(
			TerminalFocus.target(pids: [], lookup: lookup([:]), ownPID: 1),
			.none, "no chain")
		expectEqual(
			TerminalFocus.target(pids: [7, 8, 9], lookup: lookup([:]), ownPID: 1),
			.none, "every pid is gone")

		let background = lookup([
			100: app(100, "opencode", regular: false),
			200: app(200, "launchd-helper", regular: false),
		])
		expectEqual(
			TerminalFocus.target(pids: [100, 200], lookup: background, ownPID: 1),
			.none, "helpers only: nowhere to type")
	}

	runSuite("Terminal focus never targets the panel itself") {
		let chain = lookup([
			600: app(600, "Agent Mission Control"),
			700: app(700, "Terminal"),
		])
		expectEqual(
			TerminalFocus.target(pids: [600], lookup: chain, ownPID: 600),
			.none, "the app's own pid is not a target")
		expectEqual(
			TerminalFocus.target(pids: [600, 700], lookup: chain, ownPID: 600),
			.activate(pid: 700), "the next one up still is")
	}

	runSuite("Activating an unknown pid fails quietly") {
		expectEqual(TerminalFocus.activate(pid: 999_999_999), false, "no such process")
		expectEqual(TerminalFocus.activate(pid: 0), false, "pid 0 is the kernel")
	}

	runSuite("Focus feedback explains what went wrong") {
		let terminal = lookup([300: app(300, "Terminal")])
		let background = lookup([
			100: app(100, "claude", regular: false),
			200: app(200, "Orca Agents", regular: false),
		])

		// Success needs no feedback.
		expectEqual(
			TerminalFocus.explain(
				pids: [100, 300], lookup: terminal, ownPID: 1, activationFailed: false),
			nil, "focused: nothing to say")

		// No pids at all: the source never reported a process chain.
		expectEqual(
			TerminalFocus.explain(
				pids: [], lookup: terminal, ownPID: 1, activationFailed: false),
			"no terminal to focus", "empty chain")

		// A chain that exists but ends in helper processes: the agent runs
		// under a background host (Orca's terminal daemon), so there is no
		// window anywhere in the chain.
		expectEqual(
			TerminalFocus.explain(
				pids: [100, 200], lookup: background, ownPID: 1, activationFailed: false),
			"agent runs in a background host — no terminal window to focus",
			"helpers only")

		// A target that was there at poll time but failed to activate.
		expectEqual(
			TerminalFocus.explain(
				pids: [100, 300], lookup: terminal, ownPID: 1, activationFailed: true),
			"that terminal is gone", "activation failed")
	}
}
