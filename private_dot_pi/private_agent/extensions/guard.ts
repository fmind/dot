/**
 * Unified secret-path and destructive-bash guard for Pi (`read`, `write`, `edit`, `grep`,
 * `find`, `ls`, `transcribe_file`, `bash`).
 *
 * Loads the canonical policy from `~/.agents/guard-policy.json` (shared with Antigravity's
 * `guard.py`), verifying `~/.agents` and opening the policy via `O_NOFOLLOW` + `fstat`.
 */

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const HOME = os.homedir().replace(/[\\/]+$/, "") || "/";
const CASE_INSENSITIVE = process.platform === "darwin";
const MAX_SYMLINK_HOPS = 16;
const MAX_POLICY_BYTES = 512 * 1024;
const MAX_COMMAND_SCAN_CHARS = 16_384;
const URI_SCHEME_RE = /^[a-zA-Z][a-zA-Z0-9+.-]*:/;
const ANSI_ESCAPE_RE = /\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))/g;
const CONTROL_RE = /[\x00-\x1f\x7f-\x9f]/g;
const SHELL_PATH_TOKEN_RE = /(^|[\s=:,;(&|<>{}[`])((?:\0home\/|\/)[^\s;&|)<>{}`:,\]]*)/g;
const SHELL_WRITE_RE =
	/>|\b(?:rm|mv|cp|ln|tee|chmod|chown|chgrp|install|truncate|touch|dd|patch|mkdir|rmdir|unlink|shred|rsync|tar|unzip|curl|wget)\b|\b(?:sed|perl|ruby|yq|awk)\s+(?:-[^\s]+\s+){0,3}-[^\s]*[ie]|\b(?:python[\d.]*|node)\s+(?:-[^\s]+\s+){0,3}(?:-(?:[^\s]*[cep]|-(?:eval|print))\b|-(?:\s|$)|<<)/;
const PATH_KEYS = ["path", "filePath", "file_path"] as const;
const SEARCH_TOOLS = new Set(["grep", "find", "ls"]);
const WRITE_TOOLS = new Set(["write", "edit"]);
const FILE_TOOLS = new Set(["read", "write", "edit", "grep", "find", "ls", "transcribe_file"]);

interface ProfileRule {
	dir: string;
	prefix?: string;
	suffix?: string;
	dirPrefix?: string;
}

interface CommandRule {
	pattern: RegExp;
	label: string;
	action: "confirm" | "deny";
}

interface GuardPolicy {
	homeDeny: string[];
	writeDeny: string[];
	profiles: ProfileRule[];
	shellProfilePrefixes: string[];
	exactBasenames: Set<string>;
	allowedEnv: Set<string>;
	sensitiveExts: Set<string>;
	rules: CommandRule[];
}

export interface BashDecision {
	severity: "deny" | "confirm";
	label: string;
	matchStart?: number;
	matchEnd?: number;
}

interface SymlinkResolution {
	resolved: string;
	limitExceeded: boolean;
}

function norm(value: string): string {
	return CASE_INSENSITIVE ? value.toLowerCase() : value;
}

function readStringArray(raw: Record<string, unknown>, key: string): string[] {
	const value = raw[key];
	if (!Array.isArray(value) || !value.every((item): item is string => typeof item === "string" && item.length > 0)) {
		throw new Error(`Invalid guard policy list: ${key}`);
	}
	return value;
}

function checkSafeStat(stats: fs.Stats, isDir: boolean, label: string): string | null {
	const okKind = isDir ? stats.isDirectory() : stats.isFile();
	if (stats.isSymbolicLink() || !okKind) {
		return `${label} has unexpected file type`;
	}
	const uid = process.getuid?.();
	if (uid !== undefined && stats.uid !== undefined && stats.uid !== 0 && stats.uid !== uid) {
		return `${label} has unsafe file ownership`;
	}
	if (stats.mode !== undefined && (stats.mode & 0o022) !== 0) {
		return `${label} has unsafe group/world write permissions`;
	}
	return null;
}

function readSafePolicyJson(homeDir: string): { parsed?: Record<string, unknown>; error?: string } {
	const agentsDir = path.join(homeDir, ".agents");
	const dirFlags = fs.constants.O_RDONLY | (fs.constants.O_NOFOLLOW ?? 0) | (fs.constants.O_DIRECTORY ?? 0);
	let dirFd: number | undefined;
	try {
		dirFd = fs.openSync(agentsDir, dirFlags);
		const dirErr = checkSafeStat(fs.fstatSync(dirFd), true, "Guard policy directory");
		if (dirErr) return { error: dirErr };
	} catch (error) {
		return { error: error instanceof Error ? error.message : "Cannot inspect guard policy directory" };
	} finally {
		if (dirFd !== undefined) fs.closeSync(dirFd);
	}

	const policyPath = path.join(agentsDir, "guard-policy.json");
	const fileFlags = fs.constants.O_RDONLY | (fs.constants.O_NOFOLLOW ?? 0);
	let fd: number | undefined;
	try {
		fd = fs.openSync(policyPath, fileFlags);
		const stats = fs.fstatSync(fd);
		const fileErr = checkSafeStat(stats, false, "Guard policy");
		if (fileErr) return { error: fileErr };
		if (stats.size !== undefined && stats.size > MAX_POLICY_BYTES) {
			return { error: "Guard policy exceeds size limit" };
		}
		const chunks: Buffer[] = [];
		let total = 0;
		const buf = Buffer.alloc(16_384);
		while (total <= MAX_POLICY_BYTES) {
			const n = fs.readSync(fd, buf, 0, Math.min(buf.length, MAX_POLICY_BYTES + 1 - total), null);
			if (n === 0) break;
			chunks.push(Buffer.from(buf.subarray(0, n)));
			total += n;
		}
		if (total > MAX_POLICY_BYTES) return { error: "Guard policy exceeds size limit" };
		const parsed = JSON.parse(Buffer.concat(chunks, total).toString("utf8")) as Record<string, unknown>;
		if (!parsed || typeof parsed !== "object" || parsed.version !== 1) {
			return { error: "Guard policy has unsupported schema" };
		}
		return { parsed };
	} catch (error) {
		return { error: error instanceof Error ? error.message : "Failed to load guard policy" };
	} finally {
		if (fd !== undefined) fs.closeSync(fd);
	}
}

function parseProfiles(raw: Record<string, unknown>): ProfileRule[] {
	const entries = raw.protected_profiles;
	if (!Array.isArray(entries) || entries.length === 0) {
		throw new Error("Invalid protected_profiles in guard policy");
	}
	return entries.map((entry) => {
		if (!entry || typeof entry !== "object") throw new Error("Invalid protected_profiles entry");
		const obj = entry as Record<string, unknown>;
		if (typeof obj.dir !== "string" || !obj.dir) throw new Error("Invalid protected_profiles.dir");
		const rule: ProfileRule = { dir: obj.dir };
		if (obj.prefix !== undefined) {
			if (typeof obj.prefix !== "string" || !obj.prefix) throw new Error("Invalid protected_profiles.prefix");
			rule.prefix = obj.prefix.toLowerCase();
		}
		if (obj.suffix !== undefined) {
			if (typeof obj.suffix !== "string" || !obj.suffix) throw new Error("Invalid protected_profiles.suffix");
			rule.suffix = obj.suffix.toLowerCase();
		}
		if (obj.dir_prefix !== undefined) {
			if (typeof obj.dir_prefix !== "string" || !obj.dir_prefix) {
				throw new Error("Invalid protected_profiles.dir_prefix");
			}
			rule.dirPrefix = obj.dir_prefix.toLowerCase();
		}
		if (!rule.prefix && !rule.dirPrefix) throw new Error("protected_profiles entry requires prefix or dir_prefix");
		return rule;
	});
}

function parseRules(raw: Record<string, unknown>): CommandRule[] {
	const rawRules = raw.dangerous_command_rules;
	if (!Array.isArray(rawRules) || rawRules.length === 0) {
		throw new Error("Invalid dangerous_command_rules in guard policy");
	}
	return rawRules.map((item) => {
		if (!item || typeof item !== "object") throw new Error("Invalid rule entry in guard policy");
		const obj = item as Record<string, unknown>;
		if (typeof obj.pattern !== "string" || typeof obj.label !== "string") {
			throw new Error("Invalid rule entry in guard policy");
		}
		const action = obj.action === undefined ? "confirm" : obj.action;
		if (action !== "confirm" && action !== "deny") {
			throw new Error(`Invalid rule action in guard policy: ${String(action)}`);
		}
		return { pattern: new RegExp(obj.pattern), label: obj.label, action };
	});
}

function loadGuardPolicy(homeDir: string): { policy?: GuardPolicy; error?: string } {
	const read = readSafePolicyJson(homeDir);
	if (!read.parsed) return { error: read.error };
	try {
		const raw = read.parsed;
		const homeDeny = readStringArray(raw, "home_deny_relative");
		const writeDeny = readStringArray(raw, "write_only_home_deny_relative");
		return {
			policy: {
				homeDeny,
				writeDeny,
				profiles: parseProfiles(raw),
				shellProfilePrefixes: readStringArray(raw, "protected_shell_profile_prefixes"),
				exactBasenames: new Set(readStringArray(raw, "exact_sensitive_basenames").map((s) => s.toLowerCase())),
				allowedEnv: new Set(readStringArray(raw, "allowed_env_templates").map((s) => s.toLowerCase())),
				sensitiveExts: new Set(readStringArray(raw, "sensitive_extensions").map((s) => s.toLowerCase())),
				rules: parseRules(raw),
			},
		};
	} catch (error) {
		return { error: error instanceof Error ? error.message : "Failed to parse guard policy" };
	}
}

/** Resolve symlinks strictly left-to-right (POSIX order) before applying `..`. */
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
			if ((error as NodeJS.ErrnoException | undefined)?.code === "ELOOP") {
				return { resolved: candidate, limitExceeded: true };
			}
			current = candidate;
			continue;
		}
		if (!stats.isSymbolicLink()) {
			current = candidate;
			continue;
		}
		hops += 1;
		if (hops > MAX_SYMLINK_HOPS) return { resolved: candidate, limitExceeded: true };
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
		if (linkRoot) current = linkRoot;
		queue.unshift(...linkSegments);
	}
	return { resolved: current, limitExceeded: false };
}

