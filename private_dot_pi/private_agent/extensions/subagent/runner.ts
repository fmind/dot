/**
 * Process spawning and JSONL event parsing for Pi's `subagent` extension.
 */

import { spawn } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { AgentToolResult, ThinkingLevel } from "@earendil-works/pi-agent-core";
import type { Message } from "@earendil-works/pi-ai";
import {
	DEFAULT_MAX_BYTES,
	DEFAULT_MAX_LINES,
	type ExtensionAPI,
	type JsonAgentSessionEvent,
	truncateHead,
	withFileMutationQueue,
} from "@earendil-works/pi-coding-agent";
import { type AgentConfig, type AgentScope, discoverAgents } from "./agents.ts";
import { type ChildStatus, getFinalOutput, type SingleResult, type SubagentDetails } from "./render.ts";

const TRUNCATION_NOTICE_RESERVE = 256;

export type OnUpdateCallback = (partial: AgentToolResult<SubagentDetails>) => void;

export interface DispatchDefaults {
	model?: string;
	thinkingLevel?: ThinkingLevel;
}

interface ProcessOutcome {
	code: number | null;
	signal: NodeJS.Signals | null;
	spawnError?: Error;
}

export interface ResolvedAgent {
	agent?: AgentConfig;
	available: AgentConfig[];
	cwd: string;
}

export function truncateModelOutput(output: string): string {
	const initial = truncateHead(output);
	if (!initial.truncated) return output;
	const body = truncateHead(output, {
		maxLines: DEFAULT_MAX_LINES - 2,
		maxBytes: DEFAULT_MAX_BYTES - TRUNCATION_NOTICE_RESERVE,
	});
	const notice = `[Output truncated: ${initial.totalBytes - body.outputBytes} bytes omitted. Full output preserved in tool details.]`;
	return body.content ? `${body.content}\n\n${notice}` : notice;
}

async function writePromptToTempFile(agentName: string, prompt: string): Promise<{ dir: string; filePath: string }> {
	const tmpDir = await fs.promises.mkdtemp(path.join(os.tmpdir(), "pi-subagent-"));
	const safeName = agentName.replace(/[^\w.-]+/g, "_");
	const filePath = path.join(tmpDir, `prompt-${safeName}.md`);
	await withFileMutationQueue(filePath, async () => {
		await fs.promises.writeFile(filePath, prompt, { encoding: "utf-8", mode: 0o600 });
	});
	return { dir: tmpDir, filePath };
}

export function getPiInvocation(args: string[]): { command: string; args: string[] } {
	const currentScript = process.argv[1];
	// Bun-compiled binaries report their embedded entry as argv[1]: "/$bunfs/root/..." on
	// POSIX and "B:/~BUN/root/..." on Windows. fs.existsSync() resolves these inside Bun.
	const isBunVirtualScript =
		currentScript !== undefined &&
		(currentScript.startsWith("/$bunfs/root/") || /^[A-Za-z]:[\\/]~BUN[\\/]root[\\/]/.test(currentScript));
	if (currentScript && !isBunVirtualScript && fs.existsSync(currentScript)) {
		return { command: process.execPath, args: [currentScript, ...args] };
	}
	const execName = path.basename(process.execPath).toLowerCase();
	return /^(node|bun)(\.exe)?$/.test(execName) ? { command: "pi", args } : { command: process.execPath, args };
}

export function resolveAgent(defaultCwd: string, scope: AgentScope, name: string, cwd?: string): ResolvedAgent {
	const effectiveCwd = path.resolve(defaultCwd, cwd ?? ".");
	const discovery = discoverAgents(effectiveCwd, scope);
	return {
		agent: discovery.agents.find((candidate) => candidate.name === name),
		available: discovery.agents,
		cwd: effectiveCwd,
	};
}

