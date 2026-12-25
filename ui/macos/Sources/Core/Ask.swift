// Ask.swift - what an agent is blocked on, and the capabilities/token usage
// that travel with it. Mirrors internal/adapter/schema.go.

import Foundation

struct Capabilities: Decodable, Equatable {
	let canReceiveInput: Bool

	private enum CodingKeys: String, CodingKey {
		case canReceiveInput = "can_receive_input"
	}

	init(canReceiveInput: Bool) { self.canReceiveInput = canReceiveInput }

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		canReceiveInput = try c.decodeIfPresent(Bool.self, forKey: .canReceiveInput) ?? false
	}
}

struct TokenUsage: Decodable, Equatable {
	let input: Int64
	let cachedInput: Int64
	let output: Int64
	/// observedAt is nil when the daemon has no reading (zero time).
	let observedAt: String?
	let warningAfterSeconds: Int64
	let assumedLifetimeSeconds: Int64

	private enum CodingKeys: String, CodingKey {
		case input, output
		case cachedInput = "cached_input"
		case observedAt = "observed_at"
		case warningAfterSeconds = "warning_after_seconds"
		case assumedLifetimeSeconds = "assumed_lifetime_seconds"
	}

	init(
		cachedInput: Int64 = 0, observedAt: String? = nil,
		warningAfterSeconds: Int64 = 0, assumedLifetimeSeconds: Int64 = 0
	) {
		self.input = 0
		self.cachedInput = cachedInput
		self.output = 0
		self.observedAt = observedAt
		self.warningAfterSeconds = warningAfterSeconds
		self.assumedLifetimeSeconds = assumedLifetimeSeconds
	}

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		input = try c.decodeIfPresent(Int64.self, forKey: .input) ?? 0
		cachedInput = try c.decodeIfPresent(Int64.self, forKey: .cachedInput) ?? 0
		output = try c.decodeIfPresent(Int64.self, forKey: .output) ?? 0
		observedAt = try c.decodeIfPresent(String.self, forKey: .observedAt)
		warningAfterSeconds = try c.decodeIfPresent(Int64.self, forKey: .warningAfterSeconds) ?? 0
		assumedLifetimeSeconds = try c.decodeIfPresent(Int64.self, forKey: .assumedLifetimeSeconds) ?? 0
	}

	/// observedDate is when the cache reading was taken; nil when absent.
	var observedDate: Date? { RFC3339.parse(observedAt ?? "") }
}

/// Ask is one thing an agent is blocked on. A workflow's `pending` holds them
/// oldest first, so `pending[0]` is the one to answer.
struct Ask: Decodable, Equatable, Identifiable {
	let id: String
	let kind: AskKind
	let questions: [AskQuestion]

	private enum CodingKeys: String, CodingKey {
		case id, kind, questions
	}

	init(id: String, kind: AskKind = .question, questions: [AskQuestion] = []) {
		self.id = id
		self.kind = kind
		self.questions = questions
	}

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
		kind = try c.decodeIfPresent(AskKind.self, forKey: .kind) ?? .question
		questions = try c.decodeIfPresent([AskQuestion].self, forKey: .questions) ?? []
	}
}

enum AskKind: String, Decodable, Equatable {
	case question
	case permission

	init(from decoder: Decoder) throws {
		let raw = (try? decoder.singleValueContainer().decode(String.self)) ?? ""
		self = AskKind(rawValue: raw) ?? .question
	}
}

/// AskQuestion is one question inside an Ask. A permission ask is a single
/// question whose options are the allowed replies.
struct AskQuestion: Decodable, Equatable {
	let question: String
	let header: String
	/// options are the labels shown and sent back as the answer.
	let options: [String]
	let multiple: Bool
	let freeText: Bool
	let key: String
	/// optionValues holds the machine value of each option, same order; when
	/// empty the label itself is the value.
	let optionValues: [String]

	private enum CodingKeys: String, CodingKey {
		case question, header, options, multiple, key
		case freeText = "free_text"
		case optionValues = "option_values"
	}

	init(
		question: String, header: String = "", options: [String] = [],
		multiple: Bool = false, freeText: Bool = false,
		key: String = "", optionValues: [String] = []
	) {
		self.question = question
		self.header = header
		self.options = options
		self.multiple = multiple
		self.freeText = freeText
		self.key = key
		self.optionValues = optionValues
	}

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		question = try c.decodeIfPresent(String.self, forKey: .question) ?? ""
		header = try c.decodeIfPresent(String.self, forKey: .header) ?? ""
		options = try c.decodeIfPresent([String].self, forKey: .options) ?? []
		multiple = try c.decodeIfPresent(Bool.self, forKey: .multiple) ?? false
		freeText = try c.decodeIfPresent(Bool.self, forKey: .freeText) ?? false
		key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
		optionValues = try c.decodeIfPresent([String].self, forKey: .optionValues) ?? []
	}
}