function expandHomeVariants(relPaths: readonly string[]): string[] {
	const seen = new Set<string>();
	for (const rel of relPaths) {
		const lexical = path.normalize(path.join(HOME, rel));
		seen.add(lexical);
		seen.add(resolveWithSymlinks(lexical).resolved);
	}
	return [...seen];
}

const LOADED = loadGuardPolicy(HOME);
const HOME_DENY_PREFIXES = expandHomeVariants(LOADED.policy?.homeDeny ?? []);
const WRITE_ONLY_HOME_DENY_PREFIXES = expandHomeVariants(LOADED.policy?.writeDeny ?? []);
const PROFILE_ENTRIES = (LOADED.policy?.profiles ?? []).map((rule) => ({
	dirs: expandHomeVariants([rule.dir]),
	rule,
}));
const PROFILE_DIRS = PROFILE_ENTRIES.flatMap((entry) => entry.dirs);
const HOME_ROOTS = (() => {
	const roots: string[] = [];
	if (HOME && HOME !== "/") {
		roots.push(norm(HOME));
		const realHome = norm(resolveWithSymlinks(HOME).resolved.replace(/[\\/]+$/, ""));
		if (realHome && realHome !== "/" && !roots.includes(realHome)) roots.push(realHome);
	}
	return roots;
})();
const USERNAME = (() => {
	try {
		return os.userInfo().username || "";
	} catch {
		return "";
	}
})();

