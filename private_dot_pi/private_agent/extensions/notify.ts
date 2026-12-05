/**
 * Desktop notifications for Pi via native terminal escape sequences.
 *
 * Emits OSC 777 (Ghostty, iTerm2, WezTerm) or OSC 99 (Kitty) when running directly outside
 * Zellij (inside Zellij 0.46+, Pi's native OSC 7501 attention handles desktop alerts cleanly
 * without duplicate popups). Sanitizes text to block terminal escape injection.
 */

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const ANSI_OSC_RE = /\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))/g;
const CTRL_RE = /[\x00-\x1f\x7f-\x9f]/g;
const MAX_NOTIFY_LEN = 120;

export function sanitizeNotifyText(value: string): string {
	return value
		.replace(ANSI_OSC_RE, "")
		.replace(CTRL_RE, " ")
		.replace(/[;:]/g, " ")
		.replace(/\s+/g, " ")
		.trim()
		.slice(0, MAX_NOTIFY_LEN);
}

function sendNotification(title: string, body: string): void {
	if (!process.stdout.isTTY || process.env.ZELLIJ) return;
	const safeTitle = sanitizeNotifyText(title) || "Pi";
	const safeBody = sanitizeNotifyText(body);
	if (!safeBody) return;
	if (process.env.KITTY_WINDOW_ID) {
		process.stdout.write(`\x1b]99;i=1:d=0;${safeTitle}\x1b\\`);
		process.stdout.write(`\x1b]99;i=1:p=body;${safeBody}\x1b\\`);
		return;
	}
	process.stdout.write(`\x1b]777;notify;${safeTitle};${safeBody}\x07`);
}

export default function (pi: ExtensionAPI) {
	pi.on("agent_settled", async (event) => {
		if (event.aborted) return;
		sendNotification("Pi", "Ready for input");
	});

	pi.on("ui_prompt_start", async (event) => {
		const title = event.title ? `Input needed: ${event.title}` : "Input needed";
		sendNotification("Pi", title);
	});
}
