/**
 * Compact on-demand LSP tool for Pi (`lsp`).
 *
 * Exposes a single multi-action tool (`definition`, `references`, `hover`, `symbols`, `diagnostics`)
 * to keep tool-schema overhead minimal for local open-weight models while supporting `ty server`,
 * `tofu-ls`, and standard language servers with clean `session_shutdown` cleanup.
 */

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import { StringEnum } from "@earendil-works/pi-ai";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Text } from "@earendil-works/pi-tui";
import { Type } from "typebox";
import {
	findWorkspaceProbeFile,
	formatDiagnostics,
	formatHover,
	formatLocations,
	formatSymbols,
	type LanguageSpec,
	LspClient,
	resolveServer,
	toLspPosition,
} from "./client.ts";

const ACTIONS = ["definition", "references", "hover", "symbols", "diagnostics"] as const;

function loadExtraLanguages(): LanguageSpec[] {
	const cfgPath = path.join(os.homedir(), ".pi", "agent", "lsp.json");
	if (!fs.existsSync(cfgPath)) return [];
	try {
		const parsed = JSON.parse(fs.readFileSync(cfgPath, "utf8")) as {
			languages?: Record<string, Partial<LanguageSpec>>;
		};
		return Object.values(parsed.languages ?? {})
			.filter((entry): entry is LanguageSpec =>
				Boolean(
					entry.languageId &&
						Array.isArray(entry.extensions) &&
						Array.isArray(entry.servers) &&
						entry.servers.length > 0,
				),
			)
			.map((entry) => ({
				languageId: entry.languageId,
				extensions: entry.extensions.map((e) => e.toLowerCase()),
				servers: entry.servers,
			}));
	} catch {
		return [];
	}
}