function expandInputPath(rawPath: string, cwd: string): { expanded?: string; error?: string } {
	if (URI_SCHEME_RE.test(rawPath)) {
		let parsed: URL;
		try {
			parsed = new URL(rawPath);
		} catch {
			return { error: `Invalid URI path: ${rawPath}` };
		}
		if (parsed.protocol !== "file:") return { error: `Unsupported URI scheme in path: ${parsed.protocol}` };
		if (parsed.hostname && parsed.hostname.toLowerCase() !== "localhost") {
			return { error: `Remote file URI host rejected: ${parsed.hostname}` };
		}
		let decoded: string;
		try {
			decoded = decodeURIComponent(parsed.pathname);
		} catch {
			return { error: `Malformed percent-encoding in file URI: ${rawPath}` };
		}
		if (decoded.includes("\0") || !decoded.startsWith("/")) return { error: `Invalid file URI path: ${rawPath}` };
		return { expanded: decoded };
	}
	if (rawPath === "~") return { expanded: HOME };
	if (rawPath.startsWith("~/")) return { expanded: `${HOME}${path.sep}${rawPath.slice(2)}` };
	if (path.isAbsolute(rawPath)) return { expanded: rawPath };
	const effectiveCwd = (cwd || process.cwd()).replace(/[\\/]+$/, "") || "/";
	return { expanded: `${effectiveCwd}${path.sep}${rawPath}` };
}

