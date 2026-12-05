// Ambient type declarations for Pi extension hosts and Node built-ins checked via `tsc --noEmit`.

declare namespace NodeJS {
	type ProcessEnv = Record<string, string | undefined>;
	type Signals = string;
	interface ErrnoException extends Error {
		code?: string;
		errno?: number;
		syscall?: string;
		path?: string;
	}
	interface ReadableStream {
		on(event: string, listener: (...args: any[]) => void): this;
		once?(event: string, listener: (...args: any[]) => void): this;
		setEncoding(encoding: string): this;
		resume?(): this;
		destroy?(err?: Error): this;
	}
	interface WritableStream {
		readonly writable: boolean;
		readonly isTTY?: boolean;
		write(chunk: string | Uint8Array): boolean;
		end(): void;
	}
}

declare interface Buffer extends Uint8Array {
	readonly byteLength: number;
	toString(encoding?: string): string;
	indexOf(value: string | Uint8Array | number, byteOffset?: number): number;
	subarray(start?: number, end?: number): Buffer;
}

declare var Buffer: {
	alloc(size: number): Buffer;
	from(input: string | Uint8Array, encoding?: string): Buffer;
	concat(list: readonly Uint8Array[], totalLength?: number): Buffer;
	byteLength(str: string, encoding?: string): number;
};

declare var process: {
	readonly pid: number;
	readonly platform: string;
	readonly argv: string[];
	readonly execPath: string;
	readonly env: NodeJS.ProcessEnv;
	readonly stdout: NodeJS.WritableStream;
	readonly stderr: NodeJS.WritableStream;
	cwd(): string;
};

declare module "node:child_process" {
	export interface ChildProcessWithoutNullStreams {
		readonly stdin: NodeJS.WritableStream;
		readonly stdout: NodeJS.ReadableStream;
		readonly stderr: NodeJS.ReadableStream;
		readonly exitCode: number | null;
		readonly signalCode: NodeJS.Signals | null;
		readonly killed: boolean;
		kill(signal?: string | number): boolean;
		on(event: string, listener: (...args: any[]) => void): this;
		once(event: string, listener: (...args: any[]) => void): this;
	}
	export interface SpawnSyncReturns {
		readonly status: number | null;
		readonly stdout: string;
		readonly stderr: string;
		readonly error?: Error;
	}
	export function spawn(
		command: string,
		args?: readonly string[],
		options?: Record<string, unknown>,
	): ChildProcessWithoutNullStreams;
	export function spawnSync(
		command: string,
		args?: readonly string[],
		options?: Record<string, unknown>,
	): SpawnSyncReturns;
}

declare module "node:dns/promises" {
	export function lookup(
		hostname: string,
		options: { all: true; verbatim?: boolean },
	): Promise<Array<{ address: string; family: number }>>;
	export function lookup(
		hostname: string,
		options?: Record<string, unknown>,
	): Promise<{ address: string; family: number }>;
}

declare module "node:fs" {
	export interface Dirent {
		readonly name: string;
		isFile(): boolean;
		isDirectory(): boolean;
		isSymbolicLink(): boolean;
	}
	export interface Stats {
		isFile(): boolean;
		isDirectory(): boolean;
		isSymbolicLink(): boolean;
	}
	export const constants: { readonly X_OK: number; readonly R_OK: number; readonly W_OK: number };
	export const promises: {
		mkdtemp(prefix: string): Promise<string>;
		readFile(p: string, encoding: "utf8" | "utf-8"): Promise<string>;
		writeFile(p: string, data: string | Uint8Array, options?: Record<string, unknown> | string): Promise<void>;
		rm(p: string, options?: { recursive?: boolean; force?: boolean }): Promise<void>;
		unlink(p: string): Promise<void>;
	};
	export function accessSync(p: string, mode?: number): void;
	export function chmodSync(p: string, mode: number): void;
	export function existsSync(p: string): boolean;
	export function lstatSync(p: string): Stats;
	export function mkdtempSync(prefix: string): string;
	export function readdirSync(p: string, options: { withFileTypes: true }): Dirent[];
	export function readdirSync(p: string): string[];
	export function readFileSync(p: string, encoding: "utf8" | "utf-8"): string;
	export function readlinkSync(p: string): string;
	export function realpathSync(p: string): string;
	export function rmSync(p: string, options?: { recursive?: boolean; force?: boolean }): void;
	export function statSync(p: string): Stats;
	export function unlinkSync(p: string): void;
	export function writeFileSync(p: string, data: string | Uint8Array, options?: Record<string, unknown> | string): void;
}

