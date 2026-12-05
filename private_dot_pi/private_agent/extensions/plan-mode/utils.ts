/**
 * Pure utility functions for Pi plan mode.
 */

// Fail-closed shell metacharacter filter & argv tokenizer for read-only plan mode.
// Native read/grep/find/ls tools cover file inspection, so bash only allows non-writing commands.
const SHELL_META_RE = /[;&|`$<>()\\{}~!\n\r]/;

function tokenizeSimpleCommand(command: string): string[] | null {
	const tokens: string[] = [];
	let current = "";
	let quote: "'" | '"' | null = null;
	let inToken = false;
	for (let i = 0; i < command.length; i++) {
		const ch = command[i]!;
		if (quote) {
			if (ch === quote) {
				quote = null;
			} else {
				current += ch;
			}
			continue;
		}
		if (ch === "'" || ch === '"') {
			quote = ch;
			inToken = true;
		} else if (/\s/.test(ch)) {
			if (inToken) {
				tokens.push(current);
				current = "";
				inToken = false;
			}
		} else {
			current += ch;
			inToken = true;
		}
	}
	if (quote !== null) return null;
	if (inToken) tokens.push(current);
	return tokens;
}

const SIMPLE_READONLY_COMMANDS = new Set([
	"cat",
	"head",
	"tail",
	"grep",
	"ls",
	"lsd",
	"pwd",
	"echo",
	"printf",
	"wc",
	"diff",
	"file",
	"stat",
	"du",
	"df",
	"which",
	"whereis",
	"type",
	"uname",
	"whoami",
	"id",
	"date",
	"uptime",
	"ps",
	"jq",
]);

const GIT_READONLY_SUBCOMMANDS = new Set(["status", "log", "diff", "show", "ls-files", "ls-tree"]);
const GIT_BRANCH_READONLY_FLAGS = new Set(["-a", "--all", "-r", "--remotes", "-v", "-vv", "--list", "--show-current"]);
const GH_READONLY_NOUNS = new Set(["pr", "issue", "repo", "run"]);
const GH_READONLY_VERBS = new Set(["list", "view", "status", "checks", "diff"]);
const NPM_READONLY_VERBS = new Set(["list", "ls", "view", "info", "search", "outdated"]);

export function isSafeCommand(command: string): boolean {
	const trimmed = command.trim();
	if (!trimmed || SHELL_META_RE.test(trimmed)) return false;
	const tokens = tokenizeSimpleCommand(trimmed);
	if (!tokens || tokens.length === 0) return false;
	const [cmd, ...args] = tokens;
	if (!cmd) return false;

	if (SIMPLE_READONLY_COMMANDS.has(cmd)) return true;
	if (cmd === "rg") {
		return !args.some(
			(arg) => arg === "--pre" || arg.startsWith("--pre=") || arg === "--pre-glob" || arg.startsWith("--pre-glob="),
		);
	}
	if (cmd === "git") {
		const sub = args[0]?.toLowerCase();
		if (!sub || sub.startsWith("-")) return false;
		const hasUnsafeGitFlag = args.slice(1).some((arg) => {
			const lower = arg.toLowerCase();
			return lower === "--output" || lower.startsWith("--output=") || lower === "--ext-diff" || lower === "--textconv";
		});
		if (hasUnsafeGitFlag) return false;
		if (GIT_READONLY_SUBCOMMANDS.has(sub)) return true;
		if (sub === "remote")
			return args.length === 1 || (args.length === 2 && (args[1] === "-v" || args[1] === "--verbose"));
		if (sub === "config") return args[1] === "--get" && args.length >= 3;
		if (sub === "branch") return args.slice(1).every((arg) => GIT_BRANCH_READONLY_FLAGS.has(arg));
		return false;
	}
	if (cmd === "gh") {
		const noun = args[0]?.toLowerCase();
		const verb = args[1]?.toLowerCase();
		return Boolean(noun && verb && GH_READONLY_NOUNS.has(noun) && GH_READONLY_VERBS.has(verb));
	}
	if (cmd === "npm") {
		const verb = args[0]?.toLowerCase();
		if (!verb) return false;
		if (NPM_READONLY_VERBS.has(verb)) return true;
		return verb === "audit" && !args.slice(1).some((arg) => arg.toLowerCase() === "fix");
	}
	return false;
}

export interface TodoItem {
	step: number;
	text: string;
	completed: boolean;
}

export function cleanStepText(text: string): string {
	let cleaned = text
		.replace(/\*{1,2}([^*]+)\*{1,2}/g, "$1")
		.replace(/`([^`]+)`/g, "$1")
		.replace(
			/^(Use|Run|Execute|Create|Write|Read|Check|Verify|Update|Modify|Add|Remove|Delete|Install)\s+(the\s+)?/i,
			"",
		)
		.replace(/\s+/g, " ")
		.trim();

	if (cleaned.length > 0) {
		cleaned = cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
	}
	return cleaned;
}

export function extractTodoItems(message: string): TodoItem[] {
	const items: TodoItem[] = [];
	const headers = [...message.matchAll(/\*{0,2}Plan:\*{0,2}\s*\n/gi)];
	if (headers.length === 0) return items;
	const lastHeader = headers[headers.length - 1];
	const planSection = message.slice((lastHeader.index ?? 0) + lastHeader[0].length);
	const numberedPattern = /^\s*(\d+)[.)]\s+(.+)$/gm;

	for (const match of planSection.matchAll(numberedPattern)) {
		const text = match[2]
			.trim()
			.replace(/\*{1,2}$/, "")
			.trim();
		if (text.length > 5 && !text.startsWith("/") && !text.startsWith("-")) {
			const cleaned = cleanStepText(text);
			if (cleaned.length > 3) {
				items.push({ step: items.length + 1, text: cleaned, completed: false });
			}
		}
	}
	return items;
}

export function extractDoneSteps(message: string): number[] {
	const steps: number[] = [];
	for (const match of message.matchAll(/\[DONE\s*:?\s*(\d+)\]/gi)) {
		steps.push(Number(match[1]));
	}
	for (const match of message.matchAll(/\bDone\s*:\s*(\d+)\b/gi)) {
		steps.push(Number(match[1]));
	}
	for (const match of message.matchAll(/\bStep\s*(\d+)\s+(?:is\s+)?(?:done|complete|completed|finished)\b/gi)) {
		steps.push(Number(match[1]));
	}
	return [...new Set(steps)];
}

export function markCompletedSteps(text: string, items: TodoItem[]): number {
	const doneSteps = extractDoneSteps(text);
	let marked = 0;
	for (const step of doneSteps) {
		const item = items.find((t) => t.step === step && !t.completed);
		if (item) {
			item.completed = true;
			marked++;
		}
	}
	return marked;
}

export function allStepsComplete(message: string): boolean {
	return (
		/(?:all|every)\s+steps?\s+(?:are|is\s+)?(?:done|complete|completed|finished)/i.test(message) ||
		/\b(?:the\s+)?plan\s+(?:is\s+)?(?:complete|completed|done)\b/i.test(message)
	);
}