function isUnderPath(candidate: string, prefix: string): boolean {
	const left = norm(candidate);
	const right = norm(prefix);
	const prefixWithSep = right.endsWith(path.sep) ? right : right + path.sep;
	return left === right || left.startsWith(prefixWithSep);
}

function isProtectedProfilePath(candidate: string): boolean {
	const dir = norm(path.dirname(candidate));
	const base = path.basename(candidate).toLowerCase();
	const normCand = norm(candidate);
	for (const { dirs, rule } of PROFILE_ENTRIES) {
		if (
			rule.prefix &&
			base.startsWith(rule.prefix) &&
			base.endsWith(rule.suffix ?? "") &&
			dirs.some((d) => dir === norm(d))
		) {
			return true;
		}
		if (rule.dirPrefix) {
			for (const d of dirs) {
				const dNorm = norm(d);
				const prefix = dNorm.endsWith(path.sep) ? dNorm : dNorm + path.sep;
				if (normCand.startsWith(prefix)) {
					const first =
						normCand
							.slice(prefix.length)
							.split(/[\\/]+/)[0]
							?.toLowerCase() ?? "";
					if (first.startsWith(rule.dirPrefix)) return true;
				}
			}
		}
	}
	return false;
}

export function checkBlockedPath(rawPath: string, cwd: string, toolName: string): string | null {
	if (!LOADED.policy) return LOADED.error ?? "Guard policy unavailable";
	if (rawPath.includes("\0")) return "Path contains NUL byte";
	const expandedResult = expandInputPath(rawPath, cwd);
	if (expandedResult.error || !expandedResult.expanded) return expandedResult.error ?? "Invalid path";
	const expanded = expandedResult.expanded;
	const { resolved, limitExceeded } = resolveWithSymlinks(expanded);
	if (limitExceeded) return `Symlink resolution exceeded hop limit (${MAX_SYMLINK_HOPS}): ${rawPath}`;

	const lexical = path.resolve(expanded);
	const candidates = resolved === lexical ? [resolved] : [lexical, resolved];
	const isSearch = SEARCH_TOOLS.has(toolName);
	const isWrite = WRITE_TOOLS.has(toolName);
	const policy = LOADED.policy;

	for (const candidate of candidates) {
		for (const denied of HOME_DENY_PREFIXES) {
			if (isUnderPath(candidate, denied)) return `Protected credential or private path: ${rawPath}`;
			if (isSearch && isUnderPath(denied, candidate)) {
				return `Search path would traverse protected credential directory: ${rawPath}`;
			}
		}
		if (isProtectedProfilePath(candidate)) return `Protected local profile path: ${rawPath}`;
		if (isSearch && PROFILE_DIRS.some((d) => isUnderPath(d, candidate))) {
			return `Search path would traverse protected config directory: ${rawPath}`;
		}
		if (isWrite && WRITE_ONLY_HOME_DENY_PREFIXES.some((denied) => isUnderPath(candidate, denied))) {
			return `Protected harness config/extension path (read-only): ${rawPath}`;
		}
		const base = path.basename(candidate).toLowerCase();
		if (policy.exactBasenames.has(base)) return `Protected secret file: ${base}`;
		if (base.startsWith(".env.") && !policy.allowedEnv.has(base)) return `Protected environment file: ${base}`;
		const ext = path.extname(base);
		if (policy.sensitiveExts.has(ext)) return `Protected key/certificate file (${ext})`;
		if (isWrite && candidate.split(path.sep).map(norm).includes(".git")) {
			return "Direct writes inside .git/ are blocked; use git commands instead";
		}
	}
	return null;
}

