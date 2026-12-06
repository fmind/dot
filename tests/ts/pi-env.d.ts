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
	getuid?(): number;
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
	export function spawn(
		command: string,
		args?: readonly string[],
		options?: Record<string, unknown>,
	): ChildProcessWithoutNullStreams;
}

declare module "node:dns/promises" {
	export function lookup(
		hostname: string,
		options: { all: true; verbatim?: boolean },
	): Promise<Array<{ address: string; family: number }>>;
}

declare module "node:fs" {
	export interface Dirent {
		readonly name: string;
		isFile(): boolean;
		isDirectory(): boolean;
		isSymbolicLink(): boolean;
	}
	export interface Stats {
		readonly mode?: number;
		readonly uid?: number;
		readonly size?: number;
		isFile(): boolean;
		isDirectory(): boolean;
		isSymbolicLink(): boolean;
	}
	export const constants: {
		readonly O_RDONLY: number;
		readonly O_NOFOLLOW?: number;
		readonly O_DIRECTORY?: number;
	};
	export const promises: {
		mkdtemp(prefix: string): Promise<string>;
		writeFile(p: string, data: string | Uint8Array, options?: Record<string, unknown> | string): Promise<void>;
	};
	export function closeSync(fd: number): void;
	export function existsSync(p: string): boolean;
	export function fstatSync(fd: number): Stats;
	export function lstatSync(p: string): Stats;
	export function openSync(p: string, flags: number): number;
	export function readdirSync(p: string, options: { withFileTypes: true }): Dirent[];
	export function readFileSync(p: string, encoding: "utf8" | "utf-8"): string;
	export function readlinkSync(p: string): string;
	export function readSync(fd: number, buffer: Uint8Array, offset: number, length: number, position: number | null): number;
	export function realpathSync(p: string): string;
	export function rmSync(p: string, options?: { recursive?: boolean; force?: boolean }): void;
	export function statSync(p: string): Stats;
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
	export function userInfo(): { username: string };
}

declare module "node:path" {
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
}

declare module "typebox" {
	export const Type: {
		Object(props: Record<string, any>, opts?: Record<string, unknown>): any;
		Optional(schema: any): any;
		String(opts?: Record<string, unknown>): any;
		Number(opts?: Record<string, unknown>): any;
		Array(items: any, opts?: Record<string, unknown>): any;
	};
}

declare module "@earendil-works/pi-agent-core" {
	export type ThinkingLevel = "off" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";
	export interface AgentToolResult<T = any> {
		content: Array<{ type: string; text?: string; [key: string]: any }>;
		details?: T;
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
	}
	export function StringEnum<T extends readonly string[]>(values: T, opts?: Record<string, unknown>): any;
}

declare module "@earendil-works/pi-tui" {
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
}

declare module "@earendil-works/pi-coding-agent" {
	import type { AgentToolResult, ThinkingLevel } from "@earendil-works/pi-agent-core";
	import type { Model } from "@earendil-works/pi-ai";
	export const CONFIG_DIR_NAME: string;
	export const DEFAULT_MAX_BYTES: number;
	export const DEFAULT_MAX_LINES: number;
	export type JsonAgentSessionEvent = Record<string, any>;
	export function getAgentDir(): string;
	export function parseFrontmatter<T = Record<string, any>>(content: string): { frontmatter: T; body: string };
	export function formatReadLineRange(offset?: unknown, limit?: unknown): string;
	export function getMarkdownTheme(): any;
	export function truncateHead(
		text: string,
		opts?: Record<string, any>,
	): { content: string; truncated: boolean; totalBytes: number; outputBytes: number };
	export function withFileMutationQueue<T>(filePath: string, fn: () => Promise<T>): Promise<T>;
	export interface ExtensionTheme {
		fg(color: string, text: string): string;
		bg(color: string, text: string): string;
		bold(text: string): string;
		italic(text: string): string;
	}
	export interface ExtensionContext {
		readonly cwd: string;
		readonly hasUI: boolean;
		readonly model?: Model<any>;
		readonly thinkingLevel?: ThinkingLevel;
		isProjectTrusted(): boolean;
		ui: {
			confirm(title: string, message: string): Promise<boolean>;
			notify(message: string, level?: "info" | "warning" | "error"): void;
			theme: ExtensionTheme;
		};
	}
	export interface ToolDefinition {
		name: string;
		label?: string;
		description: string;
		promptSnippet?: string;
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
	export interface ExtensionAPI {
		on(event: string, handler: (event: any, ctx: ExtensionContext) => any): void;
		registerTool(tool: ToolDefinition): void;
		appendUsage(entry: Record<string, any>): void;
		exec(
			command: string,
			args?: string[],
			options?: { cwd?: string; timeout?: number; signal?: AbortSignal },
		): Promise<{ code: number; stdout: string; stderr: string }>;
	}
}
