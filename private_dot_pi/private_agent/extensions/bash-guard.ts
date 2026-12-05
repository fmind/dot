/**
 * Narrow destructive-bash confirmation gate for Pi.
 *
 * Keeps full hands-free autonomy for normal development commands while prompting (and failing
 * closed headlessly) on high-blast-radius shell operations or shell access to sensitive secret stores.
 */

import * as os from "node:os";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const HOME = os.homedir().replace(/[\\/]+$/, "");

const DANGEROUS_RULES: ReadonlyArray<{ pattern: RegExp; label: string }> = [
	{ pattern: /(?:^|[;&|]\s*|\$\(|\s)(?:sudo|doas)\b/, label: "privilege escalation (sudo/doas)" },
	{
		pattern: /\brm\s+(?:[^\n;|&]*\s)?-(?:[a-zA-Z]*r[a-zA-Z]*f|[a-zA-Z]*f[a-zA-Z]*r)[a-zA-Z]*(?:\s|$)/,
		label: "recursive forced delete (rm -rf)",
	},
	{
		pattern:
			/\brm\s+(?:[^\n;|&]*\s)?-(?:[a-zA-Z]*[rR][a-zA-Z]*)\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*f[a-zA-Z]*(?:\s|$)|\brm\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*f[a-zA-Z]*\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*[rR][a-zA-Z]*(?:\s|$)/,
		label: "recursive forced delete (rm -r -f)",
	},
	{
		pattern: /\brm\s+[^\n;|&]*--recursive[^\n;|&]*--force|\brm\s+[^\n;|&]*--force[^\n;|&]*--recursive/,
		label: "recursive forced delete (rm --recursive --force)",
	},
	{
		pattern: /\brm\s+(?:-[a-zA-Z]*r[a-zA-Z]*|--recursive)\s+(?:\/|~|\$HOME|\$\{HOME\}|\.\.(?:\/|\s|$))/,
		label: "recursive delete outside workspace",
	},
	{
		pattern: /\bgit\s+push\b[^\n;|&]*(?:\s(?:-f|--force|--mirror|--delete)\b)/,
		label: "destructive git push (force/mirror/delete)",
	},
	{ pattern: /\bgit\s+reset\s+--hard\b/, label: "git reset --hard" },
	{ pattern: /\bgit\s+clean\b[^\n;|&]*\s-[a-zA-Z]*f/, label: "git clean -f" },
	{
		pattern: /\bgit\s+(?:checkout\s+--\s+\.|restore\s+(?:--staged\s+)?\.)(?:\s|$|[;&|])/,
		label: "discard working-tree changes",
	},
	{ pattern: /\b(?:curl|wget)\b[^\n|]*\|\s*(?:env\s+)?(?:sh|bash|zsh|fish)\b/, label: "remote script piped to shell" },
	{ pattern: /\bdd\b[^\n;|&]*\bof=\/dev\//, label: "raw block-device write (dd)" },
	{ pattern: /\bmkfs(?:\.[a-z0-9]+)?\b/, label: "filesystem format (mkfs)" },
	{ pattern: /\bchmod\b[^\n;|&]*(?:-R|--recursive)[^\n;|&]*\b0?777\b/, label: "recursive world-writable chmod 777" },
	{
		pattern:
			/(?:^|[;&|]\s*|\$\(\s*|\b(?:env|command)\s+(?:[A-Z_][A-Z0-9_]*=\S+\s+)*)zellij\b[^\n;|&]*\b(?:action|ac)\s+(?:write|write-chars|paste|send-keys|dump-screen|new-pane|edit|pipe|close-pane|close-tab|kill-session|kill-all-sessions|delete-session|delete-all-sessions)\b/,
		label: "zellij pane/session IPC action",
	},
	{
		pattern:
			/(?:^|[;&|]\s*|\$\(\s*|\b(?:env|command)\s+(?:[A-Z_][A-Z0-9_]*=\S+\s+)*)zellij(?:\s+(?:-[a-zA-Z]+|--[a-z-]+)(?:\s+\S+)?)*\s+(?:run|r|edit|e|pipe|kill-session|k|kill-all-sessions|ka|delete-session|d|delete-all-sessions|da)\b/,
		label: "zellij pane/session control command",
	},
];

const SENSITIVE_SHELL_SUBPATHS = [
	".ssh/",
	".ssh ",
	".gnupg",
	".aws/",
	".config/dot/secrets",
	".config/chezmoi/key.txt",
	".config/gh/hosts.yml",
	".pi/agent/auth.json",
	".pi/agent/mcp-auth.json",
	".gemini/oauth_creds.json",
	".gemini/antigravity-cli/antigravity-oauth-token",
	".netrc",
	".git-credentials",
];

function referencesSensitivePath(command: string): string | null {
	const normalized = `${command} `;
	for (const rel of SENSITIVE_SHELL_SUBPATHS) {
		const trimmed = rel.trimEnd();
		const variants = [`~/${rel}`, `$HOME/${rel}`, `\${HOME}/${rel}`];
		if (HOME) variants.push(`${HOME}/${rel}`);
		if (variants.some((needle) => normalized.includes(needle))) {
			return `shell reference to sensitive path (~/${trimmed})`;
		}
	}
	return null;
}

export function checkDangerousBash(command: string): string | null {
	const trimmed = command.trim();
	if (!trimmed) return null;
	for (const rule of DANGEROUS_RULES) {
		if (rule.pattern.test(trimmed)) return rule.label;
	}
	return referencesSensitivePath(trimmed);
}

export default function (pi: ExtensionAPI) {
	pi.on("tool_call", async (event, ctx) => {
		if (event.toolName !== "bash") return undefined;
		const command = typeof event.input.command === "string" ? event.input.command : "";
		const reason = checkDangerousBash(command);
		if (!reason) return undefined;
		if (!ctx.hasUI) {
			return { block: true, reason: `Blocked dangerous bash command (${reason}) in non-interactive mode` };
		}
		const preview = command.length > 240 ? `${command.slice(0, 237)}...` : command;
		const allowed = await ctx.ui.confirm(`Confirm bash: ${reason}`, `Command:\n${preview}`);
		if (!allowed) {
			return { block: true, reason: `Blocked by user (${reason})` };
		}
		return undefined;
	});
}
