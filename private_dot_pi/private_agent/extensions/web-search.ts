/**
 * Official Google Search grounding tool for Pi via Vertex AI ADC (or GEMINI_API_KEY).
 *
 * Uses documented Vertex AI (`aiplatform.googleapis.com`) or Gemini Developer API
 * (`generativelanguage.googleapis.com`) endpoints only, with zero third-party deps.
 */

import { isIP } from "node:net";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Text } from "@earendil-works/pi-tui";
import { Type } from "typebox";

const DEFAULT_MODEL = "gemini-2.5-flash";
const TOKEN_TTL_MS = 45 * 60 * 1000;
const REQUEST_TIMEOUT_MS = 30_000;
const MAX_FETCH_BYTES = 512 * 1024;
const MAX_FETCH_CHARS = 24_000;

function isPrivateIPv4(ipv4: string): boolean {
	const parts = ipv4.split(".").map(Number);
	if (parts.length !== 4 || parts.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) {
		return false;
	}
	const [a, b] = parts;
	return (
		a === 0 ||
		a === 10 ||
		a === 127 ||
		(a === 100 && b >= 64 && b <= 127) ||
		(a === 169 && b === 254) ||
		(a === 172 && b >= 16 && b <= 31) ||
		(a === 192 && b === 168)
	);
}

function unwrapMappedIPv4(host: string): string | null {
	const mappedDotted = host.match(/^(?:::|(?:0{1,4}:){5})ffff:(?:0{1,4}:)?(\d+\.\d+\.\d+\.\d+)$/);
	if (mappedDotted?.[1]) {
		return mappedDotted[1];
	}
	const mappedHex = host.match(/^(?:::|(?:0{1,4}:){5})ffff:(?:0{1,4}:)?([0-9a-f]{1,4}):([0-9a-f]{1,4})$/);
	if (mappedHex) {
		const hi = Number.parseInt(mappedHex[1], 16);
		const lo = Number.parseInt(mappedHex[2], 16);
		return `${(hi >> 8) & 0xff}.${hi & 0xff}.${(lo >> 8) & 0xff}.${lo & 0xff}`;
	}
	const compatDotted = host.match(/^(?:::|(?:0{1,4}:){6})(\d+\.\d+\.\d+\.\d+)$/);
	if (compatDotted?.[1]) {
		return compatDotted[1];
	}
	const compatHex = host.match(/^(?:::|(?:0{1,4}:){6})([0-9a-f]{1,4}):([0-9a-f]{1,4})$/);
	if (compatHex) {
		const hi = Number.parseInt(compatHex[1], 16);
		const lo = Number.parseInt(compatHex[2], 16);
		return `${(hi >> 8) & 0xff}.${hi & 0xff}.${(lo >> 8) & 0xff}.${lo & 0xff}`;
	}
	return null;
}

function isPrivateHost(hostname: string): boolean {
	const host = hostname.toLowerCase().replace(/^\[|\]$/g, "").replace(/\.+$/, "");
	if (host === "localhost" || host.endsWith(".localhost") || host.endsWith(".local") || host.endsWith(".internal")) {
		return true;
	}
	const family = isIP(host);
	if (family === 4) {
		return isPrivateIPv4(host);
	}
	if (family === 6) {
		const mapped = unwrapMappedIPv4(host);
		if (mapped !== null) {
			return isPrivateIPv4(mapped);
		}
		return (
			host === "::1" ||
			host === "::" ||
			/^f[cd][0-9a-f]{2}:/.test(host) ||
			/^fe[89ab][0-9a-f]:/.test(host)
		);
	}
	return false;
}

