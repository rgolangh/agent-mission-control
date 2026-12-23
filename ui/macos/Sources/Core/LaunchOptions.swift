// LaunchOptions.swift - what the binary was asked to do.
//
// Opening the bundle from Finder passes an argument of Apple's own
// (`-psn_<n>`), so anything unrecognised is ignored rather than fatal; the
// diagnostics flags are the way a terminal (or CI) asks the same binary what
// the panel would show, without a daemon of its own.

import Foundation

struct LaunchOptions: Equatable {
	enum Mode: Equatable {
		/// app runs the menu-bar item.
		case app
		/// printState polls once and prints what the panel would show.
		case printState
		/// renderPanel writes a PNG of the panel for evidence.
		case renderPanel(path: String)
	}

	let mode: Mode
	let baseURL: URL
	/// fixture is a saved /workflows body: it replaces the daemon entirely.
	let fixture: String?

	/// defaultBaseURL is where the daemon listens unless told otherwise.
	static let defaultBaseURL = URL(string: "http://127.0.0.1:4200")!

	/// parse reads the arguments and the environment. `--url` wins over
	/// AMC_URL: the flag is what a test harness sets, the variable what a
	/// shell session keeps.
	static func parse(_ arguments: [String], environment: [String: String]) -> LaunchOptions {
		var mode = Mode.app
		var urlFlag: String?
		var fixture: String?

		var index = 0
		while index < arguments.count {
			let argument = arguments[index]
			switch argument {
			case "--print-state":
				mode = .printState
			case "--render-panel":
				if let path = value(after: index, in: arguments) {
					mode = .renderPanel(path: path)
					index += 1
				}
			case "--url":
				if let value = value(after: index, in: arguments) {
					urlFlag = value
					index += 1
				}
			case "--fixture":
				if let value = value(after: index, in: arguments) {
					fixture = value
					index += 1
				}
			default:
				break
			}
			index += 1
		}

		// The address is a diagnostics override only: the menu-bar app always
		// talks to the daemon's default port, because the bearer token goes
		// with every request and an inherited AMC_URL must not redirect it.
		let address =
			mode == .app
			? nil : usableURL(urlFlag) ?? usableURL(environment["AMC_URL"])
		return LaunchOptions(
			mode: mode, baseURL: address ?? defaultBaseURL, fixture: fixture)
	}

	/// value is the next argument, when it is a value and not another flag.
	private static func value(after index: Int, in arguments: [String]) -> String? {
		let next = index + 1
		guard next < arguments.count else { return nil }
		let candidate = arguments[next]
		guard !candidate.hasPrefix("-"), !candidate.isEmpty else { return nil }
		return candidate
	}

	/// usableURL accepts only an http(s) address on the loopback interface: a
	/// typo must fall back to the daemon's default, and the bearer token must
	/// never be sent to another machine.
	static func usableURL(_ raw: String?) -> URL? {
		guard let raw, let url = URL(string: raw), let scheme = url.scheme,
			scheme == "http" || scheme == "https", let host = url.host, isLoopback(host)
		else { return nil }
		return url
	}

	/// isLoopback accepts localhost, ::1 and 127.0.0.0/8.
	static func isLoopback(_ host: String) -> Bool {
		let name = host.lowercased()
		if name == "localhost" || name == "::1" { return true }
		let parts = name.split(separator: ".", omittingEmptySubsequences: false)
		return parts.count == 4 && parts[0] == "127" && parts.allSatisfy {
			!$0.isEmpty && UInt8($0) != nil
		}
	}
}
