// Workflow.swift - the daemon's /workflows payload.
//
// Mirrors internal/daemon/store.go. Only what the panel renders is decoded
// (the ask types live in Ask.swift, timestamps in RFC3339.swift): history and
// raw payloads are skipped, so adapters can add fields without breaking the app.

import Foundation

struct WorkflowsResponse: Decodable {
	let workflows: [Workflow]
}

/// WorkflowStatus is the coarse state the panel shows. A value the app does
/// not know yet reads as .unknown rather than failing the whole poll.
enum WorkflowStatus: String, Decodable, Equatable {
	case running
	case needsInput = "needs_input"
	case stuck
	case done
	case failed
	case unknown

	init(from decoder: Decoder) throws {
		let raw = (try? decoder.singleValueContainer().decode(String.self)) ?? ""
		self = WorkflowStatus(rawValue: raw) ?? .unknown
	}

	/// label is the status as the panel spells it ("needs input").
	var label: String { rawValue.replacingOccurrences(of: "_", with: " ") }
}

struct Workflow: Decodable, Equatable, Identifiable {
	let id: String
	let adapter: String
	let sourceID: String
	let status: WorkflowStatus
	let message: String
	let title: String
	let location: String
	let canReceiveInput: Bool
	let tokenUsage: TokenUsage?
	let pending: [Ask]
	let stale: Bool
	let staleReason: String
	let startedAt: String?
	let updatedAt: String?
	let pids: [Int]
	let terminal: ItermTerminal?

	private enum CodingKeys: String, CodingKey {
		case id, adapter, sourceID = "source_id", status, message, title, location
		case capabilities, tokenUsage = "token_usage", pending, stale
		case staleReason = "stale_reason", startedAt = "started_at"
		case updatedAt = "updated_at", pids, terminal
	}

	init(
		id: String, adapter: String = "", sourceID: String? = nil,
		status: WorkflowStatus, message: String = "", title: String = "",
		location: String = "", canReceiveInput: Bool = false,
		tokenUsage: TokenUsage? = nil, pending: [Ask] = [], stale: Bool = false,
		staleReason: String = "", startedAt: String? = nil,
		updatedAt: String? = nil, pids: [Int] = [],
		terminal: ItermTerminal? = nil
	) {
		self.id = id
		self.adapter = adapter
		self.sourceID = sourceID ?? id
		self.status = status
		self.message = message
		self.title = title
		self.location = location
		self.canReceiveInput = canReceiveInput
		self.tokenUsage = tokenUsage
		self.pending = pending
		self.stale = stale
		self.staleReason = staleReason
		self.startedAt = startedAt
		self.updatedAt = updatedAt
		self.pids = pids
		self.terminal = terminal
	}

	init(from decoder: Decoder) throws {
		let c = try decoder.container(keyedBy: CodingKeys.self)
		id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
		adapter = try c.decodeIfPresent(String.self, forKey: .adapter) ?? ""
		sourceID = try c.decodeIfPresent(String.self, forKey: .sourceID) ?? id
		status = try c.decodeIfPresent(WorkflowStatus.self, forKey: .status) ?? .unknown
		message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
		title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
		location = try c.decodeIfPresent(String.self, forKey: .location) ?? ""
		canReceiveInput = try c.decodeIfPresent(Capabilities.self, forKey: .capabilities)?.canReceiveInput ?? false
		tokenUsage = try c.decodeIfPresent(TokenUsage.self, forKey: .tokenUsage)
		pending = try c.decodeIfPresent([Ask].self, forKey: .pending) ?? []
		stale = try c.decodeIfPresent(Bool.self, forKey: .stale) ?? false
		staleReason = try c.decodeIfPresent(String.self, forKey: .staleReason) ?? ""
		startedAt = try c.decodeIfPresent(String.self, forKey: .startedAt)
		updatedAt = try c.decodeIfPresent(String.self, forKey: .updatedAt)
		pids = try c.decodeIfPresent([Int].self, forKey: .pids) ?? []
		terminal = try c.decodeIfPresent(ItermTerminal.self, forKey: .terminal)
	}

	/// updatedDate is when the source last reported anything; nil when absent
	/// (or the Go zero time), in which case ages are not shown.
	var updatedDate: Date? { RFC3339.parse(updatedAt ?? "") }

	/// label is the human name of the workflow: its title, else its source id.
	var label: String { title.isEmpty ? sourceID : title }
}