export default function (pi: ExtensionAPI) {
	const clients = new Map<string, LspClient>();

	async function shutdownAll(): Promise<void> {
		const active = [...clients.values()];
		clients.clear();
		await Promise.allSettled(active.map((c) => c.shutdown()));
	}

	pi.on("session_shutdown", async () => {
		await shutdownAll();
	});

	function getClient(
		cwd: string,
		filePath: string,
		extraLanguages: LanguageSpec[],
	): { client: LspClient; languageId: string } {
		const resolved = resolveServer(filePath, extraLanguages);
		if (!resolved) {
			throw new Error(`No LSP server mapping for ${path.extname(filePath) || filePath}`);
		}
		if (!resolved.available) {
			throw new Error(`No installed LSP server for ${resolved.languageId} (tried: ${resolved.tried.join(", ")})`);
		}
		const env = { ...process.env, ...(resolved.server.env ?? {}) };
		const key = `${cwd}:${resolved.server.command}:${resolved.server.args.join(" ")}`;
		let client = clients.get(key);
		if (!client) {
			client = new LspClient(resolved.server.command, resolved.server.args, cwd, env);
			clients.set(key, client);
		}
		return { client, languageId: resolved.languageId };
	}

	pi.registerTool({
		name: "lsp",
		label: "LSP",
		description:
			"On-demand LSP code intelligence: definition, references, hover (1-based line/character), document or workspace symbols, and live diagnostics.",
		promptSnippet: "Query language server for definition, references, hover/types, symbols, or diagnostics",
		promptGuidelines: [
			"Use lsp for symbol definitions, references, hover types, document/workspace symbols, and live type diagnostics.",
		],
		parameters: Type.Object({
			action: StringEnum(ACTIONS, { description: "LSP operation to perform" }),
			filePath: Type.Optional(Type.String({ description: "File path (required except workspace symbols)" })),
			line: Type.Optional(Type.Number({ description: "1-based line number (for definition, references, hover)" })),
			character: Type.Optional(
				Type.Number({ description: "1-based column number (for definition, references, hover)" }),
			),
			query: Type.Optional(
				Type.String({ description: "Symbol filter (document symbols) or search query (workspace symbols)" }),
			),
			includeDeclaration: Type.Optional(
				Type.Boolean({ description: "Include declaration in references (default true)" }),
			),
		}),
		async execute(_toolCallId, params, signal, _onUpdate, ctx) {
			if (signal?.aborted) throw new Error("LSP request aborted");
			const cwd = ctx.cwd;
			const extraLanguages = loadExtraLanguages();
			const requireFile = (): string => {
				if (!params.filePath?.trim()) {
					throw new Error(`filePath is required for lsp ${params.action}`);
				}
				return path.isAbsolute(params.filePath) ? params.filePath : path.resolve(cwd, params.filePath);
			};
			const requirePosition = () => {
				if (params.line === undefined || params.character === undefined) {
					throw new Error(`line and character (1-based) are required for lsp ${params.action}`);
				}
				return toLspPosition(params.line, params.character);
			};

			if (params.action === "symbols" && !params.filePath?.trim()) {
				const query = params.query?.trim();
				if (!query) throw new Error("query is required for workspace symbols when filePath is omitted");
				const probe = findWorkspaceProbeFile(cwd, extraLanguages);
				if (!probe) throw new Error("No supported source file found to start an LSP server; pass filePath instead");
				const { client, languageId } = getClient(cwd, probe, extraLanguages);
				await client.syncFile(probe, languageId);
				const raw = await client.request("workspace/symbol", { query }, undefined, signal);
				return { content: [{ type: "text", text: formatSymbols(cwd, raw) }], details: { action: "symbols", query } };
			}

			const absPath = requireFile();
			const { client, languageId } = getClient(cwd, absPath, extraLanguages);

			if (params.action === "diagnostics") {
				const raw = await client.getDiagnostics(absPath, languageId, signal);
				return {
					content: [{ type: "text", text: formatDiagnostics(cwd, absPath, raw) }],
					details: { action: "diagnostics", filePath: absPath, count: raw.length },
				};
			}

			const uri = await client.syncFile(absPath, languageId);
			if (params.action === "symbols") {
				const raw = await client.request("textDocument/documentSymbol", { textDocument: { uri } }, undefined, signal);
				return {
					content: [{ type: "text", text: formatSymbols(cwd, raw, params.query) }],
					details: { action: "symbols", filePath: absPath },
				};
			}

			const position = requirePosition();
			if (params.action === "definition") {
				const raw = await client.request(
					"textDocument/definition",
					{ textDocument: { uri }, position },
					undefined,
					signal,
				);
				return {
					content: [{ type: "text", text: formatLocations(cwd, raw) }],
					details: { action: "definition", filePath: absPath },
				};
			}
			if (params.action === "references") {
				const raw = await client.request(
					"textDocument/references",
					{
						textDocument: { uri },
						position,
						context: { includeDeclaration: params.includeDeclaration ?? true },
					},
					undefined,
					signal,
				);
				return {
					content: [{ type: "text", text: formatLocations(cwd, raw) }],
					details: { action: "references", filePath: absPath },
				};
			}
			const raw = await client.request("textDocument/hover", { textDocument: { uri }, position }, undefined, signal);
			return {
				content: [{ type: "text", text: formatHover(raw) }],
				details: { action: "hover", filePath: absPath },
			};
		},
		renderCall(args, theme) {
			const target = args.filePath ? `${args.filePath}${args.line ? `:${args.line}` : ""}` : args.query || "";
			return new Text(theme.fg("toolTitle", theme.bold(`lsp ${args.action ?? ""} `)) + theme.fg("muted", target), 0, 0);
		},
		renderResult(result, { expanded }, theme) {
			const first = result.content[0];
			const text = first?.type === "text" && first.text ? first.text : "(no output)";
			if (expanded) return new Text(text, 0, 0);
			const lines = text.split("\n");
			const preview =
				lines.slice(0, 6).join("\n") +
				(lines.length > 6 ? `\n${theme.fg("muted", `... (+${lines.length - 6} lines, Alt+O to expand)`)}` : "");
			return new Text(preview, 0, 0);
		},
	});
}
