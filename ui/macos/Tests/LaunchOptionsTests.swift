// LaunchOptionsTests.swift - how the binary's arguments are read. The app is
// launched by Finder too, which passes an argument of its own, so unknown
// arguments must be ignored rather than fatal.

import Foundation

private func parse(_ args: [String], _ env: [String: String] = [:]) -> LaunchOptions {
	LaunchOptions.parse(args, environment: env)
}

func runLaunchOptionsTests() {
	runSuite("Launch options default to the panel") {
		let options = parse([])
		expectEqual(options.mode, .app, "no arguments: the menu-bar app")
		expectEqual(options.baseURL.absoluteString, "http://127.0.0.1:4200")
		expect(options.fixture == nil, "no fixture")
	}

	runSuite("Launch options read the diagnostics flags") {
		expectEqual(parse(["--print-state"]).mode, .printState)
		expectEqual(
			parse(["--render-panel", "/tmp/panel.png"]).mode, .renderPanel(path: "/tmp/panel.png"))
	}

	runSuite("Launch options keep the panel on the daemon's default address") {
		// The address flags exist for the diagnostics modes. The menu-bar app
		// is launched by Finder or launchd, and the token must never travel to
		// an address a stray environment variable names.
		expectEqual(
			parse([], ["AMC_URL": "http://127.0.0.1:4299"]).baseURL.absoluteString,
			"http://127.0.0.1:4200", "AMC_URL is diagnostics-only")
		expectEqual(
			parse(["--url", "http://127.0.0.1:4300"]).baseURL.absoluteString,
			"http://127.0.0.1:4200", "--url is diagnostics-only")
	}

	runSuite("Launch options take the daemon address for diagnostics") {
		let fromEnv = parse(["--print-state"], ["AMC_URL": "http://127.0.0.1:4299"])
		expectEqual(fromEnv.baseURL.absoluteString, "http://127.0.0.1:4299")

		let flagWins = parse(
			["--print-state", "--url", "http://127.0.0.1:4300"],
			["AMC_URL": "http://127.0.0.1:4299"])
		expectEqual(flagWins.baseURL.absoluteString, "http://127.0.0.1:4300", "--url beats AMC_URL")

		let nonsense = parse(
			["--print-state", "--url", "not a url"], ["AMC_URL": "http://127.0.0.1:4299"])
		expectEqual(
			nonsense.baseURL.absoluteString, "http://127.0.0.1:4299", "an unusable URL is ignored")

		// The bearer token goes with every request: only loopback is allowed.
		expectEqual(
			parse(["--print-state", "--url", "http://example.com:4200"]).baseURL.absoluteString,
			"http://127.0.0.1:4200", "a remote host is refused")
		expectEqual(
			parse(["--print-state", "--url", "http://localhost:4299"]).baseURL.absoluteString,
			"http://localhost:4299", "localhost is loopback")
		expectEqual(
			parse(["--print-state", "--url", "http://[::1]:4299"]).baseURL.absoluteString,
			"http://[::1]:4299", "::1 is loopback")
	}

	runSuite("Launch options read the fixture") {
		let options = parse(["--fixture", "Tests/fixtures/workflows.json"])
		expectEqual(options.fixture, "Tests/fixtures/workflows.json")
	}

	runSuite("Launch options ignore arguments the app did not ask for") {
		// Finder appends -psn_<n> when it opens a bundle.
		expectEqual(parse(["-psn_0_1234567", "--print-state"]).mode, .printState)
		expectEqual(parse(["--wat", "--print-state"]).mode, .printState)
	}

	runSuite("Launch options need a value after a flag") {
		expectEqual(parse(["--render-panel"]).mode, .app, "no path: run the panel")
		expectEqual(
			parse(["--render-panel", "--print-state"]).mode, .printState,
			"a flag is not a path, and the next flag still counts")
		expectEqual(parse(["--url"]).baseURL.absoluteString, "http://127.0.0.1:4200")
		expect(parse(["--fixture"]).fixture == nil, "no value, no fixture")
	}
}
