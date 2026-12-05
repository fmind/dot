/**
 * Agy-style Nerd Font statusline and terminal title for Pi.
 *
 * Mirrors ~/.gemini/antigravity-cli/display.py using ANSI palette slots so colors
 * inherit the active Ghostty theme (fmind/theme) without hard-coded RGB escapes.
 * Run /statusline to toggle between this footer and Pi's built-in footer.
 */

import path from "node:path";
import type { AssistantMessage } from "@earendil-works/pi-ai";
import type { ExtensionAPI, ExtensionContext } from "@earendil-works/pi-coding-agent";
import { type TUI, truncateToWidth, visibleWidth } from "@earendil-works/pi-tui";

const ANSI_RE = /\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))/g;
const SEPARATOR = " \ue0b1 ";

const ICONS = {
	project: "\uf07b",
	branch: "\ue0a0",
	model: "\uf2db",
	mode: "\uf013",
	context: "\uf0e4",
	tasks: "\uf0ae",
} as const;

type ActivityState = "idle" | "working" | "thinking" | "needs input";

const STATES: Record<ActivityState, readonly [icon: string, ansi: string]> = {
	"needs input": ["\uf071", "1;33"],
	thinking: ["\uf0eb", "33"],
	working: ["\uf110", "34"],
	idle: ["\uf00c", "32"],
};

const TITLE_GLYPHS: Record<ActivityState, string> = {
	idle: "✳",
	"needs input": "⚠",
	thinking: "◐",
	working: "◐",
};

interface Segment {
	text: string;
	shade: string;
	priority: number;
}

function clean(value: unknown, maxLen = 80): string {
	if (typeof value !== "string") return "";
	const stripped = value.slice(0, 2048).replace(ANSI_RE, "");
	let printable = "";
	for (const ch of stripped) {
		const code = ch.codePointAt(0) ?? 0;
		if (code >= 0x20 && code !== 0x7f) printable += ch;
	}
	return printable.replace(/\s+/g, " ").trim().slice(0, maxLen);
}

function clip(text: string, maxCols: number): string {
	if (maxCols < 1) return "";
	if (visibleWidth(text) <= maxCols) return text;
	return truncateToWidth(text, maxCols, "…");
}

