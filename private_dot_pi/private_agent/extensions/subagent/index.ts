/**
 * Subagent Tool - Delegate tasks to specialized agents
 *
 * Spawns a separate `pi` process for each subagent invocation, giving it an isolated
 * context window. Supports single, parallel, and chain modes over JSON mode output.
 */

import * as fs from "node:fs";
import * as path from "node:path";
import { StringEnum } from "@earendil-works/pi-ai";
import {
	CONFIG_DIR_NAME,
	type ExtensionAPI,
	type ExtensionContext,
	getAgentDir,
} from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";
import { type AgentConfig, type AgentScope, discoverAgents } from "./agents.ts";
import {
	getFinalOutput,
	getResultOutput,
	isFailedResult,
	renderSubagentCall,
	renderSubagentResult,
	type SingleResult,
	type SubagentDetails,
} from "./render.ts";
import {
	createResult,
	type DispatchDefaults,
	type OnUpdateCallback,
	type ResolvedAgent,
	resolveAgent,
	runSingleAgent,
	truncateModelOutput,
} from "./runner.ts";
import {
	MAX_PARALLEL_TASKS,
	mapWithConcurrencyLimit,
	resolveParallelConcurrency,
	truncateParallelOutput,
} from "./utils.ts";

function isStrictlyInside(parentDir: string, candidate: string): boolean {
	const rel = path.relative(parentDir, candidate);
	return rel.length > 0 && !rel.startsWith("..") && !path.isAbsolute(rel);
}

async function confirmProjectScopedAgents(
	ctx: ExtensionContext,
	projectAgentsDir: string | null,
	projectRoot: string | null,
	selectedAgents: ResolvedAgent[],
): Promise<boolean> {
	const projectAgentsByPath = new Map<string, AgentConfig>();
	for (const resolved of selectedAgents) {
		if (resolved.agent?.source === "project") projectAgentsByPath.set(resolved.agent.filePath, resolved.agent);
	}
	let trustedDir: string | undefined;
	if (ctx.isProjectTrusted() && projectAgentsDir) {
		try {
			const realAgentsDir = fs.realpathSync(projectAgentsDir);
			const realRoot = fs.realpathSync(projectRoot ?? ctx.cwd);
			if (isStrictlyInside(realRoot, realAgentsDir)) {
				trustedDir = realAgentsDir;
			}
		} catch {
			trustedDir = undefined;
		}
	}
	const unapproved = Array.from(projectAgentsByPath.values()).filter((agent) => {
		if (!trustedDir) return true;
		try {
			if (fs.lstatSync(agent.filePath).isSymbolicLink()) return true;
			const realAgentFile = fs.realpathSync(agent.filePath);
			return !isStrictlyInside(trustedDir, realAgentFile);
		} catch {
			return true;
		}
	});
	if (unapproved.length === 0) return true;
	if (!ctx.hasUI) return false;
	const sources = unapproved.map((agent) => `- ${agent.name}: ${agent.filePath}`).join("\n");
	return ctx.ui.confirm(
		"Run project-local agents?",
		`Sources:\n${sources}\n\nProject agents are repo-controlled. Only continue for trusted repositories.`,
	);
}

const TaskItem = Type.Object({
	agent: Type.String({ description: "Name of the agent to invoke" }),
	task: Type.String({ description: "Task to delegate to the agent" }),
	cwd: Type.Optional(Type.String({ description: "Working directory for the agent process" })),
});

const ChainItem = Type.Object({
	agent: Type.String({ description: "Name of the agent to invoke" }),
	task: Type.String({ description: "Task with optional {previous} placeholder for prior output" }),
	cwd: Type.Optional(Type.String({ description: "Working directory for the agent process" })),
});

const AgentScopeSchema = StringEnum(["user", "project", "both"] as const, {
	description: 'Which agent directories to use. Default: "user". Use "both" to include project-local agents.',
	default: "user",
});

const SubagentParams = Type.Object({
	agent: Type.Optional(Type.String({ description: "Name of the agent to invoke (for single mode)" })),
	task: Type.Optional(Type.String({ description: "Task to delegate (for single mode)" })),
	tasks: Type.Optional(Type.Array(TaskItem, { description: "Array of {agent, task} for parallel execution" })),
	chain: Type.Optional(Type.Array(ChainItem, { description: "Array of {agent, task} for sequential execution" })),
	agentScope: Type.Optional(AgentScopeSchema),
	cwd: Type.Optional(Type.String({ description: "Working directory for the agent process (single mode)" })),
});

