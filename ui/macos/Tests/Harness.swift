// Harness.swift - a minimal test harness.
//
// CommandLineTools ships no XCTest, and SwiftPM is broken on this machine (see
// README.md), so the tests are plain Swift compiled together with Sources/Core
// by test.sh. Every test file defines run<Thing>Tests(); Tests/main.swift calls
// them all and turns the counters into an exit code.

import Foundation

private var tests = 0
private var failures = 0

/// runSuite groups related expectations under a printed heading. A thrown
/// error from the body counts as one failure, so tests can stay linear.
func runSuite(_ name: String, _ body: () throws -> Void) {
	print("- \(name)")
	do {
		try body()
	} catch {
		failures += 1
		print("FAIL \(name): threw \(error)")
	}
}

func expect(_ condition: Bool, _ message: String, file: String = #filePath, line: Int = #line) {
	tests += 1
	if !condition {
		failures += 1
		print("FAIL \(URL(fileURLWithPath: file).lastPathComponent):\(line): \(message)")
	}
}

func expectEqual<T: Equatable>(
	_ actual: T, _ expected: T, _ message: String = "",
	file: String = #filePath, line: Int = #line
) {
	let label = message.isEmpty ? "" : "\(message): "
	expect(actual == expected, "\(label)expected \(expected), got \(actual)", file: file, line: line)
}

func summary() -> (tests: Int, failures: Int) { (tests, failures) }

/// fixture reads Tests/fixtures/<name>.json, located from this source file so
/// the tests work whatever directory they are run from.
func fixture(_ name: String) -> Data {
	let dir = URL(fileURLWithPath: #filePath)
		.deletingLastPathComponent()
		.appendingPathComponent("fixtures")
	do {
		return try Data(contentsOf: dir.appendingPathComponent("\(name).json"))
	} catch {
		failures += 1
		print("FAIL fixture \(name).json: \(error)")
		return Data()
	}
}