function formatTokens(count: number): string {
	if (!Number.isFinite(count) || count < 0) return "0";
	if (count >= 999_500) {
		return `${(count / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
	}
	if (count >= 999.5) {
		return `${Math.round(count / 1000)}k`;
	}
	return `${Math.round(count)}`;
}

function fitSegments(segments: Segment[], width: number): Segment[] {
	const list = [...segments];
	const gap = visibleWidth(SEPARATOR);
	const totalWidth = () =>
		list.reduce((sum, seg) => sum + visibleWidth(seg.text), 0) + gap * Math.max(0, list.length - 1);

	while (totalWidth() > width) {
		let dropIdx = -1;
		let maxPriority = 0;
		for (let i = 0; i < list.length; i++) {
			const priority = list[i]!.priority;
			if (priority > maxPriority) {
				maxPriority = priority;
				dropIdx = i;
			}
		}
		if (dropIdx === -1) break;
		list.splice(dropIdx, 1);
	}

	if (list.length === 2 && totalWidth() > width) {
		const [project, activity] = list;
		const available = width - visibleWidth(activity!.text) - gap;
		if (available > 0) {
			list[0] = { ...project!, text: clip(project!.text, available) };
		} else {
			return [{ ...activity!, text: clip(activity!.text, width) }];
		}
	}
	return list;
}

function latestRoutedModel(ctx: ExtensionContext): string | undefined {
	const branch = ctx.sessionManager.getBranch();
	for (let i = branch.length - 1; i >= 0; i--) {
		const entry = branch[i];
		if (entry?.type === "message" && entry.message.role === "assistant") {
			const msg = entry.message as AssistantMessage;
			if (msg.model) return clean(msg.model, 40);
		}
	}
	return undefined;
}

function formatSessionUsage(ctx: ExtensionContext): string | undefined {
	let input = 0;
	let output = 0;
	let cost = 0;
	for (const entry of ctx.sessionManager.getBranch()) {
		if (entry.type === "message" && entry.message.role === "assistant") {
			const msg = entry.message as AssistantMessage;
			if (msg.usage) {
				input += msg.usage.input ?? 0;
				output += msg.usage.output ?? 0;
				cost += msg.usage.cost?.total ?? 0;
			}
		} else if (entry.type === "usage") {
			const usageEntry = entry as { usage?: { input?: number; output?: number; cost?: { total?: number } } };
			input += usageEntry.usage?.input ?? 0;
			output += usageEntry.usage?.output ?? 0;
			cost += usageEntry.usage?.cost?.total ?? 0;
		}
	}
	if (cost > 0) {
		return cost < 0.01 ? `$${cost.toFixed(3)}` : `$${cost.toFixed(2)}`;
	}
	if (input + output > 0) {
		return `↑${formatTokens(input)} ↓${formatTokens(output)}`;
	}
	return undefined;
}

export default function (pi: ExtensionAPI) {
	let enabled = true;
	let activeState: ActivityState = "idle";
	let stateBeforePrompt: ActivityState = "idle";
	let gitDirty = false;
	let gitRefreshInFlight = false;
	let activeTui: TUI | undefined;
	let currentCtx: ExtensionContext | undefined;

	const useColor = () => !("NO_COLOR" in process.env) && process.env.TERM !== "dumb";

	const projectName = (cwd: string): string => {
		const base = path.basename(path.resolve(cwd));
		return clean(base, 40) || "pi";
	};

	const updateTitle = (ctx?: ExtensionContext) => {
		const target = ctx ?? currentCtx;
		if (target?.mode !== "tui") return;
		const session = clean(pi.getSessionName(), 60);
		const topic = session || `${projectName(target.cwd)}${gitDirty ? "*" : ""}`;
		const glyph = TITLE_GLYPHS[activeState] ?? "◐";
		target.ui.setTitle(clip(`${glyph} ${topic}`, 80));
	};

	const requestRender = () => {
		activeTui?.requestRender();
	};

	const setState = (next: ActivityState, ctx?: ExtensionContext) => {
		if (activeState === next) return;
		activeState = next;
		updateTitle(ctx);
		requestRender();
	};

	const refreshGitDirty = async (ctx?: ExtensionContext) => {
		const target = ctx ?? currentCtx;
		if (!target || gitRefreshInFlight) return;
		gitRefreshInFlight = true;
		try {
			const res = await pi.exec("git", ["status", "--porcelain", "--untracked-files=normal"], {
				cwd: target.cwd,
				timeout: 2000,
			});
			const nextDirty = res.code === 0 && res.stdout.trim().length > 0;
			if (nextDirty !== gitDirty) {
				gitDirty = nextDirty;
				updateTitle(target);
				requestRender();
			}
		} catch {
			// Keep previous dirty state when git is unavailable.
		} finally {
			gitRefreshInFlight = false;
		}
	};

	const installFooter = (ctx: ExtensionContext) => {
		if (ctx.mode !== "tui") return;
		ctx.ui.setFooter((tui, _theme, footerData) => {
			activeTui = tui;
			const unsubBranch = footerData.onBranchChange(() => {
				void refreshGitDirty(ctx);
				tui.requestRender();
			});

			return {
				dispose() {
					unsubBranch();
					if (activeTui === tui) activeTui = undefined;
				},
				invalidate() {},
				render(width: number): string[] {
					const branch = clean(footerData.getGitBranch(), 24);
					const name = projectName(ctx.cwd);
					const [stateIcon, stateShade] = STATES[activeState];

					const segments: Segment[] = [
						{
							text: `${ICONS.project} ${clip(name, 40)}${gitDirty && !branch ? "*" : ""}`,
							shade: "1;34",
							priority: 0,
						},
					];

					if (branch) {
						segments.push({
							text: `${ICONS.branch} ${clip(branch, 20)}${gitDirty ? "*" : ""}`,
							shade: gitDirty ? "33" : "90",
							priority: 5,
						});
					}

					segments.push({
						text: `${stateIcon} ${activeState}`,
						shade: stateShade,
						priority: 0,
					});

					const modelName = clean(ctx.model?.id, 40);
					if (modelName) {
						const routed = ctx.model?.provider === "router" ? latestRoutedModel(ctx) : undefined;
						const label = routed && routed !== modelName ? `${modelName} → ${routed}` : modelName;
						segments.push({
							text: `${ICONS.model} ${label}`,
							shade: "35",
							priority: 3,
						});
					}

					const thinking = clean(pi.getThinkingLevel(), 16);
					if (thinking && thinking !== "off") {
						segments.push({
							text: `${ICONS.mode} ${thinking}`,
							shade: "90",
							priority: 6,
						});
					}

					const usage = ctx.getContextUsage();
					if (usage && usage.percent !== null && usage.contextWindow > 0) {
						const pct = Math.max(0, Math.min(100, usage.percent));
						// Warn earlier on large cloud windows (512k+); use standard 60%/80% bands on <=128k local windows.
						const [warnPct, critPct] = usage.contextWindow <= 128_000 ? [60, 80] : [35, 50];
						const shade = pct >= critPct ? "31" : pct >= warnPct ? "33" : "36";
						const used = usage.tokens ?? Math.round((usage.contextWindow * pct) / 100);
						segments.push({
							text: `${ICONS.context} context ${Math.round(pct)}% · ${formatTokens(used)}/${formatTokens(usage.contextWindow)}`,
							shade,
							priority: 2,
						});
					}

					for (const [key, rawText] of footerData.getExtensionStatuses()) {
						const cleaned = clean(rawText, 36);
						if (!cleaned) continue;
						const shade = key === "plan-mode" ? "33" : "36";
						const prefix = key === "plan-mode" ? `${ICONS.tasks} ` : "";
						segments.push({
							text: `${prefix}${cleaned}`,
							shade,
							priority: 1,
						});
					}

					const sessionUsage = formatSessionUsage(ctx);
					if (sessionUsage) {
						segments.push({
							text: sessionUsage,
							shade: "90",
							priority: 4,
						});
					}

					const fitted = fitSegments(segments, Math.max(1, width));
					if (!useColor()) {
						return [truncateToWidth(fitted.map((seg) => seg.text).join(SEPARATOR), width)];
					}
					const sep = `\x1b[90m${SEPARATOR}\x1b[0m`;
					const line = fitted.map((seg) => `\x1b[${seg.shade}m${seg.text}\x1b[0m`).join(sep);
					return [truncateToWidth(line, width)];
				},
			};
		});
	};

	pi.on("session_start", (_event, ctx) => {
		currentCtx = ctx;
		activeState = "idle";
		stateBeforePrompt = "idle";
		if (ctx.mode === "tui") {
			ctx.ui.setWorkingIndicator({
				frames: ["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"].map((f) => ctx.ui.theme.fg("accent", f)),
				intervalMs: 90,
			});
			if (enabled) installFooter(ctx);
		}
		updateTitle(ctx);
		void refreshGitDirty(ctx);
	});

	pi.on("session_info_changed", (_event, ctx) => {
		updateTitle(ctx);
		requestRender();
	});

	pi.on("agent_start", (_event, ctx) => {
		setState("working", ctx);
	});

	pi.on("turn_start", (_event, ctx) => {
		if (activeState !== "needs input") setState("working", ctx);
	});

	pi.on("message_update", (event, ctx) => {
		if (activeState === "needs input") return;
		const kind = (event.assistantMessageEvent as { type?: string } | undefined)?.type;
		if (kind === "thinking_start" || kind === "thinking_delta") {
			setState("thinking", ctx);
		} else if (kind === "text_start" || kind === "toolcall_start") {
			setState("working", ctx);
		}
	});

	pi.on("tool_execution_start", (_event, ctx) => {
		if (activeState !== "needs input") setState("working", ctx);
	});

	pi.on("tool_execution_end", (event, ctx) => {
		if (event.toolName === "write" || event.toolName === "edit" || event.toolName === "bash") {
			void refreshGitDirty(ctx);
		}
	});

	pi.on("ui_prompt_start", (_event, ctx) => {
		stateBeforePrompt = activeState === "needs input" ? "working" : activeState;
		setState("needs input", ctx);
	});

	pi.on("ui_prompt_end", (_event, ctx) => {
		setState(stateBeforePrompt, ctx);
	});

	pi.on("agent_settled", (_event, ctx) => {
		setState("idle", ctx);
		void refreshGitDirty(ctx);
	});

	pi.on("model_select", () => {
		requestRender();
	});

	pi.on("thinking_level_select", () => {
		requestRender();
	});

	pi.on("session_shutdown", () => {
		activeTui = undefined;
		currentCtx = undefined;
	});

	pi.registerCommand("statusline", {
		description: "Toggle agy-style Nerd Font statusline footer",
		handler: async (_args, ctx) => {
			if (ctx.mode !== "tui") {
				ctx.ui.notify("statusline requires interactive mode", "error");
				return;
			}
			enabled = !enabled;
			if (enabled) {
				installFooter(ctx);
				ctx.ui.notify("Custom statusline enabled", "info");
			} else {
				ctx.ui.setFooter(undefined);
				ctx.ui.notify("Default Pi footer restored", "info");
			}
		},
	});
}
