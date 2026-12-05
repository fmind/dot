/**
 * Handoff extension - transfer context to a new focused session (Pi by default, or `--to agy`).
 *
 * Usage:
 *   /handoff <goal for new thread>
 *   /handoff --to agy <goal for new Antigravity pane>
 */

import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { AgentMessage } from "@earendil-works/pi-agent-core";
import { type Message, uuidv7 } from "@earendil-works/pi-ai";
import type { ExtensionAPI, SessionEntry } from "@earendil-works/pi-coding-agent";
import { BorderedLoader, convertToLlm, serializeConversation } from "@earendil-works/pi-coding-agent";

export interface HandoffRequest {
	target: "pi" | "agy";
	goal: string;
}

export function parseHandoffArgs(raw: string): HandoffRequest {
	const trimmed = raw.trim();
	const toAgy = trimmed.match(/^--to(?:=|\s+)agy(?:\s+([\s\S]*))?$/i);
	if (toAgy) {
		return { target: "agy", goal: (toAgy[1] ?? "").trim() };
	}
	const shortAgy = trimmed.match(/^--agy(?:\s+([\s\S]*))?$/i);
	if (shortAgy) {
		return { target: "agy", goal: (shortAgy[1] ?? "").trim() };
	}
	const toPi = trimmed.match(/^--to(?:=|\s+)pi(?:\s+([\s\S]*))?$/i);
	if (toPi) {
		return { target: "pi", goal: (toPi[1] ?? "").trim() };
	}
	return { target: "pi", goal: trimmed };
}

const SYSTEM_PROMPT = `You are a context transfer assistant. Given a conversation history and the user's goal for a new thread, generate a focused prompt that:

1. Summarizes relevant context from the conversation (decisions made, approaches taken, key findings)
2. Lists any relevant files that were discussed or modified
3. Clearly states the next task based on the user's goal
4. Is self-contained - the new thread should be able to proceed without the old conversation

Format your response as a prompt the user can send to start the new thread. Be concise but include all necessary context. Do not include any preamble like "Here's the prompt" - just output the prompt itself.

Example output format:
## Context
We've been working on X. Key decisions:
- Decision 1
- Decision 2

Files involved:
- path/to/file1.ts
- path/to/file2.ts

## Task
[Clear description of what to do next based on user's goal]`;

function entryToMessage(entry: SessionEntry): AgentMessage | undefined {
	if (entry.type === "message") return entry.message;
	if (entry.type === "compaction") {
		return {
			role: "compactionSummary",
			summary: entry.summary,
			tokensBefore: entry.tokensBefore,
			timestamp: new Date(entry.timestamp).getTime(),
		};
	}
	return undefined;
}

function getHandoffMessages(branch: SessionEntry[]): AgentMessage[] {
	let compactionIndex = -1;
	for (let i = branch.length - 1; i >= 0; i--) {
		if (branch[i].type === "compaction") {
			compactionIndex = i;
			break;
		}
	}
	if (compactionIndex < 0) {
		return branch.map(entryToMessage).filter((message) => message !== undefined);
	}

	const compaction = branch[compactionIndex];
	const firstKeptIndex =
		compaction.type === "compaction" ? branch.findIndex((entry) => entry.id === compaction.firstKeptEntryId) : -1;
	const compactedBranch = [
		compaction,
		...(firstKeptIndex >= 0 ? branch.slice(firstKeptIndex, compactionIndex) : []),
		...branch.slice(compactionIndex + 1),
	];
	return compactedBranch.map(entryToMessage).filter((message) => message !== undefined);
}

