/**
 * Secret & path guard for Pi built-in file tools (`read`, `edit`, `write`).
 *
 * Resolves `~`, relative paths, and symlinks (walking up to the nearest existing ancestor)
 * so credential stores, private keys, shell histories, and `.env` files stay blocked while
 * normal repository files require zero confirmation prompts.
 */

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const HOME = os.homedir();

const HOME_DENY_RELATIVE = [
	".ssh",
	".gnupg",
	".aws",
	".azure",
	".kube",
	".config/gcloud",
	".config/gh/hosts.yml",
	".config/gws",
	".config/bf",
	".config/dot/secrets",
	".config/dot.yaml",
	".config/chezmoi/key.txt",
	".config/chezmoi/chezmoi.toml",
	".config/chezmoi/chezmoistate.boltdb",
	".config/acli",
	".config/cf",
	".config/pup",
	".config/atuin",
	".config/git/config.local",
	".config/git/allowed_signers.local",
	".config/pip/pip.conf",
	".config/uv/uv.toml",
	".config/opencode",
	".config/github-copilot",
	".local/share/atuin",
	".local/share/keyrings",
	".local/share/opencode",
	".local/share/fish/fish_history",
	".bash_history",
	".zsh_history",
	".netrc",
	".pgpass",
	".my.cnf",
	".git-credentials",
	".npmrc",
	".pypirc",
	".docker/config.json",
	".terraform.d/credentials.tfrc.json",
	".cargo/credentials.toml",
	".m2/settings.xml",
	".gradle/gradle.properties",
	".dbt/profiles.yml",
	".snowflake",
	".snowsql",
	".vault-token",
	".private.fish",
	".pi/agent/auth.json",
	".pi/agent/mcp-auth.json",
	".pi/agent/models.json",
	".pi/agent/models-store.json",
	".pi/agent/sessions",
	".gemini/oauth_creds.json",
	".gemini/antigravity/mcp_oauth_tokens.json",
	".gemini/antigravity-cli/antigravity-oauth-token",
	".gemini/config/mcp_config.json",
	".copilot/config.json",
	".copilot/mcp-config.json",
	".claude/.credentials.json",
	".claude.json",
	".claude/projects",
	".agents/sessions",
	".agentsview",
	".cache/huggingface/token",
	".cache/huggingface/stored_tokens",
	".config/Bitwarden CLI",
	".databrickscfg",
	".databricks",
	".genie",
	".kaggle",
];

const EXACT_SENSITIVE_BASENAMES = new Set([
	".env",
	".envrc",
	".npmrc",
	".pypirc",
	".netrc",
	"id_rsa",
	"id_ed25519",
	"id_ecdsa",
	"application_default_credentials.json",
]);

const ALLOWED_ENV_TEMPLATES = new Set([".env.example", ".env.sample", ".env.template", ".env.dist"]);

const SENSITIVE_EXTENSIONS = new Set([".pem", ".key", ".p12", ".pfx"]);

const MAX_SYMLINK_HOPS = 16;

function resolveWithSymlinks(target: string, depth = 0): string {
	const absolute = path.resolve(target);
	if (depth >= MAX_SYMLINK_HOPS) return absolute;
	const tail: string[] = [];
	let cursor = absolute;
	while (true) {
		try {
			const real = fs.realpathSync(cursor);
			return tail.length > 0 ? path.join(real, ...tail.reverse()) : real;
		} catch {
			try {
				if (fs.lstatSync(cursor).isSymbolicLink()) {
					const rawTarget = fs.readlinkSync(cursor);
					let baseDir = path.dirname(cursor);
					if (!path.isAbsolute(rawTarget)) {
						try {
							baseDir = fs.realpathSync(baseDir);
						} catch {
							/* keep lexical parent if parent is also dangling */
						}
					}
					const resolvedTarget = resolveWithSymlinks(path.resolve(baseDir, rawTarget), depth + 1);
					return tail.length > 0 ? path.join(resolvedTarget, ...tail.reverse()) : resolvedTarget;
				}
			} catch {
				/* cursor does not exist; walk up to parent */
			}
			const parent = path.dirname(cursor);
			if (parent === cursor) return absolute;
			tail.push(path.basename(cursor));
			cursor = parent;
		}
	}
}

const HOME_DENY_PREFIXES = HOME_DENY_RELATIVE.map((rel) => resolveWithSymlinks(path.join(HOME, rel)));

function expandInputPath(rawPath: string, cwd: string): string {
	if (rawPath === "~") return HOME;
	if (rawPath.startsWith("~/")) return path.join(HOME, rawPath.slice(2));
	return path.isAbsolute(rawPath) ? rawPath : path.resolve(cwd, rawPath);
}

function isUnderPath(candidate: string, prefix: string): boolean {
	return candidate === prefix || candidate.startsWith(prefix + path.sep);
}

function checkBlockedPath(rawPath: string, cwd: string, toolName: string): string | null {
	if (rawPath.includes("\0")) return "Path contains NUL byte";
	const expanded = expandInputPath(rawPath, cwd);
	const resolved = resolveWithSymlinks(expanded);
	const candidates = resolved === path.resolve(expanded) ? [resolved] : [path.resolve(expanded), resolved];

	for (const candidate of candidates) {
		for (const denied of HOME_DENY_PREFIXES) {
			if (isUnderPath(candidate, denied)) {
				return `Protected credential or private path: ${rawPath}`;
			}
		}

		const base = path.basename(candidate).toLowerCase();
		if (EXACT_SENSITIVE_BASENAMES.has(base)) {
			return `Protected secret file: ${base}`;
		}
		if (base.startsWith(".env.") && !ALLOWED_ENV_TEMPLATES.has(base)) {
			return `Protected environment file: ${base}`;
		}
		const ext = path.extname(base);
		if (SENSITIVE_EXTENSIONS.has(ext)) {
			return `Protected key/certificate file (${ext})`;
		}

		if (toolName === "write" || toolName === "edit") {
			const segments = candidate.split(path.sep);
			if (segments.includes(".git")) {
				return "Direct writes inside .git/ are blocked; use git commands instead";
			}
		}
	}
	return null;
}

export default function (pi: ExtensionAPI) {
	pi.on("tool_call", async (event, ctx) => {
		if (event.toolName !== "read" && event.toolName !== "write" && event.toolName !== "edit") {
			return undefined;
		}
		const rawPath = (event.input as { path?: unknown }).path;
		if (typeof rawPath !== "string" || !rawPath.trim()) {
			return { block: true, reason: "Invalid empty file path" };
		}
		const reason = checkBlockedPath(rawPath, ctx.cwd, event.toolName);
		if (reason) {
			if (ctx.hasUI) ctx.ui.notify(`Blocked ${event.toolName}: ${reason}`, "warning");
			return { block: true, reason };
		}
		return undefined;
	});
}
