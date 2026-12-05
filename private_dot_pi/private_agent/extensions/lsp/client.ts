/**
 * Lightweight LSP client and formatter for Pi (`lsp` extension).
 *
 * Sends `workspaceFolders` on initialize (required by `ty server` diagnostics), syncs edits via
 * `textDocument/didChange`, prefers pull diagnostics when advertised, and shuts servers down cleanly.
 */

import { type ChildProcessWithoutNullStreams, spawn } from "node:child_process";
import * as fsSync from "node:fs";
import * as fs from "node:fs/promises";
import * as path from "node:path";
import { pathToFileURL } from "node:url";

export { formatDiagnostics, formatHover, formatLocations, formatSymbols, toLspPosition } from "./format.ts";

export interface ServerSpec {
	command: string;
	args: string[];
	env?: Record<string, string>;
}

export interface LanguageSpec {
	languageId: string;
	extensions: string[];
	servers: ServerSpec[];
}

export const BUILTIN_LANGUAGES: readonly LanguageSpec[] = [
	{
		languageId: "python",
		extensions: [".py", ".pyi"],
		servers: [
			{ command: "ty", args: ["server"] },
			{ command: "basedpyright-langserver", args: ["--stdio"] },
			{ command: "pyright-langserver", args: ["--stdio"] },
		],
	},
	{
		languageId: "terraform",
		extensions: [".tf", ".tfvars", ".hcl"],
		servers: [
			{ command: "tofu-ls", args: ["serve"] },
			{ command: "terraform-ls", args: ["serve"] },
		],
	},
	{
		languageId: "typescript",
		extensions: [".ts", ".tsx", ".mts", ".cts"],
		servers: [{ command: "typescript-language-server", args: ["--stdio"] }],
	},
	{
		languageId: "javascript",
		extensions: [".js", ".jsx", ".mjs", ".cjs"],
		servers: [{ command: "typescript-language-server", args: ["--stdio"] }],
	},
	{ languageId: "go", extensions: [".go"], servers: [{ command: "gopls", args: [] }] },
	{ languageId: "rust", extensions: [".rs"], servers: [{ command: "rust-analyzer", args: [] }] },
	{ languageId: "lua", extensions: [".lua"], servers: [{ command: "lua-language-server", args: [] }] },
	{ languageId: "typst", extensions: [".typ"], servers: [{ command: "tinymist", args: [] }] },
	{
		languageId: "shellscript",
		extensions: [".sh", ".bash"],
		servers: [{ command: "bash-language-server", args: ["start"] }],
	},
	{ languageId: "c", extensions: [".c", ".h"], servers: [{ command: "clangd", args: [] }] },
	{ languageId: "cpp", extensions: [".cc", ".cpp", ".cxx", ".hpp", ".hh"], servers: [{ command: "clangd", args: [] }] },
	{
		languageId: "json",
		extensions: [".json", ".jsonc"],
		servers: [{ command: "vscode-json-language-server", args: ["--stdio"] }],
	},
	{
		languageId: "yaml",
		extensions: [".yml", ".yaml"],
		servers: [{ command: "yaml-language-server", args: ["--stdio"] }],
	},
];

const REQUEST_TIMEOUT_MS = 10_000;

export function commandAvailable(command: string, env: NodeJS.ProcessEnv = process.env): boolean {
	if (!command) return false;
	const isExec = (file: string): boolean => {
		try {
			if (!fsSync.statSync(file).isFile()) return false;
			fsSync.accessSync(file, fsSync.constants.X_OK);
			return true;
		} catch {
			return false;
		}
	};
	if (path.isAbsolute(command)) return isExec(command);
	const dirs = (env.PATH ?? "").split(path.delimiter).filter(Boolean);
	return dirs.some((dir) => isExec(path.join(dir, command)));
}

export function resolveLanguageSpec(
	filePath: string,
	extraLanguages: readonly LanguageSpec[] = [],
): LanguageSpec | undefined {
	const ext = path.extname(filePath).toLowerCase();
	return [...extraLanguages, ...BUILTIN_LANGUAGES].find((spec) => spec.extensions.includes(ext));
}

export function resolveServer(
	filePath: string,
	extraLanguages: readonly LanguageSpec[] = [],
	env: NodeJS.ProcessEnv = process.env,
): { languageId: string; server: ServerSpec; available: boolean; tried: string[] } | undefined {
	const spec = resolveLanguageSpec(filePath, extraLanguages);
	if (!spec || spec.servers.length === 0) return undefined;
	const hit = spec.servers.find((s) => commandAvailable(s.command, { ...env, ...(s.env ?? {}) }));
	const server = hit ?? spec.servers[0]!;
	return {
		languageId: spec.languageId,
		server,
		available: Boolean(hit),
		tried: spec.servers.map((s) => s.command),
	};
}

