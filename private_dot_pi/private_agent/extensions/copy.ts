/**
 * Zero-token /copy command for Pi.
 *
 * Copies the last assistant reply or any fenced code block straight from session state
 * (via copy.py or direct OSC 52 fallback) or opens it in a floating Neovim Zellij pane
 * without spending an LLM turn.
 */

import { spawn, spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { ExtensionAPI, ExtensionContext, SessionEntry } from "@earendil-works/pi-coding-agent";

const OSC52_MAX_BYTES = 74_994;

export interface CodeBlock {
	index: number;
	language: string;
	code: string;
	preview: string;
	lineCount: number;
}

export function extractCodeBlocks(markdown: string): CodeBlock[] {
	const blocks: CodeBlock[] = [];
	const lines = markdown.replace(/\r\n/g, "\n").split("\n");
	let fenceChar = "";
	let fenceLen = 0;
	let language = "";
	let body: string[] = [];

	for (const line of lines) {
		if (!fenceChar) {
			const open = line.match(/^\s{0,3}(`{3,}|~{3,})([^\r\n]*)$/);
			if (open) {
				const marker = open[1]!;
				const info = open[2]!.trim();
				if (marker[0] === "`" && info.includes("`")) continue;
				fenceChar = marker[0]!;
				fenceLen = marker.length;
				language = info.split(/\s+/)[0] || "text";
				body = [];
			}
			continue;
		}
		const closeRe = new RegExp(`^\\s{0,3}${fenceChar}{${fenceLen},}\\s*$`);
		if (closeRe.test(line)) {
			const code = body.join("\n");
			if (code.trim().length > 0) {
				const firstLine =
					body
						.find((l) => l.trim().length > 0)
						?.trim()
						.slice(0, 48) ?? "";
				blocks.push({
					index: blocks.length + 1,
					language,
					code,
					preview: firstLine,
					lineCount: body.length,
				});
			}
			fenceChar = "";
			fenceLen = 0;
			language = "";
			body = [];
		} else {
			body.push(line);
		}
	}
	return blocks;
}

export function getLastAssistantText(branch: readonly SessionEntry[]): string | undefined {
	for (let i = branch.length - 1; i >= 0; i--) {
		const entry = branch[i];
		if (entry?.type !== "message") continue;
		const msg = entry.message;
		if (!("role" in msg) || msg.role !== "assistant") continue;
		const textParts = msg.content
			.filter((c: { type?: string; text?: string }): c is { type: "text"; text: string } => c.type === "text")
			.map((c: { type: "text"; text: string }) => c.text);
		if (textParts.length > 0) {
			return textParts.join("\n");
		}
	}
	return undefined;
}

function extensionForLanguage(lang: string): string {
	const map: Record<string, string> = {
		bash: "sh",
		fish: "fish",
		javascript: "js",
		json: "json",
		kdl: "kdl",
		lua: "lua",
		markdown: "md",
		md: "md",
		python: "py",
		py: "py",
		sh: "sh",
		sql: "sql",
		toml: "toml",
		ts: "ts",
		typescript: "ts",
		yaml: "yaml",
		yml: "yaml",
	};
	return map[lang.toLowerCase()] ?? "txt";
}

function copyText(text: string): { ok: boolean; message: string } {
	const script = path.join(os.homedir(), ".agents/skills/clipboard/scripts/copy.py");
	if (fs.existsSync(script)) {
		const res = spawnSync("python3", ["-I", script, "--keep-final-newline"], {
			input: text,
			encoding: "utf8",
			timeout: 5000,
		});
		if (res.status === 0) {
			return { ok: true, message: res.stdout.trim() || "Copied to clipboard." };
		}
		if (process.stdout.isTTY && Buffer.byteLength(text, "utf8") <= OSC52_MAX_BYTES) {
			const encoded = Buffer.from(text, "utf8").toString("base64");
			process.stdout.write(`\x1b]52;c;${encoded}\x07`);
			return { ok: true, message: `Sent ${Buffer.byteLength(text, "utf8")} bytes via OSC 52 (unverified).` };
		}
		return { ok: false, message: (res.stderr || res.stdout || "copy.py failed").trim() };
	}
	if (process.stdout.isTTY && Buffer.byteLength(text, "utf8") <= OSC52_MAX_BYTES) {
		const encoded = Buffer.from(text, "utf8").toString("base64");
		process.stdout.write(`\x1b]52;c;${encoded}\x07`);
		return { ok: true, message: `Sent ${Buffer.byteLength(text, "utf8")} bytes via OSC 52 (unverified).` };
	}
	return { ok: false, message: "Clipboard helper unavailable and stdout is not a TTY." };
}

export default function (pi: ExtensionAPI) {
	const tempDirs = new Set<string>();

	const cleanupTempDir = (dir: string) => {
		tempDirs.delete(dir);
		try {
			fs.rmSync(dir, { recursive: true, force: true });
		} catch {
			// Best-effort temp cleanup.
		}
	};

	const openInFloatingNvim = (text: string, ext: string, ctx: ExtensionContext): void => {
		if (!process.env.ZELLIJ) {
			ctx.ui.notify("Floating viewer requires Zellij; copy to clipboard instead.", "warning");
			return;
		}
		const dir = fs.mkdtempSync(path.join(os.tmpdir(), "pi-view-"));
		fs.chmodSync(dir, 0o700);
		tempDirs.add(dir);
		const filePath = path.join(dir, `reply.${ext}`);
		fs.writeFileSync(filePath, text, { encoding: "utf8", mode: 0o600 });
		const child = spawn(
			"zellij",
			[
				"run",
				"--floating",
				"--close-on-exit",
				"--block-until-exit",
				"--name",
				"Pi Reply",
				"--x",
				"10%",
				"--y",
				"8%",
				"--width",
				"80%",
				"--height",
				"84%",
				"--",
				"nvim",
				"-n",
				"--cmd",
				"set noswapfile noundofile nobackup",
				"--",
				filePath,
			],
			{ stdio: "ignore" },
		);
		child.on("close", () => cleanupTempDir(dir));
		child.on("error", () => {
			cleanupTempDir(dir);
			ctx.ui.notify("Failed to launch floating Neovim pane", "error");
		});
		ctx.ui.notify("Opened reply in floating Neovim pane", "info");
	};

	pi.on("session_shutdown", () => {
		for (const dir of [...tempDirs]) {
			cleanupTempDir(dir);
		}
	});

	pi.registerCommand("copy", {
		description: "Copy last reply or code block (zero tokens) or open it in floating Neovim",
		handler: async (args, ctx) => {
			if (ctx.mode !== "tui") {
				ctx.ui.notify("copy requires interactive mode", "error");
				return;
			}
			const text = getLastAssistantText(ctx.sessionManager.getBranch());
			if (!text) {
				ctx.ui.notify("No assistant reply found in this session", "error");
				return;
			}
			const blocks = extractCodeBlocks(text);
			const mode = args.trim().toLowerCase();

			if (mode === "all") {
				const res = copyText(text);
				ctx.ui.notify(res.message, res.ok ? "info" : "error");
				return;
			}
			if (mode === "view") {
				openInFloatingNvim(text, "md", ctx);
				return;
			}
			if (mode === "view code") {
				if (blocks.length === 0) {
					ctx.ui.notify("No fenced code blocks in last reply", "warning");
					return;
				}
				const target = blocks[blocks.length - 1]!;
				openInFloatingNvim(target.code, extensionForLanguage(target.language), ctx);
				return;
			}
			if (mode === "code") {
				if (blocks.length === 0) {
					ctx.ui.notify("No fenced code blocks in last reply", "warning");
					return;
				}
				const target = blocks[blocks.length - 1]!;
				const res = copyText(target.code);
				ctx.ui.notify(res.message, res.ok ? "info" : "error");
				return;
			}

			const lineCount = text.replace(/\r\n/g, "\n").split("\n").length;
			const entries: Array<{ label: string; run: () => void }> = [
				{
					label: `Copy full reply (${lineCount} lines)`,
					run: () => {
						const res = copyText(text);
						ctx.ui.notify(res.message, res.ok ? "info" : "error");
					},
				},
			];
			if (process.env.ZELLIJ) {
				entries.push({
					label: `Open full reply in floating Neovim (${lineCount} lines)`,
					run: () => openInFloatingNvim(text, "md", ctx),
				});
			}
			for (const block of blocks) {
				entries.push({
					label: `Copy block #${block.index} (${block.language}, ${block.lineCount}L): ${block.preview}`,
					run: () => {
						const res = copyText(block.code);
						ctx.ui.notify(res.message, res.ok ? "info" : "error");
					},
				});
			}
			if (entries.length === 1) {
				entries[0]!.run();
				return;
			}
			const choice = await ctx.ui.select(
				"Copy or view last assistant reply",
				entries.map((entry) => entry.label),
			);
			if (!choice) return;
			entries.find((entry) => entry.label === choice)?.run();
		},
	});
}