declare module "node:fs/promises" {
	export function readFile(p: string, encoding: "utf8" | "utf-8"): Promise<string>;
}

declare module "node:https" {
	export interface IncomingMessage extends NodeJS.ReadableStream {
		readonly statusCode?: number;
		readonly headers: Record<string, string | string[] | undefined>;
		readonly complete: boolean;
		resume(): this;
		destroy(error?: Error): this;
	}
	export interface ClientRequest {
		on(event: string, listener: (...args: any[]) => void): this;
		end(): void;
		destroy(error?: Error): this;
	}
	export interface RequestOptions {
		protocol?: string;
		hostname?: string;
		port?: number | string;
		path?: string;
		method?: string;
		servername?: string;
		headers?: Record<string, string>;
		signal?: AbortSignal;
		lookup?: (
			hostname: string,
			options: any,
			callback: (err: Error | null, address: any, family?: number) => void,
		) => void;
	}
	export function request(options: RequestOptions, callback?: (res: IncomingMessage) => void): ClientRequest;
}

declare module "node:net" {
	export function isIP(input: string): 0 | 4 | 6;
}

declare module "node:os" {
	export function homedir(): string;
	export function tmpdir(): string;
}

declare module "node:path" {
	export const delimiter: string;
	export const sep: string;
	export function basename(p: string, suffix?: string): string;
	export function dirname(p: string): string;
	export function extname(p: string): string;
	export function isAbsolute(p: string): boolean;
	export function join(...paths: string[]): string;
	export function normalize(p: string): string;
	export function parse(p: string): { root: string; dir: string; base: string; ext: string; name: string };
	export function relative(from: string, to: string): string;
	export function resolve(...paths: string[]): string;
	const _default: {
		delimiter: string;
		sep: string;
		basename: typeof basename;
		dirname: typeof dirname;
		extname: typeof extname;
		isAbsolute: typeof isAbsolute;
		join: typeof join;
		normalize: typeof normalize;
		parse: typeof parse;
		relative: typeof relative;
		resolve: typeof resolve;
	};
	export default _default;
}

declare module "node:url" {
	export function fileURLToPath(url: string | URL): string;
	export function pathToFileURL(path: string): URL;
}

declare module "typebox" {
	export const Type: {
		Object(props: Record<string, any>, opts?: Record<string, unknown>): any;
		Optional(schema: any): any;
		String(opts?: Record<string, unknown>): any;
		Number(opts?: Record<string, unknown>): any;
		Boolean(opts?: Record<string, unknown>): any;
		Array(items: any, opts?: Record<string, unknown>): any;
		Union(schemas: any[], opts?: Record<string, unknown>): any;
		Literal(value: string | number | boolean, opts?: Record<string, unknown>): any;
	};
}

declare module "@earendil-works/pi-agent-core" {
	export type ThinkingLevel = "off" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";
	export interface AgentMessage {
		role: string;
		content?: any;
		[key: string]: any;
	}
	export interface AgentToolResult<T = any> {
		content: Array<{ type: string; text?: string; [key: string]: any }>;
		details?: T;
		isError?: boolean;
	}
}