export function findWorkspaceProbeFile(
	cwd: string,
	extraLanguages: readonly LanguageSpec[] = [],
	env: NodeJS.ProcessEnv = process.env,
): string | undefined {
	const searchDirs = [cwd, path.join(cwd, "src")];
	const skip = new Set([".git", "node_modules", ".venv", "__pycache__", "dist", "build", "target"]);
	for (const dir of searchDirs) {
		if (!fsSync.existsSync(dir)) continue;
		const queue: Array<{ dir: string; depth: number }> = [{ dir, depth: 0 }];
		while (queue.length > 0) {
			const next = queue.shift()!;
			let entries: fsSync.Dirent[];
			try {
				entries = fsSync.readdirSync(next.dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
			} catch {
				continue;
			}
			for (const entry of entries) {
				if (entry.name.startsWith(".") || skip.has(entry.name)) continue;
				const full = path.join(next.dir, entry.name);
				if (entry.isFile()) {
					const resolved = resolveServer(full, extraLanguages, env);
					if (resolved?.available) return full;
				} else if (entry.isDirectory() && next.depth < 2) {
					queue.push({ dir: full, depth: next.depth + 1 });
				}
			}
		}
	}
	return undefined;
}

export class LspClient {
	private readonly command: string;
	private readonly args: readonly string[];
	private readonly cwd: string;
	private readonly env: NodeJS.ProcessEnv;
	private proc: ChildProcessWithoutNullStreams | undefined;
	private seq = 1;
	private buffer = Buffer.alloc(0);
	private pending = new Map<
		number,
		{ resolve: (v: unknown) => void; reject: (e: Error) => void; timer: ReturnType<typeof setTimeout> }
	>();
	private openDocs = new Map<string, { version: number; text: string }>();
	private pushedDiagnostics = new Map<string, unknown[]>();
	private pushedSeq = new Map<string, number>();
	private docChangeSeq = 0;
	private diagnosticWaiters = new Map<string, Array<() => void>>();
	private stderrTail = "";
	private initPromise: Promise<void> | undefined;
	private supportsPullDiagnostics = false;

	constructor(command: string, args: readonly string[], cwd: string, env: NodeJS.ProcessEnv) {
		this.command = command;
		this.args = args;
		this.cwd = cwd;
		this.env = env;
	}

	private start(): void {
		if (this.proc) return;
		const proc = spawn(this.command, [...this.args], {
			cwd: this.cwd,
			stdio: "pipe",
			env: this.env,
		});
		this.proc = proc;
		proc.stdout.on("data", (chunk: Buffer) => this.onData(chunk));
		proc.stderr.on("data", (chunk: Buffer) => {
			this.stderrTail = (this.stderrTail + chunk.toString("utf8")).slice(-2000);
		});
		proc.on("error", (err) => this.failAll(err));
		proc.on("exit", (code, signal) => {
			this.proc = undefined;
			this.initPromise = undefined;
			this.openDocs.clear();
			this.failAll(
				new Error(
					`LSP server '${this.command}' exited (code=${code}, signal=${signal})${this.stderrTail ? `\n${this.stderrTail.trim()}` : ""}`,
				),
			);
		});
	}

	private failAll(error: Error): void {
		for (const entry of this.pending.values()) {
			clearTimeout(entry.timer);
			entry.reject(error);
		}
		this.pending.clear();
		for (const waiters of this.diagnosticWaiters.values()) {
			for (const wake of waiters) wake();
		}
		this.diagnosticWaiters.clear();
	}

	private send(payload: Record<string, unknown>): void {
		this.start();
		if (!this.proc?.stdin.writable) {
			throw new Error(`LSP server '${this.command}' stdin is not writable`);
		}
		const body = JSON.stringify(payload);
		this.proc.stdin.write(`Content-Length: ${Buffer.byteLength(body, "utf8")}\r\n\r\n${body}`);
	}

	private onData(chunk: Buffer): void {
		this.buffer = Buffer.concat([this.buffer, chunk]);
		while (true) {
			const sep = this.buffer.indexOf("\r\n\r\n");
			if (sep < 0) return;
			const header = this.buffer.subarray(0, sep).toString("ascii");
			const match = /Content-Length:\s*(\d+)/i.exec(header);
			if (!match) {
				this.buffer = this.buffer.subarray(sep + 4);
				continue;
			}
			const len = Number(match[1]);
			const start = sep + 4;
			if (this.buffer.length < start + len) return;
			const rawBody = this.buffer.subarray(start, start + len).toString("utf8");
			this.buffer = this.buffer.subarray(start + len);
			let msg: any;
			try {
				msg = JSON.parse(rawBody);
			} catch {
				continue;
			}
			this.handleMessage(msg);
		}
	}

	private handleMessage(msg: any): void {
		// Server-initiated JSON-RPC request: return spec-compliant response so strict servers do not stall.
		if (msg.id !== undefined && typeof msg.method === "string") {
			const items = Array.isArray(msg.params?.items) ? msg.params.items : null;
			const result = msg.method === "workspace/configuration" && items ? items.map(() => null) : null;
			try {
				this.send({ jsonrpc: "2.0", id: msg.id, result });
			} catch {
				/* ignore */
			}
			return;
		}
		if (typeof msg.id === "number" && this.pending.has(msg.id)) {
			const entry = this.pending.get(msg.id)!;
			this.pending.delete(msg.id);
			clearTimeout(entry.timer);
			if (msg.error) {
				entry.reject(new Error(msg.error.message || JSON.stringify(msg.error)));
			} else {
				entry.resolve(msg.result);
			}
			return;
		}
		if (msg.method === "textDocument/publishDiagnostics" && typeof msg.params?.uri === "string") {
			this.pushedDiagnostics.set(msg.params.uri, Array.isArray(msg.params.diagnostics) ? msg.params.diagnostics : []);
			this.pushedSeq.set(msg.params.uri, this.docChangeSeq);
			const waiters = this.diagnosticWaiters.get(msg.params.uri);
			if (waiters) {
				this.diagnosticWaiters.delete(msg.params.uri);
				for (const wake of waiters) wake();
			}
		}
	}

	request(
		method: string,
		params: Record<string, unknown>,
		timeoutMs = REQUEST_TIMEOUT_MS,
		signal?: AbortSignal,
	): Promise<unknown> {
		if (signal?.aborted) {
			return Promise.reject(new Error(`LSP ${method} aborted`));
		}
		const id = this.seq++;
		return new Promise((resolve, reject) => {
			const onAbort = () => {
				if (!this.pending.delete(id)) return;
				clearTimeout(timer);
				reject(new Error(`LSP ${method} aborted`));
			};
			const cleanup = () => {
				clearTimeout(timer);
				signal?.removeEventListener("abort", onAbort);
			};
			const timer = setTimeout(() => {
				if (!this.pending.delete(id)) return;
				signal?.removeEventListener("abort", onAbort);
				reject(new Error(`LSP ${method} timed out after ${timeoutMs}ms (${this.command})`));
			}, timeoutMs);
			signal?.addEventListener("abort", onAbort, { once: true });
			this.pending.set(id, {
				resolve: (v) => {
					cleanup();
					resolve(v);
				},
				reject: (e) => {
					cleanup();
					reject(e);
				},
				timer,
			});
			try {
				this.send({ jsonrpc: "2.0", id, method, params });
			} catch (err) {
				this.pending.delete(id);
				cleanup();
				reject(err instanceof Error ? err : new Error(String(err)));
			}
		});
	}

	notify(method: string, params: Record<string, unknown>): void {
		this.send({ jsonrpc: "2.0", method, params });
	}

	async ensureInitialized(): Promise<void> {
		if (!this.initPromise) {
			this.initPromise = (async () => {
				const rootUri = pathToFileURL(this.cwd).href;
				const result = (await this.request("initialize", {
					processId: process.pid,
					rootUri,
					workspaceFolders: [{ uri: rootUri, name: path.basename(this.cwd) || "workspace" }],
					capabilities: {
						workspace: { workspaceFolders: true },
						textDocument: {
							publishDiagnostics: {},
							hover: { contentFormat: ["markdown", "plaintext"] },
							documentSymbol: { hierarchicalDocumentSymbolSupport: true },
						},
					},
				})) as { capabilities?: { diagnosticProvider?: unknown } } | undefined;
				this.supportsPullDiagnostics = Boolean(result?.capabilities?.diagnosticProvider);
				this.notify("initialized", {});
			})().catch((err) => {
				this.initPromise = undefined;
				throw err;
			});
		}
		await this.initPromise;
	}

	async syncFile(filePath: string, languageId: string): Promise<string> {
		await this.ensureInitialized();
		const uri = pathToFileURL(filePath).href;
		const text = await fs.readFile(filePath, "utf8");
		const existing = this.openDocs.get(uri);
		if (!existing) {
			this.docChangeSeq++;
			this.openDocs.set(uri, { version: 1, text });
			this.notify("textDocument/didOpen", {
				textDocument: { uri, languageId, version: 1, text },
			});
		} else if (existing.text !== text) {
			const version = existing.version + 1;
			this.docChangeSeq++;
			this.openDocs.set(uri, { version, text });
			this.pushedDiagnostics.delete(uri);
			this.pushedSeq.delete(uri);
			this.notify("textDocument/didChange", {
				textDocument: { uri, version },
				contentChanges: [{ text }],
			});
		}
		return uri;
	}

	async getDiagnostics(
		filePath: string,
		languageId: string,
		signal?: AbortSignal,
		pushWaitMs = 1_500,
	): Promise<unknown[]> {
		const uri = await this.syncFile(filePath, languageId);
		if (signal?.aborted) throw new Error("LSP diagnostics aborted");
		if (this.supportsPullDiagnostics) {
			try {
				const res = (await this.request(
					"textDocument/diagnostic",
					{ textDocument: { uri } },
					REQUEST_TIMEOUT_MS,
					signal,
				)) as { items?: unknown[] } | undefined;
				if (Array.isArray(res?.items)) return res.items;
			} catch {
				if (signal?.aborted) throw new Error("LSP diagnostics aborted");
				// Fall back to push diagnostics if a server rejects pull requests.
			}
		}
		if (this.pushedDiagnostics.has(uri) && (this.pushedSeq.get(uri) ?? 0) < this.docChangeSeq) {
			this.pushedDiagnostics.delete(uri);
			this.pushedSeq.delete(uri);
			try {
				this.notify("textDocument/didSave", { textDocument: { uri } });
			} catch {
				/* ignore */
			}
		}
		if (!this.pushedDiagnostics.has(uri)) {
			await new Promise<void>((resolve, reject) => {
				let done = false;
				const removeWaiter = () => {
					const current = this.diagnosticWaiters.get(uri);
					if (!current) return;
					const remaining = current.filter((fn) => fn !== wake);
					if (remaining.length === 0) this.diagnosticWaiters.delete(uri);
					else this.diagnosticWaiters.set(uri, remaining);
				};
				const wake = () => {
					if (done) return;
					done = true;
					clearTimeout(timer);
					signal?.removeEventListener("abort", onAbort);
					removeWaiter();
					resolve();
				};
				const onAbort = () => {
					if (done) return;
					done = true;
					clearTimeout(timer);
					removeWaiter();
					reject(new Error("LSP diagnostics aborted"));
				};
				const timer = setTimeout(wake, pushWaitMs);
				signal?.addEventListener("abort", onAbort, { once: true });
				const list = this.diagnosticWaiters.get(uri) ?? [];
				list.push(wake);
				this.diagnosticWaiters.set(uri, list);
			});
		}
		return this.pushedDiagnostics.get(uri) ?? [];
	}

	async shutdown(): Promise<void> {
		const proc = this.proc;
		if (!proc) return;
		const exited = new Promise<void>((resolve) => {
			if (proc.exitCode !== null || proc.killed) {
				resolve();
				return;
			}
			proc.once("exit", () => resolve());
		});
		try {
			if (this.initPromise && proc.stdin.writable) {
				await Promise.race([
					this.request("shutdown", {}, 1_000).catch(() => undefined),
					new Promise<void>((resolve) => setTimeout(resolve, 1_000)),
				]);
				this.notify("exit", {});
				proc.stdin.end();
			}
		} catch {
			/* ignore shutdown handshake errors */
		}
		this.proc = undefined;
		this.initPromise = undefined;
		this.openDocs.clear();
		this.pushedDiagnostics.clear();
		this.pushedSeq.clear();
		const waitForExit = async (ms: number): Promise<boolean> => {
			let done = false;
			let timer: ReturnType<typeof setTimeout> | undefined;
			await Promise.race([
				exited.then(() => {
					done = true;
				}),
				new Promise<void>((resolve) => {
					const t = setTimeout(resolve, ms);
					timer = t;
					(t as unknown as { unref?: () => void }).unref?.();
				}),
			]);
			if (timer) clearTimeout(timer);
			return done;
		};
		if (!(await waitForExit(250))) {
			try {
				proc.kill("SIGTERM");
			} catch {
				/* ignore */
			}
			if (!(await waitForExit(250))) {
				try {
					if (proc.exitCode === null) proc.kill("SIGKILL");
				} catch {
					/* ignore */
				}
			}
		}
		this.failAll(new Error("LSP server shut down"));
	}
}
