/**
 * Agent discovery and configuration
 */

import * as fs from "node:fs";
import * as path from "node:path";
import { CONFIG_DIR_NAME, getAgentDir, parseFrontmatter } from "@earendil-works/pi-coding-agent";

export type AgentScope = "user" | "project" | "both";

export interface AgentConfig {
	name: string;
	description: string;
	tools?: string[];
	model?: string;
	systemPrompt: string;
	source: "user" | "project";
	filePath: string;
}

export interface AgentDiscoveryResult {
	agents: AgentConfig[];
	projectAgentsDir: string | null;
	projectRoot: string | null;
}

/**
 * Raw agent frontmatter. Values are `unknown` because `parseFrontmatter` runs a
 * real YAML parser, so any scalar or collection can appear here.
 *
 * A type alias rather than an interface: `parseFrontmatter` constrains its
 * parameter to `Record<string, unknown>`, and only an alias picks up the
 * implicit index signature that satisfies it.
 */
type AgentFrontmatter = {
	name?: unknown;
	description?: unknown;
	tools?: unknown;
	model?: unknown;
};

/**
 * Normalize a frontmatter `tools` value to a list of tool names.
 *
 * Both spellings are valid YAML and both are in use:
 *
 *     tools: read, bash        # string
 *     tools: [read, bash]      # array
 *
 * so accept either. Anything else (a number, a map, a nested list) yields no
 * tools rather than throwing: this runs inside agent discovery, where a single
 * bad file must not take down every other agent in the same directory.
 */
function parseToolList(value: unknown): string[] | undefined {
	const raw = Array.isArray(value) ? value : typeof value === "string" ? value.split(",") : [];
	const tools = raw
		.filter((t): t is string => typeof t === "string")
		.map((t) => t.trim())
		.filter(Boolean);
	return tools.length > 0 ? tools : undefined;
}

function loadAgentsFromDir(dir: string, source: "user" | "project"): AgentConfig[] {
	const agents: AgentConfig[] = [];

	if (!fs.existsSync(dir)) {
		return agents;
	}

	let entries: fs.Dirent[];
	try {
		entries = fs.readdirSync(dir, { withFileTypes: true });
	} catch {
		return agents;
	}

	for (const entry of entries) {
		if (!entry.name.endsWith(".md")) continue;
		// Reject symlinks in project-local agent dirs so untrusted targets cannot escape the repo boundary.
		if (source === "project" ? !entry.isFile() : !entry.isFile() && !entry.isSymbolicLink()) continue;

		const filePath = path.join(dir, entry.name);
		let content: string;
		try {
			content = fs.readFileSync(filePath, "utf-8");
		} catch {
			continue;
		}

		const { frontmatter, body } = parseFrontmatter<AgentFrontmatter>(content);

		if (typeof frontmatter.name !== "string" || typeof frontmatter.description !== "string") {
			continue;
		}

		agents.push({
			name: frontmatter.name,
			description: frontmatter.description,
			tools: parseToolList(frontmatter.tools),
			model: typeof frontmatter.model === "string" ? frontmatter.model : undefined,
			systemPrompt: body,
			source,
			filePath,
		});
	}

	return agents;
}

function isDirectory(p: string): boolean {
	try {
		return fs.statSync(p).isDirectory();
	} catch {
		return false;
	}
}

function findGitRoot(cwd: string): string | null {
	let currentDir = path.resolve(cwd);
	while (true) {
		if (fs.existsSync(path.join(currentDir, ".git"))) return currentDir;
		const parentDir = path.dirname(currentDir);
		if (parentDir === currentDir) return null;
		currentDir = parentDir;
	}
}

function findNearestProjectAgentsDir(cwd: string): { projectAgentsDir: string | null; projectRoot: string } {
	const resolvedCwd = path.resolve(cwd);
	const boundary = findGitRoot(resolvedCwd) ?? resolvedCwd;
	let currentDir = resolvedCwd;
	while (true) {
		const candidate = path.join(currentDir, CONFIG_DIR_NAME, "agents");
		if (isDirectory(candidate)) return { projectAgentsDir: candidate, projectRoot: boundary };
		if (currentDir === boundary) return { projectAgentsDir: null, projectRoot: boundary };
		const parentDir = path.dirname(currentDir);
		if (parentDir === currentDir) return { projectAgentsDir: null, projectRoot: boundary };
		currentDir = parentDir;
	}
}

export const BUILTIN_USER_AGENTS: readonly AgentConfig[] = [
	{
		name: "research",
		description: "Read-only codebase and documentation researcher returning concise findings with path:line citations.",
		tools: ["read", "grep", "find", "ls", "lsp", "web_fetch"],
		systemPrompt: [
			"# Codebase & Docs Researcher",
			"",
			"Investigate the delegated question thoroughly without editing files or running shell commands.",
			"Return a concise, structured summary backed by exact `path:line` references, symbol names, and verified facts.",
			"Flag any missing files or unverified assumptions explicitly.",
		].join("\n"),
		source: "user",
		filePath: "<builtin:research>",
	},
	{
		name: "worker",
		description: "Isolated implementation and verification worker for a scoped coding or test task.",
		tools: ["read", "bash", "edit", "write", "grep", "find", "ls", "lsp"],
		systemPrompt: [
			"# Scoped Implementation Worker",
			"",
			"Execute the delegated task cleanly within the requested scope.",
			"Inspect live files before editing, keep diffs minimal, run targeted verification checks, and report exact files changed plus command results.",
			"Stop and report clearly if you hit a blocker or scope conflict instead of guessing.",
		].join("\n"),
		source: "user",
		filePath: "<builtin:worker>",
	},
];

export function discoverAgents(cwd: string, scope: AgentScope): AgentDiscoveryResult {
	const userDir = path.join(getAgentDir(), "agents");
	const { projectAgentsDir, projectRoot } = findNearestProjectAgentsDir(cwd);

	const userAgents = scope === "project" ? [] : loadAgentsFromDir(userDir, "user");
	const projectAgents = scope === "user" || !projectAgentsDir ? [] : loadAgentsFromDir(projectAgentsDir, "project");

	const agentMap = new Map<string, AgentConfig>();

	if (scope === "both") {
		for (const agent of BUILTIN_USER_AGENTS) agentMap.set(agent.name, agent);
		for (const agent of userAgents) agentMap.set(agent.name, agent);
		for (const agent of projectAgents) agentMap.set(agent.name, agent);
	} else if (scope === "user") {
		for (const agent of BUILTIN_USER_AGENTS) agentMap.set(agent.name, agent);
		for (const agent of userAgents) agentMap.set(agent.name, agent);
	} else {
		for (const agent of projectAgents) agentMap.set(agent.name, agent);
	}

	return { agents: Array.from(agentMap.values()), projectAgentsDir, projectRoot };
}
