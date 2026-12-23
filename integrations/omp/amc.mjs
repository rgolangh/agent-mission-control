// agent-mission-control omp extension.
//
// Runs inside every omp session and pushes lifecycle events to the amc
// daemon's POST /hooks/omp endpoint, so `amc list` and the desktop UIs see
// omp sessions like any other agent. Fire-and-forget: a down daemon must
// never disturb the session, so every failure is swallowed.
//
// Verified against omp 19.8.11. omp events carry no session id, so each
// session is keyed `<pid>:<cwd>`; resuming a session becomes a new amc
// workflow.
import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
let pi;
const addr = () => process.env.AMC_ADDR || "127.0.0.1:4200";

// The daemon's TCP listener requires a Bearer token (loopback is reachable
// by every local process); the token file sits in the runtime dir and is
// readable only by this user — the same trust the amc CLI itself uses.
// omp's fetch cannot speak to the daemon's Unix socket, so TCP + token it is.
const token = () => {
	try {
		return readFileSync(tokenPath(), "utf8").trim();
	} catch {
		return "";
	}
};
const tokenPath = () => {
	const home = homedir();
	// amc's runtime dir: XDG_RUNTIME_DIR when set, else the platform
	// default (~/Library/Caches on macOS, ~/.cache on Linux).
	if (process.env.XDG_RUNTIME_DIR) {
		return join(process.env.XDG_RUNTIME_DIR, "agent-mission-control", "token");
	}
	const cache = process.platform === "darwin"
		? join(home, "Library", "Caches")
		: join(home, ".cache");
	return join(cache, "agent-mission-control", "run", "token");
};

const terminal = () => {
	if (process.env.KITTY_LISTEN_ON) {
		return {
			terminal_kind: "kitty",
			terminal_address: process.env.KITTY_LISTEN_ON,
			terminal_target: process.env.KITTY_WINDOW_ID || "",
		};
	}
	if (process.env.TERM_PROGRAM === "iTerm.app" && process.env.ITERM_SESSION_ID) {
		return {
			terminal_kind: "iterm2",
			terminal_address: process.env.ITERM_SESSION_ID,
			terminal_target: "",
		};
	}
	return {};
};

const post = (event, fields = {}) => {
	try {
		const body = JSON.stringify({
			session_key: `${process.pid}:${pi.cwd}`,
			pid: process.pid,
			cwd: pi.cwd,
			event,
			...terminal(),
			...fields,
		});
		const auth = token();
		fetch(`http://${addr()}/hooks/omp`, {
			method: "POST",
			headers: {
				"content-type": "application/json",
				...(auth ? { authorization: `Bearer ${auth}` } : {}),
			},
			body,
			signal: AbortSignal.timeout(1000),
		}).catch(() => {});
	} catch {
		// never disturb the session
	}
};

const firstLine = (s, n) => {
	s = String(s ?? "").trim().split("\n")[0] ?? "";
	return [...s].slice(0, n).join("");
};

export default function (p) {
	pi = p;
	const safe = (fn) => async (e) => {
		try {
			await fn(e);
		} catch {
			// never disturb the session
		}
	};

	pi.on(
		"session_start",
		safe(() => post("turn_start")),
	);
	pi.on(
		"before_agent_start",
		safe((e) => {
			const title = firstLine(e?.prompt, 60);
			post("turn_start", title ? { title } : {});
		}),
	);
	pi.on(
		"tool_execution_start",
		safe((e) =>
			post("tool_start", {
				tool_name: e?.toolName ?? "",
				tool_call_id: e?.toolCallId ?? "",
			}),
		),
	);
	pi.on(
		"turn_end",
		safe((e) => {
			const m = e?.message ?? {};
			const text = (m.content ?? [])
				.filter((c) => c?.type === "text")
				.map((c) => c.text)
				.join("\n");
			const usage = m.usage ?? {};
			post("turn_end", {
				message: text,
				stop_reason: m.stopReason ?? "",
				model: m.model ?? "",
				input: usage.input ?? 0,
				cached_input: usage.cacheRead ?? 0,
				output: usage.output ?? 0,
			});
		}),
	);
	pi.on(
		"session_end",
		safe(() => post("session_end")),
	);
}