function htmlToReadableText(html: string): string {
	return html
		.replace(/<script[\s\S]*?<\/script>/gi, " ")
		.replace(/<style[\s\S]*?<\/style>/gi, " ")
		.replace(/<noscript[\s\S]*?<\/noscript>/gi, " ")
		.replace(/<\/(p|div|li|tr|h[1-6]|section|article|blockquote|pre)>/gi, "\n")
		.replace(/<br\s*\/?>/gi, "\n")
		.replace(/<[^>]+>/g, " ")
		.replace(/&nbsp;/g, " ")
		.replace(/&amp;/g, "&")
		.replace(/&lt;/g, "<")
		.replace(/&gt;/g, ">")
		.replace(/&quot;/g, '"')
		.replace(/&#39;/g, "'")
		.replace(/[ \t]+\n/g, "\n")
		.replace(/\n{3,}/g, "\n\n")
		.replace(/[ \t]{2,}/g, " ")
		.trim();
}

interface GroundingChunk {
	web?: { uri?: string; title?: string };
}

interface GenerateContentResponse {
	candidates?: Array<{
		content?: { parts?: Array<{ text?: string }> };
		groundingMetadata?: {
			webSearchQueries?: string[];
			groundingChunks?: GroundingChunk[];
		};
	}>;
	error?: { message?: string };
}

export default function (pi: ExtensionAPI) {
	let cachedToken: { value: string; expiresAt: number } | undefined;

	async function getAdcToken(signal?: AbortSignal): Promise<string> {
		if (cachedToken && Date.now() < cachedToken.expiresAt) {
			return cachedToken.value;
		}
		const res = await pi.exec("gcloud", ["auth", "application-default", "print-access-token"], {
			signal,
			timeout: 10_000,
		});
		const token = res.stdout.trim();
		if (res.code !== 0 || !token) {
			throw new Error(res.stderr.trim() || "Failed to obtain Google ADC token via gcloud");
		}
		cachedToken = { value: token, expiresAt: Date.now() + TOKEN_TTL_MS };
		return token;
	}

	function resolveVertexEndpoint(project: string, location: string, model: string): string {
		const host =
			location === "global"
				? "https://aiplatform.googleapis.com"
				: `https://${encodeURIComponent(location)}-aiplatform.googleapis.com`;
		return `${host}/v1/projects/${encodeURIComponent(project)}/locations/${encodeURIComponent(location)}/publishers/google/models/${encodeURIComponent(model)}:generateContent`;
	}

	pi.registerTool({
		name: "web_search",
		label: "Web Search",
		description:
			"Search the live web using Google Search grounding via Vertex AI (ADC) or Gemini API and return a concise answer with source URLs.",
		promptSnippet: "Search the live web for up-to-date docs, releases, or facts with citations",
		parameters: Type.Object({
			query: Type.String({ description: "Search query or focused question" }),
			domain: Type.Optional(Type.String({ description: "Optional domain to prioritize (e.g., docs.python.org)" })),
		}),
		async execute(_toolCallId, params, signal, _onUpdate, _ctx) {
			const prompt = params.domain
				? `Answer concisely with citations, prioritizing site:${params.domain}: ${params.query}`
				: `Answer concisely with citations: ${params.query}`;
			const project = process.env.GOOGLE_CLOUD_PROJECT || process.env.GCLOUD_PROJECT;
			const location = process.env.GOOGLE_CLOUD_LOCATION || "global";
			const model = process.env.PI_WEB_SEARCH_MODEL || DEFAULT_MODEL;
			const apiKey = process.env.GEMINI_API_KEY;

			let url: string;
			const headers: Record<string, string> = { "Content-Type": "application/json" };

			if (project) {
				const token = await getAdcToken(signal);
				url = resolveVertexEndpoint(project, location, model);
				headers.Authorization = `Bearer ${token}`;
				if (process.env.GOOGLE_CLOUD_QUOTA_PROJECT) {
					headers["x-goog-user-project"] = process.env.GOOGLE_CLOUD_QUOTA_PROJECT;
				}
			} else if (apiKey) {
				url = `https://generativelanguage.googleapis.com/v1beta/models/${encodeURIComponent(model)}:generateContent`;
				headers["x-goog-api-key"] = apiKey;
			} else {
				return {
					content: [
						{
							type: "text",
							text: "web_search requires GOOGLE_CLOUD_PROJECT (with gcloud ADC) or GEMINI_API_KEY.",
						},
					],
					details: { error: "missing_credentials" },
					isError: true,
				};
			}

			const timeoutSignal = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
			const combinedSignal = signal ? AbortSignal.any([signal, timeoutSignal]) : timeoutSignal;

			const response = await fetch(url, {
				method: "POST",
				headers,
				signal: combinedSignal,
				body: JSON.stringify({
					contents: [{ role: "user", parts: [{ text: prompt }] }],
					tools: [{ googleSearch: {} }],
				}),
			});

			const payload = (await response.json()) as GenerateContentResponse;
			if (!response.ok) {
				if (response.status === 401) cachedToken = undefined;
				const msg = payload.error?.message || `HTTP ${response.status}`;
				return {
					content: [{ type: "text", text: `web_search failed (${response.status}): ${msg}` }],
					details: { status: response.status },
					isError: true,
				};
			}

			const candidate = payload.candidates?.[0];
			const answer =
				candidate?.content?.parts
					?.map((part) => part.text ?? "")
					.filter(Boolean)
					.join("\n")
					.trim() || "(no grounded answer returned)";

			const sources: Array<{ title: string; uri: string }> = [];
			const seen = new Set<string>();
			for (const chunk of candidate?.groundingMetadata?.groundingChunks ?? []) {
				const uri = chunk.web?.uri;
				if (!uri || seen.has(uri)) continue;
				seen.add(uri);
				sources.push({ title: chunk.web?.title || uri, uri });
			}

			const queries = candidate?.groundingMetadata?.webSearchQueries ?? [];
			const lines = [answer];
			if (sources.length > 0) {
				lines.push("", "Sources:");
				for (const src of sources.slice(0, 10)) {
					lines.push(`- [${src.title}](${src.uri})`);
				}
			}

			return {
				content: [{ type: "text", text: lines.join("\n") }],
				details: {
					query: params.query,
					queries,
					sourceCount: sources.length,
					backend: project ? `vertex:${location}/${model}` : `gemini:${model}`,
				},
			};
		},
		renderCall(args, theme) {
			const q = args.domain ? `${args.query} (site:${args.domain})` : args.query;
			return new Text(theme.fg("toolTitle", theme.bold("web_search ")) + theme.fg("muted", q), 0, 0);
		},
		renderResult(result, { expanded }, theme) {
			const details = result.details as { sourceCount?: number; backend?: string } | undefined;
			const summary =
				details?.sourceCount !== undefined
					? theme.fg("muted", `${details.sourceCount} sources · ${details.backend ?? "google"}`)
					: theme.fg("error", "search failed");
			if (!expanded) return new Text(summary, 0, 0);
			const text = result.content[0]?.type === "text" ? result.content[0].text : "";
			return new Text(`${summary}\n${text}`, 0, 0);
		},
	});

	pi.registerTool({
		name: "web_fetch",
		label: "Web Fetch",
		description:
			"Fetch a public HTTPS web page, documentation article, or raw text/JSON URL and return clean readable text (bounded to 24k chars).",
		promptSnippet: "Fetch and read a public HTTPS web page or documentation URL",
		parameters: Type.Object({
			url: Type.String({ description: "Public https:// URL to fetch" }),
			maxChars: Type.Optional(Type.Number({ description: "Maximum characters to return (default 16000, max 24000)" })),
		}),
		async execute(_toolCallId, params, signal) {
			let parsed: URL;
			try {
				parsed = new URL(params.url);
			} catch {
				return {
					content: [{ type: "text", text: `Invalid URL: ${params.url}` }],
					details: { error: "invalid_url" },
					isError: true,
				};
			}
			if (parsed.protocol !== "https:" || isPrivateHost(parsed.hostname)) {
				return {
					content: [{ type: "text", text: "web_fetch only allows public https:// URLs." }],
					details: { error: "blocked_url" },
					isError: true,
				};
			}

			const timeoutSignal = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
			const combinedSignal = signal ? AbortSignal.any([signal, timeoutSignal]) : timeoutSignal;
			const response = await fetch(parsed.toString(), {
				headers: {
					Accept: "text/markdown, text/plain, text/html;q=0.9, application/json;q=0.8",
					"User-Agent": "pi-web-fetch/1.0",
				},
				redirect: "follow",
				signal: combinedSignal,
			});

			const finalUrl = new URL(response.url || parsed.toString());
			if (finalUrl.protocol !== "https:" || isPrivateHost(finalUrl.hostname)) {
				return {
					content: [{ type: "text", text: "Blocked redirect to non-public URL." }],
					details: { error: "blocked_redirect" },
					isError: true,
				};
			}
			if (!response.ok) {
				return {
					content: [{ type: "text", text: `web_fetch failed: HTTP ${response.status} for ${finalUrl.toString()}` }],
					details: { status: response.status },
					isError: true,
				};
			}

			const raw = (await response.text()).slice(0, MAX_FETCH_BYTES);
			const contentType = response.headers.get("content-type") || "";
			const cleaned = contentType.includes("html") ? htmlToReadableText(raw) : raw.trim();
			const cap = Math.max(1000, Math.min(MAX_FETCH_CHARS, Math.round(params.maxChars ?? 16_000)));
			const truncated = cleaned.length > cap;
			const body = truncated ? `${cleaned.slice(0, cap)}\n\n[truncated at ${cap} chars]` : cleaned;

			return {
				content: [{ type: "text", text: `URL: ${finalUrl.toString()}\n\n${body}` }],
				details: { url: finalUrl.toString(), chars: body.length, truncated, contentType },
			};
		},
		renderCall(args, theme) {
			return new Text(theme.fg("toolTitle", theme.bold("web_fetch ")) + theme.fg("muted", args.url), 0, 0);
		},
		renderResult(result, { expanded }, theme) {
			const details = result.details as { chars?: number; truncated?: boolean } | undefined;
			const summary =
				details?.chars !== undefined
					? theme.fg("muted", `${details.chars} chars${details.truncated ? " (truncated)" : ""}`)
					: theme.fg("error", "fetch failed");
			if (!expanded) return new Text(summary, 0, 0);
			const text = result.content[0]?.type === "text" ? result.content[0].text : "";
			return new Text(`${summary}\n${text}`, 0, 0);
		},
	});
}
