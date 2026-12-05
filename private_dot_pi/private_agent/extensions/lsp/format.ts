/**
 * Pure LSP position and output formatters for Pi's `lsp` extension.
 */

import * as path from "node:path";
import { fileURLToPath } from "node:url";

const MAX_ITEMS = 80;
const MAX_OUTPUT_CHARS = 16_000;
const SEVERITY_LABELS: Record<number, string> = { 1: "error", 2: "warning", 3: "info", 4: "hint" };

export function toLspPosition(line: number, character: number): { line: number; character: number } {
	return { line: Math.max(0, Math.floor(line) - 1), character: Math.max(0, Math.floor(character) - 1) };
}

function relativeUri(cwd: string, uri: string | undefined): string {
	if (!uri?.startsWith("file://")) return uri ?? "";
	try {
		const decoded = fileURLToPath(uri);
		return path.relative(cwd, decoded) || path.basename(decoded);
	} catch {
		return uri;
	}
}

function formatRange(range: { start?: { line?: number; character?: number } } | undefined): string {
	const start = range?.start;
	if (!start) return "";
	return `${Number(start.line ?? 0) + 1}:${Number(start.character ?? 0) + 1}`;
}

function clipOutput(text: string): string {
	if (text.length <= MAX_OUTPUT_CHARS) return text;
	return `${text.slice(0, MAX_OUTPUT_CHARS)}\n\n[truncated ${text.length - MAX_OUTPUT_CHARS} chars]`;
}

export function formatLocations(cwd: string, raw: unknown): string {
	const items = Array.isArray(raw) ? raw : raw ? [raw] : [];
	if (items.length === 0) return "(none)";
	const lines = items.slice(0, MAX_ITEMS).map((loc: any) => {
		const uri = loc?.uri ?? loc?.targetUri;
		const range = loc?.range ?? loc?.targetSelectionRange ?? loc?.targetRange;
		return `${relativeUri(cwd, uri)}:${formatRange(range)}`;
	});
	if (items.length > MAX_ITEMS) lines.push(`[+${items.length - MAX_ITEMS} more]`);
	return clipOutput(lines.join("\n"));
}

export function formatHover(raw: unknown): string {
	if (!raw || typeof raw !== "object") return "(no hover info)";
	const contents = (raw as { contents?: unknown }).contents;
	const renderPart = (part: unknown): string => {
		if (typeof part === "string") return part;
		if (
			part &&
			typeof part === "object" &&
			"value" in part &&
			typeof (part as { value?: unknown }).value === "string"
		) {
			return (part as { value: string }).value;
		}
		return "";
	};
	const text = Array.isArray(contents) ? contents.map(renderPart).filter(Boolean).join("\n\n") : renderPart(contents);
	return clipOutput(text.trim() || "(no hover info)");
}

export function formatSymbols(cwd: string, raw: unknown, filter?: string): string {
	const out: string[] = [];
	const needle = filter?.trim().toLowerCase() ?? "";
	const visit = (item: any, parent?: string) => {
		if (!item || typeof item !== "object") return;
		const name = typeof item.name === "string" ? item.name : "<unnamed>";
		const container = typeof item.containerName === "string" && item.containerName ? item.containerName : parent;
		const fullName = container ? `${container}.${name}` : name;
		const loc = item.location ?? { uri: item.uri, range: item.selectionRange ?? item.range };
		const pos = formatRange(loc?.range);
		const file = loc?.uri ? relativeUri(cwd, loc.uri) : "";
		const suffix = file ? (pos ? `${file}:${pos}` : file) : pos;
		const line = suffix ? `${fullName} (${suffix})` : fullName;
		if (!needle || line.toLowerCase().includes(needle)) out.push(line);
		if (Array.isArray(item.children)) {
			for (const child of item.children) visit(child, fullName);
		}
	};
	if (Array.isArray(raw)) {
		for (const item of raw) visit(item);
	}
	if (out.length === 0) return "(no symbols)";
	const shown = out.slice(0, MAX_ITEMS);
	if (out.length > MAX_ITEMS) shown.push(`[+${out.length - MAX_ITEMS} more]`);
	return clipOutput(shown.join("\n"));
}

export function formatDiagnostics(cwd: string, filePath: string, raw: unknown): string {
	const list = Array.isArray(raw) ? raw : [];
	if (list.length === 0) return `0 diagnostics in ${path.relative(cwd, filePath) || path.basename(filePath)}`;
	const rel = path.relative(cwd, filePath) || path.basename(filePath);
	const lines = list.slice(0, MAX_ITEMS).map((d: any) => {
		const sev = SEVERITY_LABELS[Number(d?.severity ?? 1)] ?? "diag";
		const pos = formatRange(d?.range);
		const code = d?.code !== undefined && d?.code !== null ? ` [${d.code}]` : "";
		const msg = typeof d?.message === "string" ? d.message.replace(/\s+/g, " ").trim() : "";
		return `${rel}:${pos} ${sev}${code}: ${msg}`;
	});
	if (list.length > MAX_ITEMS) lines.push(`[+${list.length - MAX_ITEMS} more]`);
	return clipOutput(lines.join("\n"));
}
