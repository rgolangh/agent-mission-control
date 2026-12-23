// RuntimePaths.swift - where the daemon keeps its runtime files, and how the
// app decides whether it is installed at all.
//
// Mirrors internal/paths (the daemon's side) and ui/gnome/client.js (the
// probe). Everything is injectable so the tests never read the real home: the
// panel is run by a user whose daemon may be anywhere.

import Foundation

/// Launchd names the daemon's job: the plist's file name and the target of
/// every launchctl command. Same as internal/install.LaunchdLabel.
enum Launchd {
	static let label = "io.github.rgolangh.agent-mission-control"
	static let releases = "https://github.com/rgolangh/agent-mission-control/releases"

	/// plistURL is the LaunchAgent `amc install` writes.
	static func plistURL(home: URL) -> URL {
		home.appendingPathComponent("Library/LaunchAgents/\(label).plist")
	}

	/// logURL is where the plist sends the daemon's stdout and stderr.
	static func logURL(home: URL) -> URL {
		home.appendingPathComponent("Library/Logs/agent-mission-control.log")
	}

	static func domain(uid: Int) -> String { "gui/\(uid)" }
}

struct RuntimePaths: Equatable {
	let runtimeDir: URL

	var tokenURL: URL { runtimeDir.appendingPathComponent("token") }
	var socketURL: URL { runtimeDir.appendingPathComponent("api.sock") }
}

enum RuntimeDirectory {
	/// resolve finds the runtime directory the way the daemon does: the
	/// process environment first, then the LaunchAgent's baked-in
	/// XDG_RUNTIME_DIR (the app does not inherit it - launchd sets it only for
	/// the job), then the per-user cache directory.
	static func resolve(
		environment: [String: String],
		home: URL,
		plist: URL,
		readData: (URL) -> Data?
	) -> RuntimePaths {
		if let xdg = nonEmpty(environment["XDG_RUNTIME_DIR"]) {
			return RuntimePaths(runtimeDir: runtimeRoot(xdg).appendingPathComponent("agent-mission-control"))
		}
		if let data = readData(plist),
			let xdg = nonEmpty(plistEnvironment(data)?["XDG_RUNTIME_DIR"]) {
			return RuntimePaths(runtimeDir: runtimeRoot(xdg).appendingPathComponent("agent-mission-control"))
		}
		return RuntimePaths(
			runtimeDir: home.appendingPathComponent("Library/Caches/agent-mission-control/run"))
	}

	/// current is resolve() with the real process environment and disk.
	static func current(
		environment: [String: String] = ProcessInfo.processInfo.environment,
		home: URL = FileManager.default.homeDirectoryForCurrentUser
	) -> RuntimePaths {
		resolve(
			environment: environment, home: home, plist: Launchd.plistURL(home: home),
			readData: { try? Data(contentsOf: $0) })
	}

	private static func runtimeRoot(_ xdg: String) -> URL {
		URL(fileURLWithPath: xdg, isDirectory: true)
	}

	/// plistEnvironment reads the LaunchAgent's EnvironmentVariables.
	static func plistEnvironment(_ data: Data) -> [String: String]? {
		guard
			let plist = try? PropertyListSerialization.propertyList(
				from: data, options: [], format: nil) as? [String: Any],
			let env = plist["EnvironmentVariables"] as? [String: String]
		else { return nil }
		return env
	}

	private static func nonEmpty(_ value: String?) -> String? {
		guard let value, !value.isEmpty else { return nil }
		return value
	}
}

/// TokenFile reads the bearer token the daemon requires on its TCP port, with
/// the same guard as internal/paths.ReadSecret: a token others could read is
/// ignored rather than trusted.
enum TokenFile {
	enum ReadError: Error, Equatable {
		case missing
		/// insecure carries the mode the file has (e.g. 0644).
		case insecure(Int)
		case unreadable
	}

	static func read(_ url: URL) -> Result<String, ReadError> {
		let path = url.path
		guard let attributes = try? FileManager.default.attributesOfItem(atPath: path) else {
			return .failure(.missing)
		}
		let mode = (attributes[.posixPermissions] as? NSNumber)?.intValue ?? 0
		if mode & 0o077 != 0 { return .failure(.insecure(mode)) }
		guard let data = try? Data(contentsOf: url) else { return .failure(.unreadable) }
		return .success(trimTrailing(String(decoding: data, as: UTF8.self)))
	}

	/// trimTrailing drops the newline the daemon leaves on the file.
	private static func trimTrailing(_ s: String) -> String {
		var end = s.endIndex
		while end > s.startIndex {
			let previous = s.index(before: end)
			let c = s[previous]
			guard c == "\n" || c == "\r" || c == " " else { break }
			end = previous
		}
		return String(s[s.startIndex..<end])
	}
}

/// InstallProbe is what the app can see from disk about the daemon's setup.
struct InstallProbe: Equatable {
	let installed: Bool
	let unit: Bool
	let socket: Bool
}

enum Probe {
	/// run looks for an `amc` binary, its LaunchAgent and the daemon's socket.
	/// The binary is usually on PATH, but a Finder-launched app inherits only
	/// the login environment, so the usual install locations are checked too.
	static func run(
		environment: [String: String],
		home: URL,
		paths: RuntimePaths,
		fileExists: (String) -> Bool = { FileManager.default.fileExists(atPath: $0) }
	) -> InstallProbe {
		InstallProbe(
			installed: binaryFound(environment: environment, home: home, fileExists: fileExists),
			unit: fileExists(Launchd.plistURL(home: home).path),
			socket: fileExists(paths.socketURL.path))
	}

	private static func binaryFound(
		environment: [String: String], home: URL, fileExists: (String) -> Bool
	) -> Bool {
		let onPath = (environment["PATH"] ?? "")
			.split(separator: ":")
			.map { URL(fileURLWithPath: String($0), isDirectory: true).appendingPathComponent("amc").path }
		let fixed = [
			home.appendingPathComponent(".local/bin/amc").path,
			"/opt/homebrew/bin/amc",
			"/usr/local/bin/amc",
		]
		return (onPath + fixed).contains(where: fileExists)
	}
}