export function createResult(
	agent: string,
	task: string,
	status: ChildStatus,
	options: { agentSource?: "user" | "project" | "unknown"; model?: string; step?: number; errorMessage?: string } = {},
): SingleResult {
	return {
		agent,
		agentSource: options.agentSource ?? "unknown",
		task,
		status,
		exitCode: null,
		messages: [],
		stderr: "",
		usage: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, cost: 0, contextTokens: 0, turns: 0 },
		model: options.model,
		errorMessage: options.errorMessage,
		step: options.step,
	};
}

export function applyJsonSessionLine(
	line: string,
	currentResult: SingleResult,
	pi: ExtensionAPI,
	agentName: string,
): boolean {
	if (!line.trim()) return false;
	let event: JsonAgentSessionEvent;
	try {
		event = JSON.parse(line) as JsonAgentSessionEvent;
	} catch {
		return false;
	}
	if (!event || typeof event !== "object" || event.type !== "message_end") return false;
	const eventMessage = event.message;
	if (
		!eventMessage ||
		typeof eventMessage !== "object" ||
		(eventMessage.role !== "user" && eventMessage.role !== "assistant" && eventMessage.role !== "toolResult")
	) {
		return false;
	}
	const message = eventMessage as Message;
	currentResult.messages.push(message);
	if (message.role === "assistant") {
		currentResult.usage.turns++;
		if (message.usage) {
			currentResult.usage.input += message.usage.input ?? 0;
			currentResult.usage.output += message.usage.output ?? 0;
			currentResult.usage.cacheRead += message.usage.cacheRead ?? 0;
			currentResult.usage.cacheWrite += message.usage.cacheWrite ?? 0;
			currentResult.usage.cost += message.usage.cost?.total ?? 0;
			currentResult.usage.contextTokens = message.usage.totalTokens ?? 0;
		}
		if (!currentResult.model) currentResult.model = message.model;
		currentResult.stopReason = message.stopReason;
		currentResult.errorMessage = message.errorMessage;
		if (message.provider && message.model && message.usage) {
			pi.appendUsage({
				kind: "subagent",
				provider: message.provider,
				model: message.model,
				usage: message.usage,
				note: agentName,
			});
		}
	}
	return true;
}

