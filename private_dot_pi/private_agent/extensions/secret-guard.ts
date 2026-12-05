/**
 * Secret & path guard for Pi file, LSP, and media tools (`read`, `edit`, `write`, `grep`, `find`,
 * `ls`, `lsp`, `transcribe_file`).
 *
 * Resolves `~`, relative paths, and symlinks (walking up to the nearest existing ancestor, failing
 * closed past the hop limit) so credential stores, private keys, shell histories, harness self-mods,
 * and `.env` files stay blocked while normal repository files require zero confirmation prompts.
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
	".pi/agent/mcp.json",
	".pi/agent/mcp-auth.json",
	".pi/agent/models.json",
	".pi/agent/models-store.json",
	".pi/agent/sessions",
	".gemini/oauth_creds.json",
	".gemini/antigravity/mcp_oauth_tokens.json",
	".gemini/antigravity-cli/antigravity-oauth-token",
	".gemini/antigravity-cli/conversations",
	".gemini/antigravity-cli/brain",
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
	".config/configstore/firebase-tools.json",
	".sonar",
	".databrickscfg",
	".databricks",
	".genie",
	".kaggle",
];

// Harness configs/extensions remain readable for debugging, but agents cannot self-modify them.
const WRITE_ONLY_HOME_DENY_RELATIVE = [
	".pi/agent/agents",
	".pi/agent/extensions",
	".pi/agent/git",
	".pi/agent/keybindings.json",
	".pi/agent/lsp.json",
	".pi/agent/pi-voice.json",
	".pi/agent/prompts",
	".pi/agent/settings.json",
	".pi/agent/skills",
	".pi/agent/themes",
	".pi/agent/trust.json",
	".gemini/antigravity-cli/settings.json",
	".gemini/antigravity-cli/keybindings.json",
	".gemini/antigravity-cli/display.py",
	".gemini/antigravity-cli/guard.py",
	".gemini/config/config.json",
	".gemini/config/hooks.json",
	".copilot/settings.json",
	".claude/settings.json",
	".claude/settings.local.json",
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
const CASE_INSENSITIVE = process.platform === "darwin";

interface SymlinkResolution {
	resolved: string;
	limitExceeded: boolean;
}

/**
 * Resolve symlinks strictly left-to-right (POSIX order) before applying `..`,
 * so `<symlink>/..` never collapses lexically past a symlink into another directory.
 */
function resolveWithSymlinks(target: string): SymlinkResolution {
	const parsedRoot = path.parse(target).root || path.sep;
	let current = parsedRoot;
	const queue = target
		.slice(parsedRoot.length)
		.split(/[\\/]+/)
		.filter((seg) => seg.length > 0);
	let hops = 0;

	while (queue.length > 0) {
		const segment = queue.shift()!;
		if (segment === ".") continue;
		if (segment === "..") {
			current = path.dirname(current);
			continue;
		}
		const candidate = path.join(current, segment);
		let stats: fs.Stats | undefined;
		try {
			stats = fs.lstatSync(candidate);
		} catch (error) {
			const code = (error as NodeJS.ErrnoException | undefined)?.code;
			if (code === "ELOOP") {
				return { resolved: candidate, limitExceeded: true };
			}
			// Nonexistent component: advance lexically without following non-existent targets.
			current = candidate;
			continue;
		}
		if (!stats.isSymbolicLink()) {
			current = candidate;
			continue;
		}
		hops += 1;
		if (hops > MAX_SYMLINK_HOPS) {
			return { resolved: candidate, limitExceeded: true };
		}
		let rawTarget: string;
		try {
			rawTarget = fs.readlinkSync(candidate);
		} catch {
			return { resolved: candidate, limitExceeded: true };
		}
		const linkRoot = path.parse(rawTarget).root;
		const linkSegments = rawTarget
			.slice(linkRoot.length)
			.split(/[\\/]+/)
			.filter((seg) => seg.length > 0);
		if (linkRoot) {
			current = linkRoot;
		}
		queue.unshift(...linkSegments);
	}
	return { resolved: current, limitExceeded: false };
}

function normalizeForCompare(p: string): string {
	return CASE_INSENSITIVE ? p.toLowerCase() : p;
}

const HOME_DENY_PREFIXES = HOME_DENY_RELATIVE.map((rel) => resolveWithSymlinks(path.join(HOME, rel)).resolved);
const WRITE_ONLY_HOME_DENY_PREFIXES = WRITE_ONLY_HOME_DENY_RELATIVE.map(
	(rel) => resolveWithSymlinks(path.join(HOME, rel)).resolved,
);
const CONFIG_DIR = resolveWithSymlinks(path.join(HOME, ".config")).resolved;
const GIT_CONFIG_DIR = resolveWithSymlinks(path.join(HOME, ".config/git")).resolved;

function expandInputPath(rawPath: string, cwd: string): string {
	if (rawPath === "~") return HOME;
	// Preserve `..` segments after symlinks for left-to-right resolution instead of path.join()/resolve().
	if (rawPath.startsWith("~/")) return `${HOME.replace(/[\\/]+$/, "")}${path.sep}${rawPath.slice(2)}`;
	if (path.isAbsolute(rawPath)) return rawPath;
	return `${cwd.replace(/[\\/]+$/, "")}${path.sep}${rawPath}`;
}

