/**
 * Orchestrator virtual model (`router/orchestrator`).
 *
 * Plans and investigates on a frontier model, then switches once after the first successful
 * file edit/write to a faster execution model (accepting at most one prompt-cache miss while
 * keeping subsequent tool continuations sticky). Direct calls (compaction/branch summaries)
 * always route to the fast execution model.
 */

import type { ThinkingLevel } from "@earendil-works/pi-agent-core";
import type { Message, Model } from "@earendil-works/pi-ai";
import type { ExtensionAPI, ExtensionContext, ModelRoute, ModelRouteRequest } from "@earendil-works/pi-coding-agent";

const PLANNER_CANDIDATES: ReadonlyArray<readonly [string, string]> = [
	["google-vertex", "gemini-4-neon"],
	["google-vertex", "gemini-4-carbon"],
	["google-vertex", "gemini-4-argon"],
	["anthropic", "claude-opus-5-5"],
	["openai-codex", "gpt-6.2-sol"],
	["google-vertex", "gemini-4-hydrogen"],
	["vllm-mlx", "*qwen4*35b*"],
	["llama.cpp", "*qwen4*35b*"],
	["vllm-mlx", "*qwen*35b*"],
	["llama.cpp", "*qwen*35b*"],
];

const EXECUTOR_CANDIDATES: ReadonlyArray<readonly [string, string]> = [
	["google-vertex", "gemini-4-hydrogen"],
	["google-vertex", "gemini-3.8-flash"],
	["anthropic", "claude-sonnet-5-5"],
	["vllm-mlx", "*gemma-4*"],
	["llama.cpp", "*gemma-4*"],
	["vllm-mlx", "*qwen4*35b*"],
	["llama.cpp", "*qwen4*35b*"],
];

const EDIT_TOOLS = new Set(["edit", "write"]);

interface OrchestratorState {
	phase: "planning" | "execution";
	provider: string;
	modelId: string;
}

type OrchestratorRequest = ModelRouteRequest<OrchestratorState>;

function isPhysicalModel(model: Model<any>): boolean {
	return (
		model.provider !== "router" &&
		!(model as { virtual?: boolean; isVirtual?: boolean }).virtual &&
		!(model as { isVirtual?: boolean }).isVirtual
	);
}

export function matchesModelPattern(modelId: string, pattern: string): boolean {
	if (!pattern.includes("*")) return modelId === pattern;
	const escaped = pattern
		.toLowerCase()
		.replace(/[.+?^${}()|[\]\\]/g, "\\$&")
		.replaceAll("*", ".*");
	return new RegExp(`^${escaped}$`).test(modelId.toLowerCase());
}

function pickFirstAvailable(
	ctx: ExtensionContext,
	candidates: ReadonlyArray<readonly [string, string]>,
): Model<any> | undefined {
	const available = ctx.modelRegistry.getAvailable().filter(isPhysicalModel);
	for (const [provider, pattern] of candidates) {
		const hit = available.find((m) => m.provider === provider && matchesModelPattern(m.id, pattern));
		if (hit) return hit;
	}
	return available[0];
}

type NestedToolCall = {
	toolName?: string;
	name?: string;
	isError?: boolean;
};

function hasSuccessfulEdit(msg: Message): boolean {
	if (msg.role !== "toolResult") return false;
	const tr = msg as Message & {
		toolName?: string;
		isError?: boolean;
		nestedCalls?: readonly NestedToolCall[];
		details?: { nestedCalls?: readonly NestedToolCall[] };
	};
	if (tr.toolName && EDIT_TOOLS.has(tr.toolName) && !tr.isError) {
		return true;
	}
	const nested = tr.nestedCalls ?? tr.details?.nestedCalls;
	if (Array.isArray(nested)) {
		return nested.some((call) => {
			const name = call.toolName ?? call.name;
			return Boolean(name && EDIT_TOOLS.has(name) && !call.isError);
		});
	}
	return false;
}

export function editedSinceLastUser(messages: readonly Message[]): boolean {
	let lastUser = -1;
	for (let i = messages.length - 1; i >= 0; i--) {
		if (messages[i].role === "user") {
			lastUser = i;
			break;
		}
	}
	return messages.slice(lastUser + 1).some(hasSuccessfulEdit);
}

function executorThinking(level: ThinkingLevel): ThinkingLevel {
	if (level === "xhigh" || level === "max") return "high";
	if (level === "high") return "medium";
	return level;
}

function routeWith(
	model: Model<any> | undefined,
	thinkingLevel: ThinkingLevel,
	state?: OrchestratorState,
): ModelRoute<OrchestratorState> {
	if (!model) {
		throw new Error(
			"router/orchestrator found no authenticated models in the registry (run /login or configure ~/.pi/agent/models.json)",
		);
	}
	return { model, thinkingLevel, state };
}

export default function (pi: ExtensionAPI) {
	let editedInRun = false;

	pi.on("agent_start", () => {
		editedInRun = false;
	});
	pi.on("session_start", () => {
		editedInRun = false;
	});
	pi.on("session_shutdown", () => {
		editedInRun = false;
	});
	pi.on("tool_execution_end", (event) => {
		if (EDIT_TOOLS.has(event.toolName) && !event.isError) {
			editedInRun = true;
		}
	});

	pi.registerVirtualModel<OrchestratorState>({
		provider: "router",
		id: "orchestrator",
		name: "Orchestrator (Planner -> Executor)",
		thinkingLevels: ["low", "medium", "high", "xhigh"],
		contextWindow: 512_000,
		maxTokens: 65_536,
		route(request: OrchestratorRequest, ctx: ExtensionContext) {
			const executor = pickFirstAvailable(ctx, EXECUTOR_CANDIDATES);
			if (request.reason === "direct") {
				return routeWith(executor, "low");
			}
			if (request.reason === "retry" && request.failed) {
				return routeWith(request.failed.model, request.failed.thinkingLevel ?? request.thinkingLevel, request.state);
			}

			const state = request.state;
			if (!state) {
				const planner = pickFirstAvailable(ctx, PLANNER_CANDIDATES);
				if (!planner) return routeWith(undefined, request.thinkingLevel);
				return routeWith(planner, request.thinkingLevel, {
					phase: "planning",
					provider: planner.provider,
					modelId: planner.id,
				});
			}

			if (state.phase === "planning" && executor && (editedInRun || editedSinceLastUser(request.messages))) {
				return routeWith(executor, executorThinking(request.thinkingLevel), {
					phase: "execution",
					provider: executor.provider,
					modelId: executor.id,
				});
			}

			const available = ctx.modelRegistry.getAvailable().filter(isPhysicalModel);
			const sticky = available.find((m) => m.provider === state.provider && m.id === state.modelId);
			const level = state.phase === "execution" ? executorThinking(request.thinkingLevel) : request.thinkingLevel;
			if (sticky) return routeWith(sticky, level);
			const fallback = state.phase === "execution" ? executor : pickFirstAvailable(ctx, PLANNER_CANDIDATES);
			if (!fallback) return routeWith(undefined, level);
			return routeWith(fallback, level, {
				phase: state.phase,
				provider: fallback.provider,
				modelId: fallback.id,
			});
		},
	});
}
