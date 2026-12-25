// AppMain.swift - the binary's entry point, the menu-bar scene, and the two
// headless modes.
//
// Entry is not the App: an App's main() cannot be intercepted from inside, so
// the diagnostics flags are decided before SwiftUI is ever started. That is
// what makes `--print-state` usable in CI and by spec-verify, with no window,
// no run loop and no daemon of its own.

import AppKit
import SwiftUI

@main
enum Entry {
	@MainActor
	static func main() {
		let options = LaunchOptions.parse(
			Array(CommandLine.arguments.dropFirst()),
			environment: ProcessInfo.processInfo.environment)
		switch options.mode {
		case .app:
			AMCApp.main()
		case .printState:
			exit(PrintState.run(options))
		case .renderPanel(let path):
			exit(RenderPanel.run(options, path: path))
		}
	}
}

struct AMCApp: App {
	@StateObject private var model = AppModel()

	var body: some Scene {
		MenuBarExtra {
			MenuPanel(model: model)
		} label: {
			// The label is installed when the item appears - before the panel
			// is ever opened - so polling starts even if nobody opens it.
			StatusIcon(model: model).onAppear { model.start() }
		}
		.menuBarExtraStyle(.window)
	}
}

/// PrintState is `--print-state`: poll once, print, exit. Exit 0 means the
/// daemon answered (or a fixture stood in for it).
enum PrintState {
	static func run(_ options: LaunchOptions) -> Int32 {
		let environment = AppEnvironment.live(baseURL: options.baseURL)
		guard let source = makeSource(options, environment: environment) else {
			return 2
		}
		let poller = environment.makePoller(source: source)
		poller.refresh()
		print(Diagnostics.text(state: poller.daemonState, workflows: poller.workflows))
		return poller.reachable ? 0 : 1
	}
}

/// RenderPanel is `--render-panel <png>`: draw the snapshot of the panel for
/// evidence. It is not the product UI - ScrollView and the controls render
/// blank under ImageRenderer - so it draws PanelSnapshot instead.
enum RenderPanel {
	@MainActor
	static func run(_ options: LaunchOptions, path: String) -> Int32 {
		// Without a fixture this draws the live daemon (or its down state):
		// passing nil here made the documented `--render-panel` command fail
		// with exit 2 whenever no fixture was given.
		let environment = AppEnvironment.live(baseURL: options.baseURL)
		guard let source = makeSource(options, environment: environment) else { return 2 }
		let model = AppModel(baseURL: options.baseURL, source: source)
		model.poll()

		// ImageRenderer drives AppKit; a plain CLI process has no NSApplication
		// yet, and colours such as .windowBackgroundColor need one.
		_ = NSApplication.shared
		let renderer = ImageRenderer(content: PanelSnapshot(model: model))
		renderer.scale = 2
		guard let image = renderer.cgImage else {
			FileHandle.standardError.write(Data("--render-panel: nothing rendered\n".utf8))
			return 2
		}
		let png = NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:])
		guard let png else {
			FileHandle.standardError.write(Data("--render-panel: PNG encoding failed\n".utf8))
			return 2
		}
		do {
			try png.write(to: URL(fileURLWithPath: path))
		} catch {
			FileHandle.standardError.write(Data("--render-panel: \(error)\n".utf8))
			return 2
		}
		print(path)
		return 0
	}
}

/// makeSource returns the `--fixture` file when one was given (nil means the
/// file could not be read, already reported), else the live daemon client -
/// or nil when there is no environment to build one from.
private func makeSource(_ options: LaunchOptions, environment: AppEnvironment?) -> WorkflowSource? {
	guard let fixture = options.fixture else {
		return environment?.client
	}
	guard let loaded = FixtureSource(path: fixture) else {
		FileHandle.standardError.write(Data("cannot read \(fixture)\n".utf8))
		return nil
	}
	return loaded
}

/// FixtureSource serves a saved /workflows body, so the diagnostics can be
/// exercised (and the panel rendered) without a daemon.
struct FixtureSource: WorkflowSource {
	let workflowsResult: WorkflowsResult

	init?(path: String) {
		guard let data = FileManager.default.contents(atPath: path) else { return nil }
		guard let decoded = try? JSONDecoder().decode(WorkflowsResponse.self, from: data) else {
			return nil
		}
		workflowsResult = WorkflowsResult(
			status: 200, workflows: decoded.workflows, tokenPresent: false)
	}

	func workflows() -> WorkflowsResult { workflowsResult }
}
