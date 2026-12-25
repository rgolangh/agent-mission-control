// Client.swift - the app's half of the daemon's HTTP API.
//
// Mirrors ui/omarchy/Api.qml and ui/gnome/client.js: the token is read on
// every request (a restart of the daemon writes a new one) and no token means
// no request at all, so a failed poll can be explained as "not set up" rather
// than "unreachable". The token file must be readable only by the user, same
// guard as the daemon's own internal/paths.ReadSecret.

import Foundation

/// HTTPRequest is one request the app makes. Headers are a dictionary because
/// there are at most two of them, both fixed.
struct HTTPRequest {
	let method: String
	let url: URL
	var headers: [String: String] = [:]
	var body: Data?
}

struct HTTPResponse {
	let status: Int
	let body: Data?
}

/// Transport sends one request and waits for the answer. Tests inject a fake;
/// the app uses URLSessionTransport.
protocol Transport {
	func send(_ request: HTTPRequest) throws -> HTTPResponse
}

/// WorkflowsResult is the outcome of a poll: the HTTP status, the decoded
/// workflows when the daemon answered 200, and whether a token was read
/// before the request was attempted.
struct WorkflowsResult: Equatable {
	let status: Int
	let workflows: [Workflow]?
	let tokenPresent: Bool
}

/// CallResult is the outcome of an answer or send: the raw body is kept
/// because the daemon's error message is the one worth showing.
struct CallResult {
	let status: Int
	let body: Data?
	let tokenPresent: Bool
}

/// WorkflowSource is what the poller needs from a client.
protocol WorkflowSource {
	func workflows() -> WorkflowsResult
}

/// Posting is what the actions need from a client.
protocol Posting {
	func post(_ path: String, body: Data) -> CallResult
}

struct Client: WorkflowSource, Posting {
	let baseURL: URL
	let tokenPath: URL
	let transport: Transport

	init(baseURL: URL, tokenPath: URL, transport: Transport = URLSessionTransport()) {
		self.baseURL = baseURL
		self.tokenPath = tokenPath
		self.transport = transport
	}

	func workflows() -> WorkflowsResult {
		guard let token = token() else {
			return WorkflowsResult(status: 0, workflows: nil, tokenPresent: false)
		}
		let request = HTTPRequest(
			method: "GET", url: baseURL.appendingPathComponent("workflows"),
			headers: ["Authorization": "Bearer \(token)"])
		do {
			let response = try transport.send(request)
			guard response.status == 200 else {
				return WorkflowsResult(status: response.status, workflows: nil, tokenPresent: true)
			}
			// A 200 that is not the daemon's JSON is not a working daemon: a
			// proxy or a stranger on the port answered instead (Api.qml:166).
			guard let body = response.body,
				let decoded = try? JSONDecoder().decode(WorkflowsResponse.self, from: body)
			else {
				return WorkflowsResult(status: 502, workflows: nil, tokenPresent: true)
			}
			return WorkflowsResult(status: 200, workflows: decoded.workflows, tokenPresent: true)
		} catch {
			return WorkflowsResult(status: 0, workflows: nil, tokenPresent: true)
		}
	}

	func post(_ path: String, body: Data) -> CallResult {
		guard let token = token() else {
			return CallResult(status: 0, body: nil, tokenPresent: false)
		}
		let url = URL(string: path, relativeTo: baseURL) ?? baseURL
		let request = HTTPRequest(
			method: "POST", url: url,
			headers: [
				"Authorization": "Bearer \(token)",
				"Content-Type": "application/json",
			],
			body: body)
		do {
			let response = try transport.send(request)
			return CallResult(status: response.status, body: response.body, tokenPresent: true)
		} catch {
			return CallResult(status: 0, body: nil, tokenPresent: true)
		}
	}

	/// token re-reads the token file. An empty or insecure file is the same as
	/// no token: the daemon will not accept it, so the app does not ask.
	private func token() -> String? {
		guard case .success(let value) = TokenFile.read(tokenPath), !value.isEmpty else {
			return nil
		}
		return value
	}

	/// encodeRef percent-encodes a source id for a URL path, over the
	/// unreserved set only - the same characters encodeURIComponent leaves
	/// alone, so `/` becomes %2F and a ref cannot invent a path segment.
	static func encodeRef(_ ref: String) -> String {
		let unreserved = CharacterSet(
			charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~")
		return ref.addingPercentEncoding(withAllowedCharacters: unreserved) ?? ref
	}
}

/// URLSessionTransport is the real transport. The panel polls on a timer, so
/// the timeout is short: a hung connection must not stall the next poll. The
/// session is its own and ephemeral: there is nothing to cache or gain from
/// cookies when every request carries a token read from disk.
struct URLSessionTransport: Transport {
	let timeout: TimeInterval
	private let session: URLSession

	init(timeout: TimeInterval = 6) {
		self.timeout = timeout
		let configuration = URLSessionConfiguration.ephemeral
		configuration.timeoutIntervalForRequest = timeout
		configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
		configuration.urlCache = nil
		configuration.httpCookieAcceptPolicy = .never
		configuration.httpShouldSetCookies = false
		self.session = URLSession(configuration: configuration)
	}

	func send(_ request: HTTPRequest) throws -> HTTPResponse {
		var urlRequest = URLRequest(url: request.url, timeoutInterval: timeout)
		urlRequest.httpMethod = request.method
		for (name, value) in request.headers {
			urlRequest.setValue(value, forHTTPHeaderField: name)
		}
		urlRequest.httpBody = request.body

		let done = DispatchSemaphore(value: 0)
		// The completion handler runs on URLSession's queue, so outcome needs
		// the lock to be read here without a data race.
		let lock = NSLock()
		var outcome: Result<HTTPResponse, Error> = .failure(TransportFailure.noAnswer)
		let task = session.dataTask(with: urlRequest) { data, response, error in
			let result: Result<HTTPResponse, Error>
			if let error {
				result = .failure(error)
			} else if let http = response as? HTTPURLResponse {
				result = .success(HTTPResponse(status: http.statusCode, body: data))
			} else {
				result = .failure(TransportFailure.noAnswer)
			}
			lock.lock()
			outcome = result
			lock.unlock()
			done.signal()
		}
		task.resume()
		// The request has its own timeout; this one only covers a URLSession
		// that never calls back at all.
		if done.wait(timeout: .now() + timeout + 2) == .timedOut {
			task.cancel()
		}
		lock.lock()
		defer { lock.unlock() }
		return try outcome.get()
	}
}

enum TransportFailure: Error {
	/// noAnswer means the connection closed without a response.
	case noAnswer
}