export async function runSingleAgent(
	pi: ExtensionAPI,
	dispatchDefaults: DispatchDefaults,
	resolvedAgent: ResolvedAgent,
	agentName: string,
	task: string,
	step: number | undefined,
	signal: AbortSignal | undefined,
	onUpdate: OnUpdateCallback | undefined,
	makeDetails: (results: SingleResult[]) => SubagentDetails,
): Promise<SingleResult> {
	if (signal?.aborted) {
		return createResult(agentName, task, "aborted", { step, errorMessage: "Subagent was aborted before starting" });
	}
	const agent = resolvedAgent.agent;
	if (!agent) {
		const available = resolvedAgent.available.map((candidate) => `"${candidate.name}"`).join(", ") || "none";
		return createResult(agentName, task, "failed", {
			step,
			errorMessage: `Unknown agent: "${agentName}". Available agents: ${available}.`,
		});
	}

	const args: string[] = ["--mode", "json", "-p", "--no-session", "--exclude-tools", "subagent"];
	const model = agent.model ?? dispatchDefaults.model;
	if (model) args.push("--model", model);
	if (!agent.model && dispatchDefaults.thinkingLevel) args.push("--thinking", dispatchDefaults.thinkingLevel);
	if (agent.tools && agent.tools.length > 0) {
		args.push("--tools", agent.tools.join(","));
		if (!agent.tools.some((t) => t.startsWith("mcp__"))) args.push("--no-mcp");
	}

	let tmpPromptDir: string | null = null;
	const currentResult = createResult(agentName, task, "running", { agentSource: agent.source, model, step });
	const emitUpdate = () => {
		onUpdate?.({
			content: [{ type: "text", text: getFinalOutput(currentResult.messages) || "(running...)" }],
			details: makeDetails([currentResult]),
		});
	};

	try {
		if (agent.systemPrompt.trim()) {
			const tmp = await writePromptToTempFile(agent.name, agent.systemPrompt);
			tmpPromptDir = tmp.dir;
			args.push("--append-system-prompt", tmp.filePath);
		}
		if (signal?.aborted) {
			currentResult.status = "aborted";
			currentResult.errorMessage = "Subagent was aborted before starting";
			return currentResult;
		}

		args.push(`Task: ${task}`);
		emitUpdate();
		let wasAborted = false;
		const outcome = await new Promise<ProcessOutcome>((resolve) => {
			const invocation = getPiInvocation(args);
			let settled = false;
			let exited = false;
			let closed = false;
			let killTimer: ReturnType<typeof setTimeout> | undefined;
			let buffer = "";
			let proc: ReturnType<typeof spawn>;

			const finish = (result: ProcessOutcome) => {
				if (settled) return;
				settled = true;
				closed = true;
				if (killTimer) clearTimeout(killTimer);
				if (signal) signal.removeEventListener("abort", abortProcess);
				resolve(result);
			};
			const abortProcess = () => {
				if (closed || exited || proc.exitCode !== null || proc.signalCode !== null) return;
				if (!proc.kill("SIGTERM")) return;
				wasAborted = true;
				killTimer = setTimeout(() => {
					if (!closed && !exited) proc.kill("SIGKILL");
				}, 5000);
			};

			try {
				proc = spawn(invocation.command, invocation.args, {
					cwd: resolvedAgent.cwd,
					shell: false,
					stdio: ["ignore", "pipe", "pipe"],
				});
			} catch (error) {
				finish({ code: null, signal: null, spawnError: error instanceof Error ? error : new Error(String(error)) });
				return;
			}

			proc.stdout?.setEncoding("utf8");
			proc.stderr?.setEncoding("utf8");
			proc.stdout?.on("data", (data: string) => {
				const lines = data.split("\n");
				lines[0] = buffer + lines[0];
				buffer = lines.pop() || "";
				for (const line of lines) {
					if (applyJsonSessionLine(line, currentResult, pi, agentName)) emitUpdate();
				}
			});
			proc.stderr?.on("data", (data: string) => {
				currentResult.stderr += data;
			});
			proc.on("exit", () => {
				exited = true;
			});
			proc.on("close", (code, terminationSignal) => {
				if (applyJsonSessionLine(buffer, currentResult, pi, agentName)) emitUpdate();
				finish({ code, signal: terminationSignal });
			});
			proc.on("error", (error) => {
				finish({ code: null, signal: null, spawnError: error });
			});

			if (signal) {
				if (signal.aborted) abortProcess();
				else signal.addEventListener("abort", abortProcess, { once: true });
			}
		});

		currentResult.exitCode = outcome.code;
		currentResult.terminationSignal = outcome.signal ?? undefined;
		if (wasAborted) {
			currentResult.status = "aborted";
			currentResult.errorMessage ||= "Subagent was aborted";
		} else if (outcome.spawnError) {
			currentResult.status = "failed";
			currentResult.errorMessage = `Failed to spawn subagent: ${outcome.spawnError.message}`;
		} else if (outcome.signal) {
			currentResult.status = "failed";
			currentResult.errorMessage ||= `Subagent terminated by signal ${outcome.signal}`;
		} else if (outcome.code !== 0) {
			currentResult.status = "failed";
			currentResult.errorMessage ||= `Subagent exited with code ${outcome.code}`;
		} else if (currentResult.stopReason === "aborted") {
			currentResult.status = "aborted";
		} else if (currentResult.stopReason === "error") {
			currentResult.status = "failed";
		} else {
			currentResult.status = "completed";
		}
		return currentResult;
	} finally {
		if (tmpPromptDir) {
			try {
				fs.rmSync(tmpPromptDir, { recursive: true, force: true });
			} catch {
				/* ignore */
			}
		}
	}
}
