// RuntimePathsTests.swift - where the app looks for the daemon's runtime
// directory and token, and how it decides whether the daemon is installed.

import Foundation

private let home = URL(fileURLWithPath: "/Users/test")

private var launchAgentPlist: URL { Launchd.plistURL(home: home) }

private func plistData(_ environment: [String: String]) -> Data {
	let body: [String: Any] = [
		"Label": Launchd.label,
		"EnvironmentVariables": environment,
	]
	return (try? PropertyListSerialization.data(
		fromPropertyList: body, format: .xml, options: 0)) ?? Data()
}

func runRuntimePathsTests() {
	runSuite("Runtime directory from the process environment") {
		let paths = RuntimeDirectory.resolve(
			environment: ["XDG_RUNTIME_DIR": "/x"], home: home,
			plist: launchAgentPlist, readData: { _ in nil })
		expectEqual(paths.tokenURL.path, "/x/agent-mission-control/token")
		expectEqual(paths.socketURL.path, "/x/agent-mission-control/api.sock")
	}

	runSuite("Runtime directory from the LaunchAgent plist") {
		let data = plistData(["XDG_RUNTIME_DIR": "/p"])
		let paths = RuntimeDirectory.resolve(
			environment: [:], home: home, plist: launchAgentPlist,
			readData: { url in url == launchAgentPlist ? data : nil })
		expectEqual(paths.tokenURL.path, "/p/agent-mission-control/token", "plist env")

		// The process environment wins: it is what the daemon reads when the
		// user runs `amc` by hand.
		let both = RuntimeDirectory.resolve(
			environment: ["XDG_RUNTIME_DIR": "/x"], home: home,
			plist: launchAgentPlist, readData: { _ in data })
		expectEqual(both.tokenURL.path, "/x/agent-mission-control/token", "env wins")
	}

	runSuite("Runtime directory fallback") {
		let paths = RuntimeDirectory.resolve(
			environment: [:], home: home, plist: launchAgentPlist,
			readData: { _ in plistData([:]) })
		expectEqual(
			paths.tokenURL.path, "/Users/test/Library/Caches/agent-mission-control/run/token")
		expectEqual(
			paths.socketURL.path, "/Users/test/Library/Caches/agent-mission-control/run/api.sock")

		// A plist that is not a plist at all must not break the fallback.
		let garbage = RuntimeDirectory.resolve(
			environment: [:], home: home, plist: launchAgentPlist,
			readData: { _ in Data("not a plist".utf8) })
		expectEqual(
			garbage.tokenURL.path, "/Users/test/Library/Caches/agent-mission-control/run/token")
	}

	runSuite("Token file permissions") {
		let dir = FileManager.default.temporaryDirectory
			.appendingPathComponent("amc-token-\(UUID().uuidString)")
		try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
		defer { try? FileManager.default.removeItem(at: dir) }
		let token = dir.appendingPathComponent("token")

		try Data("secret\n\n ".utf8).write(to: token)
		try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: token.path)
		expectEqual(TokenFile.read(token), .success("secret"), "private token is read and trimmed")

		try FileManager.default.setAttributes([.posixPermissions: 0o644], ofItemAtPath: token.path)
		expectEqual(TokenFile.read(token), .failure(.insecure(0o644)), "world-readable token refused")

		try FileManager.default.setAttributes([.posixPermissions: 0o640], ofItemAtPath: token.path)
		expectEqual(TokenFile.read(token), .failure(.insecure(0o640)), "group-readable token refused")

		let missing = dir.appendingPathComponent("absent")
		expectEqual(TokenFile.read(missing), .failure(.missing))
	}

	runSuite("Install probe") {
		let paths = RuntimePaths(runtimeDir: URL(fileURLWithPath: "/tmp/rt/agent-mission-control"))
		let nothing: (String) -> Bool = { _ in false }

		let bare = Probe.run(
			environment: [:], home: home, paths: paths, fileExists: nothing)
		expect(!bare.installed, "no amc anywhere")
		expect(!bare.unit, "no launch agent")
		expect(!bare.socket, "no socket")

		let onPath = Probe.run(
			environment: ["PATH": "/usr/bin:/opt/custom/bin"], home: home, paths: paths,
			fileExists: { $0 == "/opt/custom/bin/amc" })
		expect(onPath.installed, "amc on PATH")

		let homebrew = Probe.run(
			environment: [:], home: home, paths: paths,
			fileExists: { $0 == "/opt/homebrew/bin/amc" })
		expect(homebrew.installed, "amc in /opt/homebrew/bin")

		let local = Probe.run(
			environment: [:], home: home, paths: paths,
			fileExists: { $0 == "/Users/test/.local/bin/amc" })
		expect(local.installed, "amc in ~/.local/bin")

		let loaded = Probe.run(
			environment: [:], home: home, paths: paths,
			fileExists: {
				$0 == Launchd.plistURL(home: home).path || $0 == "/tmp/rt/agent-mission-control/api.sock"
			})
		expect(loaded.unit, "launch agent found")
		expect(loaded.socket, "socket found")
	}
}