declare module "@earendil-works/pi-ai" {
	export interface TextContent {
		type: "text";
		text: string;
	}
	export interface UserMessage {
		role: "user";
		content: string | Array<TextContent | Record<string, any>>;
		timestamp?: number;
	}
	export interface AssistantMessage {
		role: "assistant";
		content: Array<TextContent | Record<string, any>>;
		provider?: string;
		model?: string;
		stopReason?: string;
		errorMessage?: string;
		usage?: {
			input?: number;
			output?: number;
			cacheRead?: number;
			cacheWrite?: number;
			totalTokens?: number;
			cost?: { total?: number; [key: string]: number | undefined };
		};
	}
	export type Message =
		| UserMessage
		| AssistantMessage
		| {
				role: "toolResult";
				toolName: string;
				toolCallId?: string;
				content?: any;
				isError?: boolean;
				details?: any;
				[key: string]: any;
		  }
		| { role: string; content?: any; [key: string]: any };
	export interface Model<T = any> {
		provider: string;
		id: string;
		name?: string;
		api?: T;
		contextWindow?: number;
		maxTokens?: number;
		virtual?: boolean;
		isVirtual?: boolean;
	}
	export function StringEnum<T extends readonly string[]>(values: T, opts?: Record<string, unknown>): any;
	export function uuidv7(): string;
	export function complete(
		model: Model<any>,
		context: Record<string, any>,
		options?: Record<string, any>,
	): Promise<AssistantMessage>;
}

declare module "@earendil-works/pi-tui" {
	export interface TUI {
		requestRender(): void;
		terminal?: { columns?: number; rows?: number };
	}
	export class Text {
		constructor(text: string, paddingX?: number, paddingY?: number);
	}
	export class Container {
		addChild(child: any): void;
	}
	export class Markdown {
		constructor(text: string, paddingX?: number, paddingY?: number, theme?: any);
	}
	export class Spacer {
		constructor(lines?: number);
	}
	export const Key: Record<string, any>;
	export function truncateToWidth(text: string, width: number, ellipsis?: string): string;
	export function visibleWidth(text: string): number;
}

