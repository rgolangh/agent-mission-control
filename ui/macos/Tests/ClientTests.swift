// ClientTests.swift - the app's half of the daemon's HTTP API: token per
// request, no request without one, and the status the panel explains.

import Foundation

final class FakeTransport: Transport {
	var responses: [HTTPResponse] = []
	var failure: Error?
	private(set) var requests: [HTTPRequest] = []

	func respond(_ response: HTTPResponse) { responses.append(response) }

	func send(_ request: HTTPRequest) throws -> HTTPResponse {
		requests.append(request)
		if let failure { throw failure }
		return responses.isEmpty ? HTTPResponse(status: 0, body: nil) : responses.removeFirst()
	}
}

enum TransportError: Error { case offline }

/// tokenDir creates a temporary runtime directory, optionally holding a token.
func tokenDir(_ value: String?, mode: Int = 0o600) throws -> URL {
	let dir = FileManager.default.temporaryDirectory
		.appendingPathComponent("amc-client-\(UUID().uuidString)")
	try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
	if let value {
		let token = dir.appendingPathComponent("token")
		try Data("\(value)\n".utf8).write(to: token)
		try FileManager.default.setAttributes([.posixPermissions: mode], ofItemAtPath: token.path)
	}
	return dir
}

func makeClient(_ dir: URL, _ transport: Transport) -> Client {
	Client(
		baseURL: URL(string: "http://127.0.0.1:4200")!,
		tokenPath: dir.appendingPathComponent("token"),
		transport: transport)
}

func runClientTests() {
	runSuite("Client makes no request without a token") {
		let dir = try tokenDir(nil)
		defer { try? FileManager.default.removeItem(at: dir) }
		let transport = FakeTransport()
		let result = makeClient(dir, transport).workflows()

		expectEqual(result.status, 0)
		expectEqual(result.tokenPresent, false)
		expect(result.workflows == nil, "no workflows")
		expectEqual(transport.requests.count, 0, "transport never called")
	}

	runSuite("Client reads workflows") {
		let dir = try tokenDir("secret")
		defer { try? FileManager.default.removeItem(at: dir) }
		let transport = FakeTransport()
		transport.respond(HTTPResponse(status: 200, body: fixture("workflows")))
		let result = makeClient(dir, transport).workflows()

		expectEqual(result.status, 200)
		expectEqual(result.workflows?.count, 2)
		expectEqual(result.tokenPresent, true)

		let request = transport.requests[0]
		expectEqual(request.method, "GET")
		expectEqual(request.url.absoluteString, "http://127.0.0.1:4200/workflows")
		expectEqual(request.headers["Authorization"], "Bearer secret")
		expectEqual(request.headers["Content-Type"], nil, "GET carries no content type")
		expect(request.body == nil, "GET has no body")
	}

	runSuite("Client status handling") {
		let dir = try tokenDir("secret")
		defer { try? FileManager.default.removeItem(at: dir) }

		let refused = FakeTransport()
		refused.respond(HTTPResponse(status: 401, body: Data()))
		let unauthorised = makeClient(dir, refused).workflows()
		expectEqual(unauthorised.status, 401)
		expectEqual(unauthorised.tokenPresent, true)
		expect(unauthorised.workflows == nil, "no workflows on 401")

		// 200 with something that is not JSON: not the daemon (Api.qml:166).
		let impostor = FakeTransport()
		impostor.respond(HTTPResponse(status: 200, body: Data("<html>hello".utf8)))
		expectEqual(makeClient(dir, impostor).workflows().status, 502)

		let offline = FakeTransport()
		offline.failure = TransportError.offline
		let unreachable = makeClient(dir, offline).workflows()
		expectEqual(unreachable.status, 0)
		expectEqual(unreachable.tokenPresent, true, "token was read before the failure")

		// An empty token file is the same as no token: no request at all.
		let empty = try tokenDir("")
		defer { try? FileManager.default.removeItem(at: empty) }
		let quiet = FakeTransport()
		let noToken = makeClient(empty, quiet).workflows()
		expectEqual(noToken.status, 0)
		expectEqual(noToken.tokenPresent, false)
		expectEqual(quiet.requests.count, 0, "empty token means no request")
	}

	runSuite("Client posts JSON") {
		let dir = try tokenDir("secret")
		defer { try? FileManager.default.removeItem(at: dir) }
		let transport = FakeTransport()
		transport.respond(HTTPResponse(status: 200, body: Data(#"{"ok":true}"#.utf8)))
		let result = makeClient(dir, transport).post(
			"/workflows/abcdef/answer", body: Data(#"{"ask_id":"a1","choice":"Yes"}"#.utf8))

		expectEqual(result.status, 200)
		expectEqual(result.tokenPresent, true)
		let request = transport.requests[0]
		expectEqual(request.method, "POST")
		expectEqual(request.url.absoluteString, "http://127.0.0.1:4200/workflows/abcdef/answer")
		expectEqual(request.headers["Content-Type"], "application/json", "POST is JSON")
		expectEqual(request.headers["Authorization"], "Bearer secret")
		expectEqual(
			request.body.map { String(decoding: $0, as: UTF8.self) },
			#"{"ask_id":"a1","choice":"Yes"}"#)
	}

	runSuite("Client encodes refs over the unreserved set") {
		expectEqual(Client.encodeRef("abcdef"), "abcdef")
		expectEqual(Client.encodeRef("sess/1"), "sess%2F1")
		expectEqual(Client.encodeRef("a b:c"), "a%20b%3Ac")
		expectEqual(Client.encodeRef("keep-._~"), "keep-._~")
	}
}
