// AppEnvironment.swift - where the daemon is, and how to talk to it.
//
// Split from AppModel.swift: both the app scene and the diagnostics modes
// (--print-state, --render-panel) build one, so it is the shared description
// of the machine the app runs on, not part of the model.

import Foundation

struct AppEnvironment {
	let baseURL: URL
	let home: String
	let paths: RuntimePaths
	let context: DaemonContext
	let client: Client

	static func live(baseURL: URL) -> AppEnvironment {
		let home = FileManager.default.homeDirectoryForCurrentUser
		let paths = RuntimeDirectory.current()
		let context = DaemonContext(
			url: baseURL.absoluteString,
			tokenPath: paths.tokenURL.path,
			plistPath: Launchd.plistURL(home: home).path,
			logPath: Launchd.logURL(home: home).path,
			uid: Int(getuid()))
		return AppEnvironment(
			baseURL: baseURL, home: home.path, paths: paths, context: context,
			client: Client(baseURL: baseURL, tokenPath: paths.tokenURL))
	}

	/// makePoller builds a poller over `source` (the client by default) with the
	/// real disk probe.
	func makePoller(source: WorkflowSource? = nil) -> Poller {
		let home = URL(fileURLWithPath: home, isDirectory: true)
		return Poller(
			source: source ?? client, context: context,
			probe: {
				Probe.run(
					environment: ProcessInfo.processInfo.environment, home: home, paths: paths)
			})
	}
}