declare module "@earendil-works/pi-coding-agent" {
	import type { AgentMessage, AgentToolResult, ThinkingLevel } from "@earendil-works/pi-agent-core";
	import type { AssistantMessage, Message, Model } from "@earendil-works/pi-ai";
	import type { TUI } from "@earendil-works/pi-tui";
	export const CONFIG_DIR_NAME: string;
	export const DEFAULT_MAX_BYTES: number;
	export const DEFAULT_MAX_LINES: number;
	export type JsonAgentSessionEvent = Record<string, any>;
	export function getAgentDir(): string;
	export function parseFrontmatter<T = Record<string, any>>(content: string): { frontmatter: T; body: string };
	export function formatReadLineRange(offset?: unknown, limit?: unknown): string;
	export function getMarkdownTheme(): any;
	export function convertToLlm(messages: readonly AgentMessage[]): Message[];
	export function serializeConversation(messages: readonly Message[]): string;
	export function truncateHead(
		text: string,
		opts?: Record<string, any>,
	): { content: string; truncated: boolean; totalBytes: number; outputBytes: number };
	export function withFileMutationQueue<T>(filePath: string, fn: () => Promise<T>): Promise<T>;
	export class BorderedLoader {
		readonly signal: AbortSignal;
		onAbort?: () => void;
		constructor(tui: any, theme: any, label: string);
	}
	export interface SessionEntry {
		id: string;
		parentId: string | null;
		type: string;
		message?: any;
		customType?: string;
		data?: any;
		[key: string]: any;
	}
	export interface ExtensionTheme {
		fg(color: string, text: string): string;
		bg(color: string, text: string): string;
		bold(text: string): string;
		italic(text: string): string;
		strikethrough(text: string): string;
	}
	export interface FooterData {
		onBranchChange(cb: () => void): () => void;
		getGitBranch(): string | undefined;
		getExtensionStatuses(): Map<string, string>;
	}
	export interface ExtensionContext {
		readonly cwd: string;
		readonly hasUI: boolean;
		readonly mode?: string;
		readonly model?: Model<any>;
		readonly thinkingLevel?: ThinkingLevel;
		readonly modelRegistry: {
			getAvailable(): Model<any>[];
			complete(
				model: Model<any>,
				context: Record<string, any>,
				options?: Record<string, any>,
			): Promise<AssistantMessage>;
			getApiKeyAndHeaders?(
				model: Model<any>,
			): Promise<{ ok: boolean; apiKey?: string; headers?: Record<string, string> }>;
			getApiKey?(model: Model<any>): Promise<string | undefined>;
		};
		readonly sessionManager: {
			getLeafEntry(): SessionEntry | null;
			getEntry?(id: string): SessionEntry | undefined;
			getBranch(): SessionEntry[];
			getEntries(): SessionEntry[];
			getSessionFile(): string | undefined;
			getSessionName?(): string | undefined;
		};
		isProjectTrusted(): boolean;
		getContextUsage(): { tokens: number | null; contextWindow: number; percent: number | null } | undefined;
		isIdle?(): boolean;
		ui: {
			select(prompt: string, options: string[]): Promise<string | undefined>;
			confirm(title: string, message: string): Promise<boolean>;
			input(prompt: string, placeholder?: string): Promise<string | undefined>;
			editor(title: string, initialValue?: string): Promise<string | undefined>;
			notify(message: string, level?: "info" | "warning" | "error"): void;
			setStatus(id: string, text: string | undefined): void;
			setWidget(id: string, content: string[] | undefined): void;
			setTitle(title: string): void;
			setEditorText(text: string): void;
			setWorkingIndicator(opts: Record<string, any> | undefined): void;
			setFooter(factory: ((tui: TUI, theme: ExtensionTheme, footerData: FooterData) => any) | undefined): void;
			custom<T = any>(
				factory: (tui: TUI, theme: ExtensionTheme, keybindings: any, done: (result: T) => void) => any,
			): Promise<T>;
			theme: ExtensionTheme;
		};
	}
	export interface ToolDefinition {
		name: string;
		label?: string;
		description: string;
		promptSnippet?: string;
		promptGuidelines?: string[];
		parameters: any;
		execute(
			toolCallId: string,
			params: any,
			signal: AbortSignal | undefined,
			onUpdate: ((partial: AgentToolResult<any>) => void) | undefined,
			ctx: ExtensionContext,
		): Promise<AgentToolResult<any>>;
		renderCall?(args: any, theme: ExtensionTheme, context?: any): any;
		renderResult?(result: AgentToolResult<any>, options: { expanded: boolean }, theme: ExtensionTheme, context?: any): any;
	}
	export interface ModelRouteRequest<TState = unknown> {
		reason: string;
		messages: readonly Message[];
		thinkingLevel: ThinkingLevel;
		state?: TState;
		failed?: { model: Model<any>; thinkingLevel?: ThinkingLevel };
	}
	export interface ModelRoute<TState = unknown> {
		model: Model<any>;
		thinkingLevel: ThinkingLevel;
		state?: TState;
	}
	export interface ExtensionAPI {
		on(event: string, handler: (event: any, ctx: ExtensionContext) => any): void;
		registerTool(tool: ToolDefinition): void;
		registerCommand(
			name: string,
			config: {
				description: string;
				handler: (
					args: string,
					ctx: ExtensionContext & {
						newSession(opts?: {
							parentSession?: string;
							withSession?: (replacementCtx: ExtensionContext) => Promise<void> | void;
						}): Promise<{ cancelled?: boolean }>;
						waitForIdle(): Promise<void>;
					},
				) => any;
			},
		): void;
		registerShortcut(key: any, config: { description: string; handler: (ctx: ExtensionContext) => any }): void;
		registerFlag(name: string, config: Record<string, any>): void;
		registerVirtualModel<TState = unknown>(config: {
			provider: string;
			id: string;
			name: string;
			thinkingLevels: readonly ThinkingLevel[];
			contextWindow: number;
			maxTokens: number;
			route(request: ModelRouteRequest<TState>, ctx: ExtensionContext): ModelRoute<TState>;
		}): void;
		getFlag(name: string): any;
		getActiveTools(): string[];
		setActiveTools(tools: string[]): void;
		getThinkingLevel(): ThinkingLevel;
		getSessionName(): string | undefined;
		appendEntry(customType: string, data?: any): void;
		appendUsage(entry: Record<string, any>): void;
		sendMessage(message: Record<string, any>, options?: Record<string, any>): void;
		sendUserMessage(text: string, options?: Record<string, any>): void;
		exec(
			command: string,
			args?: string[],
			options?: { cwd?: string; timeout?: number; signal?: AbortSignal },
		): Promise<{ code: number; stdout: string; stderr: string }>;
	}
}