function escapeRegExp(value: string): string {
	return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function stripShellQuotesAndEscapes(command: string): string {
	return command.replaceAll('"', "").replaceAll("'", "").replace(/\\\n/g, "").replace(/\\(.)/g, "$1");
}

function normalizeShellForPaths(dequoted: string): string {
	let collapsed = dequoted.replace(/\/+/g, "/");
	while (collapsed.includes("/./")) collapsed = collapsed.replaceAll("/./", "/");
	collapsed = collapsed.replace(/\/\.(?=$|[\s/;&|)<>{}`])/g, "");
	let text = norm(collapsed);

	const homeVar = CASE_INSENSITIVE ? "home" : "HOME";
	const prefixes = ["~/", `$${homeVar}/`, `$\{${homeVar}}/`];
	if (USERNAME) prefixes.push(norm(`~${USERNAME}/`));
	for (const root of HOME_ROOTS) prefixes.push(`${root}/`);
	for (const prefix of prefixes) {
		text = text.replace(new RegExp(`(^|[\\s=:,;(&|<>{}[\\\`])${escapeRegExp(prefix)}`, "g"), "$1\0home/");
	}

	const canonicalHome = HOME_ROOTS[0] ?? "/\0home";
	return text.replace(SHELL_PATH_TOKEN_RE, (full, delim: string, tok: string) => {
		if (!tok.includes("..")) return full;
		const normed = tok.startsWith("\0home/")
			? path.normalize(path.join(canonicalHome, tok.slice(6)))
			: path.normalize(tok);
		for (const root of HOME_ROOTS) {
			if (normed === root) return `${delim}\0home/`;
			if (normed.startsWith(`${root}/`)) return `${delim}\0home/${normed.slice(root.length + 1)}`;
		}
		return `${delim}${normed}`;
	});
}

function shellPathMatches(normalized: string, rel: string, prefixOnly = false): boolean {
	const needle = `\0home/${norm(rel)}`;
	let pos = normalized.indexOf(needle, 0);
	while (pos !== -1) {
		const end = pos + needle.length;
		if (prefixOnly || end === normalized.length || " \t\n\r/;&|)<>{}`:,]".includes(normalized[end]!)) return true;
		pos = normalized.indexOf(needle, pos + 1);
	}
	return false;
}

export function sanitizeConfirmPreview(command: string, maxLen = 240, matchStart?: number, _matchEnd?: number): string {
	const clean = (s: string) =>
		s
			.replace(ANSI_ESCAPE_RE, "")
			.replace(/[\r\n\t]/g, " ")
			.replace(CONTROL_RE, "")
			.trim();
	const cleaned = clean(command);
	if (cleaned.length <= maxLen) return cleaned;
	if (matchStart !== undefined && matchStart >= 0 && matchStart < command.length) {
		const tail = clean(command.slice(matchStart, matchStart + maxLen * 4));
		const headLen = Math.max(40, Math.floor(maxLen / 3));
		const tailBudget = Math.max(48, maxLen - headLen - 5);
		const snippet = tail.length <= tailBudget ? tail : `${tail.slice(0, tailBudget - 3)}...`;
		if (snippet && !cleaned.slice(0, maxLen - 3).includes(tail.slice(0, Math.min(tail.length, tailBudget)))) {
			return `${cleaned.slice(0, headLen).trimEnd()} ... ${snippet}`;
		}
	}
	return `${cleaned.slice(0, maxLen - 3)}...`;
}

export function inspectDangerousBash(command: string): BashDecision | null {
	const leading = command.length - command.trimStart().length;
	const trimmed = command.trim();
	if (!trimmed) return null;
	if (!LOADED.policy) return { severity: "deny", label: LOADED.error ?? "Guard policy unavailable" };

	const dequoted = stripShellQuotesAndEscapes(trimmed);
	const normalized = normalizeShellForPaths(dequoted);
	for (const rel of LOADED.policy.homeDeny) {
		if (shellPathMatches(normalized, rel)) {
			return { severity: "deny", label: `shell reference to sensitive path (~/${rel})` };
		}
	}
	for (const prefix of LOADED.policy.shellProfilePrefixes) {
		if (shellPathMatches(normalized, prefix, true)) {
			return { severity: "deny", label: `shell reference to protected profile (~/${prefix}*)` };
		}
	}
	if (SHELL_WRITE_RE.test(trimmed) || SHELL_WRITE_RE.test(dequoted)) {
		for (const rel of LOADED.policy.writeDeny) {
			if (shellPathMatches(normalized, rel)) {
				return { severity: "deny", label: `shell write to protected config/hook path (~/${rel})` };
			}
		}
	}
	if (trimmed.length > MAX_COMMAND_SCAN_CHARS) {
		return { severity: "confirm", label: "oversized shell command (>16 KiB)" };
	}

	let firstConfirm: BashDecision | null = null;
	for (const rule of LOADED.policy.rules) {
		const rawMatch = rule.pattern.exec(trimmed);
		const matched = rawMatch !== null || (dequoted !== trimmed && rule.pattern.test(dequoted));
		if (!matched) continue;
		const decision: BashDecision = rawMatch
			? {
					severity: rule.action,
					label: rule.label,
					matchStart: leading + rawMatch.index,
					matchEnd: leading + rawMatch.index + rawMatch[0].length,
				}
			: { severity: rule.action, label: rule.label };
		if (rule.action === "deny") return decision;
		if (!firstConfirm) firstConfirm = decision;
	}
	return firstConfirm;
}

function collectPathCandidates(raw: string): string[] {
	const variants = new Set<string>([raw]);
	const trimmed = raw.trim();
	if (trimmed) {
		variants.add(trimmed);
		if (trimmed.startsWith("@") && trimmed.length > 1) variants.add(trimmed.slice(1).trim());
	}
	return [...variants];
}

export default function (pi: ExtensionAPI) {
	pi.on("tool_call", async (event, ctx) => {
		if (event.toolName === "bash") {
			const command = typeof event.input.command === "string" ? event.input.command : "";
			const hit = inspectDangerousBash(command);
			if (!hit) return undefined;
			if (hit.severity === "deny") {
				if (ctx.hasUI) ctx.ui.notify(`Blocked bash: ${hit.label}`, "warning");
				return { block: true, reason: `Blocked bash command (${hit.label})` };
			}
			if (!ctx.hasUI) {
				return { block: true, reason: `Blocked dangerous bash command (${hit.label}) in non-interactive mode` };
			}
			const preview = sanitizeConfirmPreview(command, 240, hit.matchStart, hit.matchEnd);
			const allowed = await ctx.ui.confirm(`Confirm bash: ${hit.label}`, `Command:\n${preview}`);
			return allowed ? undefined : { block: true, reason: `Blocked by user (${hit.label})` };
		}

		if (!FILE_TOOLS.has(event.toolName)) return undefined;
		const input = event.input as Record<string, unknown>;
		const rawPaths: string[] = [];
		for (const key of PATH_KEYS) {
			if (input[key] === undefined || input[key] === null) continue;
			if (typeof input[key] !== "string") {
				return { block: true, reason: `Invalid non-string ${key}` };
			}
			if (input[key].trim()) rawPaths.push(input[key]);
		}
		const effectiveTool = event.toolName === "transcribe_file" ? "read" : event.toolName;
		if (rawPaths.length === 0) {
			if (SEARCH_TOOLS.has(effectiveTool)) {
				rawPaths.push(ctx.cwd);
			} else {
				return { block: true, reason: `Invalid empty file path for ${event.toolName}` };
			}
		}
		for (const raw of rawPaths) {
			for (const candidate of collectPathCandidates(raw)) {
				const reason = checkBlockedPath(candidate, ctx.cwd, effectiveTool);
				if (reason) {
					if (ctx.hasUI) ctx.ui.notify(`Blocked ${event.toolName}: ${reason}`, "warning");
					return { block: true, reason };
				}
			}
		}
		return undefined;
	});
}
