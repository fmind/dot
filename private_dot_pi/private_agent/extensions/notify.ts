/**
 * Desktop notifications for Pi via native terminal escape sequences.
 *
 * Emits OSC 777 (Ghostty, iTerm2, WezTerm, forwarded through Zellij 0.46) or OSC 99 (Kitty)
 * when a run settles without abort or when an extension UI dialog waits for user input.
 */

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

function sendNotification(title: string, body: string): void {
	if (!process.stdout.isTTY) return;
	if (process.env.KITTY_WINDOW_ID) {
		process.stdout.write(`\x1b]99;i=1:d=0;${title}\x1b\\`);
		process.stdout.write(`\x1b]99;i=1:p=body;${body}\x1b\\`);
		return;
	}
	process.stdout.write(`\x1b]777;notify;${title};${body}\x07`);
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