export default function (pi: ExtensionAPI) {
	// Tool execute results cannot set runtime error state directly, so patch it through the result hook.
	pi.on("tool_result", (event) => {
		if (event.toolName !== "subagent") return;
		const details = event.details as SubagentDetails | undefined;
		if (details?.isError) return { isError: true };
	});

	pi.registerTool({
		name: "subagent",
		label: "Subagent",
		description: [
			"Delegate tasks to specialized subagents with isolated context.",
			"Built-in agents: research (read-only codebase/docs) and worker (scoped edits/tests), plus user reviewers in",
			`${path.join(getAgentDir(), "agents")} (fmind-review-*).`,
			"Modes: single (agent + task), parallel (tasks array), chain (sequential with {previous} placeholder).",
			`Default agent scope is "user". To include project-local agents in ${CONFIG_DIR_NAME}/agents, set agentScope: "both" (or "project").`,
		].join(" "),
		promptSnippet:
			"Delegate isolated tasks to subagents (built-in research/worker or fmind-review-* reviewers) in single, parallel, or chain mode",
		parameters: SubagentParams,

		async execute(_toolCallId, params, signal, onUpdate, ctx) {
			const agentScope: AgentScope = params.agentScope ?? "user";
			const dispatchDefaults: DispatchDefaults = {
				model: ctx.model ? `${ctx.model.provider}/${ctx.model.id}` : undefined,
				thinkingLevel: ctx.thinkingLevel,
			};
			const discovery = discoverAgents(ctx.cwd, agentScope);
			const hasChain = (params.chain?.length ?? 0) > 0;
			const hasTasks = (params.tasks?.length ?? 0) > 0;
			const hasSingle = Boolean(params.agent && params.task);
			const makeDetails =
				(mode: "single" | "parallel" | "chain", forceError = false) =>
				(results: SingleResult[]): SubagentDetails => ({
					mode,
					results,
					isError: forceError || results.some(isFailedResult),
				});

			if (Number(hasChain) + Number(hasTasks) + Number(hasSingle) !== 1) {
				const available = discovery.agents.map((a) => `${a.name} (${a.source})`).join(", ") || "none";
				return {
					content: [
						{ type: "text", text: `Invalid parameters. Provide exactly one mode.\nAvailable agents: ${available}` },
					],
					details: makeDetails("single", true)([]),
				};
			}

			const chainSteps: Array<{ agent: string; task: string; cwd?: string }> = params.chain ?? [];
			const parallelTasks: Array<{ agent: string; task: string; cwd?: string }> = params.tasks ?? [];
			const resolvedChain = chainSteps.map((step) => resolveAgent(ctx.cwd, agentScope, step.agent, step.cwd));
			const resolvedTasks = parallelTasks.map((t) => resolveAgent(ctx.cwd, agentScope, t.agent, t.cwd));
			const resolvedSingle = params.agent ? resolveAgent(ctx.cwd, agentScope, params.agent, params.cwd) : undefined;

			if (agentScope === "project" || agentScope === "both") {
				const selected = hasChain ? resolvedChain : hasTasks ? resolvedTasks : resolvedSingle ? [resolvedSingle] : [];
				if (!(await confirmProjectScopedAgents(ctx, discovery.projectAgentsDir, discovery.projectRoot, selected))) {
					return {
						content: [{ type: "text", text: "Canceled: project-local agents not approved." }],
						details: makeDetails(hasChain ? "chain" : hasTasks ? "parallel" : "single", true)([]),
					};
				}
			}

			if (params.chain && params.chain.length > 0) {
				const results: SingleResult[] = [];
				let previousOutput = "";
				for (let i = 0; i < params.chain.length; i++) {
					const step = params.chain[i];
					const chainUpdate: OnUpdateCallback | undefined = onUpdate
						? (partial) => {
								const cur = partial.details?.results[0];
								if (cur) onUpdate({ content: partial.content, details: makeDetails("chain")([...results, cur]) });
							}
						: undefined;
					const result = await runSingleAgent(
						pi,
						dispatchDefaults,
						resolvedChain[i],
						step.agent,
						step.task.replace(/\{previous\}/g, () => previousOutput),
						i + 1,
						signal,
						chainUpdate,
						makeDetails("chain"),
					);
					results.push(result);
					if (isFailedResult(result)) {
						const msg = `Chain stopped at step ${i + 1} (${step.agent}): ${getResultOutput(result)}`;
						return {
							content: [{ type: "text", text: truncateModelOutput(msg) }],
							details: makeDetails("chain")(results),
						};
					}
					previousOutput = getFinalOutput(result.messages);
				}
				const lastOut = getFinalOutput(results[results.length - 1].messages) || "(no output)";
				return {
					content: [{ type: "text", text: truncateModelOutput(lastOut) }],
					details: makeDetails("chain")(results),
				};
			}

			if (parallelTasks.length > 0) {
				if (parallelTasks.length > MAX_PARALLEL_TASKS) {
					return {
						content: [
							{
								type: "text",
								text: `Too many parallel tasks (${parallelTasks.length}). Max is ${MAX_PARALLEL_TASKS}.`,
							},
						],
						details: makeDetails("parallel", true)([]),
					};
				}
				const allResults: SingleResult[] = parallelTasks.map((t) => createResult(t.agent, t.task, "pending"));
				const emitParallelUpdate = () => {
					if (!onUpdate) return;
					const running = allResults.filter((r) => r.status === "running").length;
					const pending = allResults.filter((r) => r.status === "pending").length;
					const done = allResults.length - running - pending;
					onUpdate({
						content: [
							{
								type: "text",
								text: `Parallel: ${done}/${allResults.length} done, ${running} running, ${pending} pending...`,
							},
						],
						details: makeDetails("parallel")([...allResults]),
					});
				};
				const concurrency = resolveParallelConcurrency(ctx.model?.provider);
				const results = await mapWithConcurrencyLimit(parallelTasks, concurrency, async (t, index) => {
					const result = await runSingleAgent(
						pi,
						dispatchDefaults,
						resolvedTasks[index],
						t.agent,
						t.task,
						undefined,
						signal,
						(partial) => {
							if (partial.details?.results[0]) {
								allResults[index] = partial.details.results[0];
								emitParallelUpdate();
							}
						},
						makeDetails("parallel"),
					);
					allResults[index] = result;
					emitParallelUpdate();
					return result;
				});
				const successCount = results.filter((r) => !isFailedResult(r)).length;
				const summaries = results.map((r) => {
					const status =
						isFailedResult(r) && r.stopReason && r.stopReason !== "end" ? `${r.status} (${r.stopReason})` : r.status;
					return `### [${r.agent}] ${status}\n\n${truncateParallelOutput(getResultOutput(r))}`;
				});
				return {
					content: [
						{
							type: "text",
							text: `Parallel: ${successCount}/${results.length} succeeded\n\n${summaries.join("\n\n---\n\n")}`,
						},
					],
					details: makeDetails("parallel")(results),
				};
			}

			if (params.agent && params.task && resolvedSingle) {
				const result = await runSingleAgent(
					pi,
					dispatchDefaults,
					resolvedSingle,
					params.agent,
					params.task,
					undefined,
					signal,
					onUpdate,
					makeDetails("single"),
				);
				const text = isFailedResult(result)
					? `Agent ${result.stopReason || result.status}: ${getResultOutput(result)}`
					: getFinalOutput(result.messages) || "(no output)";
				return {
					content: [{ type: "text", text: truncateModelOutput(text) }],
					details: makeDetails("single")([result]),
				};
			}

			const available = discovery.agents.map((a) => `${a.name} (${a.source})`).join(", ") || "none";
			return {
				content: [{ type: "text", text: `Invalid parameters. Available agents: ${available}` }],
				details: makeDetails("single", true)([]),
			};
		},

		renderCall(args, theme, _context) {
			return renderSubagentCall(args, theme);
		},

		renderResult(result, { expanded }, theme, _context) {
			return renderSubagentResult(result, expanded, theme);
		},
	});
}