function isUnderPath(candidate: string, prefix: string): boolean {
	const left = normalizeForCompare(candidate);
	const right = normalizeForCompare(prefix);
	const prefixWithSep = right.endsWith(path.sep) ? right : right + path.sep;
	return left === right || left.startsWith(prefixWithSep);
}

function isProtectedProfilePath(candidate: string): boolean {
	const dir = path.dirname(candidate);
	const base = path.basename(candidate).toLowerCase();
	const normConfig = normalizeForCompare(CONFIG_DIR);
	if (normalizeForCompare(dir) === normConfig && base.startsWith("dot.") && base.endsWith(".yaml")) {
		return true;
	}
	if (normalizeForCompare(dir) === normalizeForCompare(GIT_CONFIG_DIR) && base.startsWith("config.")) {
		return true;
	}
	const normCandidate = normalizeForCompare(candidate);
	const configPrefix = normConfig.endsWith(path.sep) ? normConfig : normConfig + path.sep;
	if (normCandidate.startsWith(configPrefix)) {
		const firstSegment =
			normCandidate
				.slice(configPrefix.length)
				.split(/[\\/]+/)[0]
				?.toLowerCase() ?? "";
		if (firstSegment.startsWith("gws-")) {
			return true;
		}
	}
	return false;
}

const SEARCH_TOOLS = new Set(["grep", "find", "ls"]);
const WRITE_TOOLS = new Set(["write", "edit"]);
const GUARDED_TOOLS = new Set(["read", "write", "edit", "grep", "find", "ls", "lsp", "transcribe_file"]);

export function checkBlockedPath(rawPath: string, cwd: string, toolName: string): string | null {
	if (rawPath.includes("\0")) return "Path contains NUL byte";
	const expanded = expandInputPath(rawPath, cwd);
	const { resolved, limitExceeded } = resolveWithSymlinks(expanded);
	if (limitExceeded) {
		return `Symlink resolution exceeded hop limit (${MAX_SYMLINK_HOPS}): ${rawPath}`;
	}
	const candidates = resolved === path.resolve(expanded) ? [resolved] : [path.resolve(expanded), resolved];
	const isSearch = SEARCH_TOOLS.has(toolName);
	const isWrite = WRITE_TOOLS.has(toolName);

	for (const candidate of candidates) {
		for (const denied of HOME_DENY_PREFIXES) {
			if (isUnderPath(candidate, denied)) {
				return `Protected credential or private path: ${rawPath}`;
			}
			if (isSearch && isUnderPath(denied, candidate)) {
				return `Search path would traverse protected credential directory: ${rawPath}`;
			}
		}

		if (isProtectedProfilePath(candidate)) {
			return `Protected local profile path: ${rawPath}`;
		}
		if (isSearch && (isUnderPath(CONFIG_DIR, candidate) || isUnderPath(GIT_CONFIG_DIR, candidate))) {
			return `Search path would traverse protected config directory: ${rawPath}`;
		}

		if (isWrite) {
			for (const denied of WRITE_ONLY_HOME_DENY_PREFIXES) {
				if (isUnderPath(candidate, denied)) {
					return `Protected harness config/extension path (read-only): ${rawPath}`;
				}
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

		if (isWrite) {
			const segments = candidate.split(path.sep).map((segment) => (CASE_INSENSITIVE ? segment.toLowerCase() : segment));
			if (segments.includes(".git")) {
				return "Direct writes inside .git/ are blocked; use git commands instead";
			}
		}
	}
	return null;
}

export default function (pi: ExtensionAPI) {
	pi.on("tool_call", async (event, ctx) => {
		if (!GUARDED_TOOLS.has(event.toolName)) {
			return undefined;
		}
		const input = event.input as { path?: unknown; filePath?: unknown };
		let rawPath: string;
		let effectiveTool = event.toolName;
		if (event.toolName === "lsp") {
			if (input.filePath === undefined || input.filePath === null || input.filePath === "") {
				rawPath = ctx.cwd;
				effectiveTool = "ls";
			} else if (typeof input.filePath !== "string" || !input.filePath.trim()) {
				return { block: true, reason: "Invalid empty filePath" };
			} else {
				rawPath = input.filePath;
				effectiveTool = "read";
			}
		} else if (event.toolName === "transcribe_file") {
			if (typeof input.path !== "string" || !input.path.trim()) {
				return { block: true, reason: "Invalid empty media path" };
			}
			const trimmed = input.path.trim();
			rawPath = trimmed.startsWith("@") ? trimmed.slice(1) : trimmed;
			effectiveTool = "read";
		} else if (SEARCH_TOOLS.has(event.toolName) && (input.path === undefined || input.path === null)) {
			rawPath = ctx.cwd;
		} else if (typeof input.path !== "string" || !input.path.trim()) {
			return { block: true, reason: "Invalid empty file path" };
		} else {
			rawPath = input.path;
		}
		const reason = checkBlockedPath(rawPath, ctx.cwd, effectiveTool);
		if (reason) {
			if (ctx.hasUI) ctx.ui.notify(`Blocked ${event.toolName}: ${reason}`, "warning");
			return { block: true, reason };
		}
		return undefined;
	});
}