function launchAgyHandoff(prompt: string, cwd: string): { ok: boolean; message: string } {
	if (process.env.ZELLIJ) {
		const dir = fs.mkdtempSync(path.join(os.tmpdir(), "pi-handoff-"));
		fs.chmodSync(dir, 0o700);
		const filePath = path.join(dir, "prompt.md");
		fs.writeFileSync(filePath, prompt, { encoding: "utf8", mode: 0o600 });
		const fishBootstrap =
			'set -l p (cat -- "$argv[1]" | string collect); rm -rf -- (path dirname -- "$argv[1]"); agy --prompt-interactive "$p"';
		const res = spawnSync(
			"zellij",
			[
				"run",
				"--close-on-exit",
				"--cwd",
				cwd,
				"--name",
				"agy (handoff)",
				"--",
				"fish",
				"-c",
				fishBootstrap,
				"--",
				filePath,
			],
			{ stdio: "ignore", timeout: 5000 },
		);
		if (res.status === 0 && !res.error) {
			return { ok: true, message: "Opened agy handoff in a new Zellij pane." };
		}
		try {
			fs.rmSync(dir, { recursive: true, force: true });
		} catch {
			// Best-effort cleanup.
		}
	}
	const copyScript = path.join(os.homedir(), ".agents/skills/clipboard/scripts/copy.py");
	if (fs.existsSync(copyScript)) {
		const res = spawnSync("python3", ["-I", copyScript], {
			input: prompt,
			encoding: "utf8",
			timeout: 5000,
		});
		if (res.status === 0) {
			return { ok: true, message: "Not in Zellij; copied handoff prompt to clipboard for agy." };
		}
	}
	return { ok: false, message: "Failed to launch agy pane or copy handoff prompt." };
}

export default function (pi: ExtensionAPI) {
	pi.registerCommand("handoff", {
		description: "Transfer context to a new focused session (use --to agy to escalate into an agy pane)",
		handler: async (args, ctx) => {
			if (ctx.mode !== "tui") {
				ctx.ui.notify("handoff requires interactive mode", "error");
				return;
			}
			if (!ctx.model) {
				ctx.ui.notify("No model selected", "error");
				return;
			}
			const { target, goal } = parseHandoffArgs(args);
			if (!goal) {
				ctx.ui.notify("Usage: /handoff [--to agy] <goal for new thread>", "error");
				return;
			}

			const messages = getHandoffMessages(ctx.sessionManager.getBranch());
			if (messages.length === 0) {
				ctx.ui.notify("No conversation to hand off", "error");
				return;
			}

			const llmMessages = convertToLlm(messages);
			const conversationText = serializeConversation(llmMessages);
			const currentSessionFile = ctx.sessionManager.getSessionFile();

			const result = await ctx.ui.custom<string | null>((tui, theme, _kb, done) => {
				const loader = new BorderedLoader(tui, theme, "Generating handoff prompt...");
				loader.onAbort = () => done(null);

				const doGenerate = async () => {
					const userMessage: Message = {
						role: "user",
						content: [
							{
								type: "text",
								text: `## Conversation History\n\n${conversationText}\n\n## User's Goal for New Thread\n\n${goal}`,
							},
						],
						timestamp: Date.now(),
					};

					const response = await ctx.modelRegistry.complete(
						ctx.model!,
						{ systemPrompt: SYSTEM_PROMPT, messages: [userMessage] },
						{
							signal: loader.signal,
							cacheRetention: "none",
							sessionId: uuidv7(),
						},
					);

					if (response.usage) {
						pi.appendUsage({
							kind: "handoff",
							provider: response.provider,
							model: response.model,
							usage: response.usage,
						});
					}
					if (response.stopReason === "aborted") return null;

					return response.content
						.filter((c): c is { type: "text"; text: string } => c.type === "text")
						.map((c) => c.text)
						.join("\n");
				};

				doGenerate()
					.then(done)
					.catch((err) => {
						console.error("Handoff generation failed:", err);
						done(null);
					});

				return loader;
			});

			if (result === null) {
				ctx.ui.notify("Cancelled", "info");
				return;
			}

			const editorTitle = target === "agy" ? "Edit handoff prompt (for agy)" : "Edit handoff prompt";
			const editedPrompt = await ctx.ui.editor(editorTitle, result);
			if (editedPrompt === undefined) {
				ctx.ui.notify("Cancelled", "info");
				return;
			}

			if (target === "agy") {
				const launched = launchAgyHandoff(editedPrompt, ctx.cwd);
				ctx.ui.notify(launched.message, launched.ok ? "info" : "error");
				return;
			}

			const newSessionResult = await ctx.newSession({
				parentSession: currentSessionFile,
				withSession: async (replacementCtx) => {
					replacementCtx.ui.setEditorText(editedPrompt);
					replacementCtx.ui.notify("Handoff ready. Submit when ready.", "info");
				},
			});

			if (newSessionResult.cancelled) {
				ctx.ui.notify("New session cancelled", "info");
			}
		},
	});
}
