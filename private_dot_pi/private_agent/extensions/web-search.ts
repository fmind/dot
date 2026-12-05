/**
 * Official Google Search grounding tool for Pi via Vertex AI ADC (or GEMINI_API_KEY).
 *
 * Uses documented Vertex AI (`aiplatform.googleapis.com`) or Gemini Developer API
 * (`generativelanguage.googleapis.com`) endpoints only, with zero third-party deps.
 */

import { lookup } from "node:dns/promises";
import * as https from "node:https";
import { isIP } from "node:net";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Text } from "@earendil-works/pi-tui";
import { Type } from "typebox";

const DEFAULT_MODEL = "gemini-3.8-flash";
const TOKEN_TTL_MS = 45 * 60 * 1000;
const REQUEST_TIMEOUT_MS = 30_000;
const MAX_FETCH_BYTES = 512 * 1024;
const MAX_FETCH_CHARS = 24_000;
const MAX_REDIRECTS = 5;

function isPrivateIPv4(ipv4: string): boolean {
	const parts = ipv4.split(".").map(Number);
	if (parts.length !== 4 || parts.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) {
		return true;
	}
	const [a, b, c] = parts;
	return (
		a === 0 ||
		a === 10 ||
		a === 127 ||
		(a === 100 && b >= 64 && b <= 127) ||
		(a === 169 && b === 254) ||
		(a === 172 && b >= 16 && b <= 31) ||
		(a === 192 && b === 0 && (c === 0 || c === 2)) ||
		(a === 192 && b === 88 && c === 99) ||
		(a === 192 && b === 168) ||
		(a === 198 && (b === 18 || b === 19)) ||
		(a === 198 && b === 51 && c === 100) ||
		(a === 203 && b === 0 && c === 113) ||
		a >= 224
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

function parseIPv6Hextets(host: string): number[] | null {
	let normalized = host;
	const lastColon = normalized.lastIndexOf(":");
	const tail = normalized.slice(lastColon + 1);
	if (tail.includes(".")) {
		const octets = tail.split(".").map(Number);
		if (octets.length !== 4 || octets.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) {
			return null;
		}
		const hi = ((octets[0]! << 8) | octets[1]!).toString(16);
		const lo = ((octets[2]! << 8) | octets[3]!).toString(16);
		normalized = `${normalized.slice(0, lastColon + 1)}${hi}:${lo}`;
	}
	const halves = normalized.split("::");
	if (halves.length > 2) return null;
	const left = halves[0] ? halves[0].split(":") : [];
	const right = halves.length === 2 && halves[1] ? halves[1].split(":") : [];
	const missing = halves.length === 2 ? 8 - (left.length + right.length) : 0;
	if (missing < 0 || (halves.length === 1 && left.length !== 8)) return null;
	const groups = [...left, ...Array<string>(missing).fill("0"), ...right];
	if (groups.length !== 8) return null;
	const hextets = groups.map((g) => Number.parseInt(g, 16));
	if (hextets.some((n) => !Number.isInteger(n) || n < 0 || n > 0xffff)) return null;
	return hextets;
}

function isPrivateHost(hostname: string): boolean {
	const host = hostname
		.toLowerCase()
		.replace(/^\[|\]$/g, "")
		.replace(/%.*$/, "")
		.replace(/\.+$/, "");
	if (
		!host ||
		host === "localhost" ||
		host.endsWith(".localhost") ||
		host.endsWith(".local") ||
		host.endsWith(".internal")
	) {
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
		const hextets = parseIPv6Hextets(host);
		if (!hextets) return true;
		const [h0, h1] = hextets as [number, number];
		return (
			h0 === 0 ||
			(h0 === 0x0064 && h1 === 0xff9b) ||
			h0 === 0x0100 ||
			(h0 === 0x2001 && ((h1 & 0xfe00) === 0 || h1 === 0x0db8)) ||
			h0 === 0x2002 ||
			(h0 === 0x3fff && (h1 & 0xf000) === 0) ||
			h0 === 0x5f00 ||
			(h0 & 0xfe00) === 0xfc00 ||
			(h0 & 0xff80) === 0xfe80 ||
			(h0 & 0xff00) === 0xff00
		);
	}
	if (!host.includes(".")) {
		return true;
	}
	return false;
}

const HTML_ENTITIES: Record<string, string> = {
	"&nbsp;": " ",
	"&amp;": "&",
	"&lt;": "<",
	"&gt;": ">",
	"&quot;": '"',
	"&#39;": "'",
};

const SKIP_HTML_TAGS = new Set(["script", "style", "noscript"]);
const BLOCK_HTML_TAGS = new Set([
	"p",
	"div",
	"li",
	"tr",
	"h1",
	"h2",
	"h3",
	"h4",
	"h5",
	"h6",
	"section",
	"article",
	"blockquote",
	"pre",
]);

function htmlToReadableText(html: string): string {
	const out: string[] = [];
	let i = 0;
	let skipTag: string | null = null;
	while (i < html.length) {
		if (html[i] !== "<") {
			const nextLt = html.indexOf("<", i);
			const end = nextLt === -1 ? html.length : nextLt;
			if (!skipTag) out.push(html.slice(i, end));
			i = end;
			continue;
		}
		const closeGt = html.indexOf(">", i + 1);
		if (closeGt === -1) break;
		const tagBody = html.slice(i + 1, closeGt).trim();
		const isClose = tagBody.startsWith("/");
		const rawName = (isClose ? tagBody.slice(1) : tagBody).trimStart();
		const nameEnd = rawName.search(/[\s/]/);
		const tagName = (nameEnd === -1 ? rawName : rawName.slice(0, nameEnd)).toLowerCase();
		if (skipTag) {
			if (isClose && tagName === skipTag) {
				skipTag = null;
				out.push(" ");
			}
		} else if (!isClose && SKIP_HTML_TAGS.has(tagName)) {
			skipTag = tagName;
		} else if (tagName === "br" || (isClose && BLOCK_HTML_TAGS.has(tagName))) {
			out.push("\n");
		} else {
			out.push(" ");
		}
		i = closeGt + 1;
	}
	return out
		.join("")
		.replace(/&(?:nbsp|amp|lt|gt|quot|#39);/g, (entity) => HTML_ENTITIES[entity] ?? entity)
		.replace(/[ \t]*\n[ \t]*/g, "\n")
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
	usageMetadata?: {
		promptTokenCount?: number;
		candidatesTokenCount?: number;
		cachedContentTokenCount?: number;
		totalTokenCount?: number;
	};
	error?: { message?: string };
}

interface ValidatedTarget {
	address: string;
	family: 4 | 6;
}

async function resolvePublicHttpsTarget(url: URL): Promise<{ target?: ValidatedTarget; error?: string }> {
	if (url.protocol !== "https:") return { error: "web_fetch only allows public https:// URLs." };
	if (url.port && url.port !== "443") return { error: "web_fetch only allows HTTPS port 443." };
	if (url.username || url.password) return { error: "web_fetch rejects URLs containing credentials." };
	if (isPrivateHost(url.hostname)) return { error: "web_fetch only allows public https:// URLs." };
	const host = url.hostname.replace(/^\[|\]$/g, "");
	const directFamily = isIP(host);
	if (directFamily === 4 || directFamily === 6) {
		return { target: { address: host, family: directFamily } };
	}
	try {
		const resolved = await lookup(host, { all: true, verbatim: true });
		if (resolved.length === 0) {
			return { error: `web_fetch failed to resolve host: ${host}` };
		}
		for (const entry of resolved) {
			const addrFamily = isIP(entry.address);
			if (addrFamily === 0 || isPrivateHost(entry.address)) {
				return { error: "web_fetch blocked host resolving to a private or reserved IP address." };
			}
		}
		const first = resolved[0]!;
		const family = first.family === 6 ? 6 : 4;
		return { target: { address: first.address, family } };
	} catch {
		return { error: `web_fetch failed to resolve host: ${host}` };
	}
}

interface PinnedResponse {
	status: number;
	location?: string;
	contentType: string;
	body: string;
}

function fetchPinnedHttps(
	url: URL,
	target: ValidatedTarget,
	signal: AbortSignal,
	maxBytes: number,
): Promise<PinnedResponse> {
	return new Promise((resolve, reject) => {
		const hostname = url.hostname.replace(/^\[|\]$/g, "");
		const req = https.request(
			{
				protocol: "https:",
				hostname,
				port: url.port || 443,
				path: `${url.pathname}${url.search}`,
				method: "GET",
				servername: isIP(hostname) ? undefined : hostname,
				headers: {
					Accept: "text/markdown, text/plain, text/html;q=0.9, application/json;q=0.8",
					"User-Agent": "pi-web-fetch/1.0",
				},
				signal,
				// Pin connection strictly to the pre-validated IP to prevent DNS rebinding TOCTOU.
				lookup: (_host, opts, cb) => {
					if (typeof opts === "object" && opts !== null && "all" in opts && opts.all) {
						cb(null, [{ address: target.address, family: target.family }]);
					} else {
						cb(null, target.address, target.family);
					}
				},
			},
			(res) => {
				const status = res.statusCode ?? 0;
				const location = typeof res.headers.location === "string" ? res.headers.location : undefined;
				const contentType = typeof res.headers["content-type"] === "string" ? res.headers["content-type"] : "";
				if (status >= 300 && status < 400 && location) {
					res.resume();
					resolve({ status, location, contentType, body: "" });
					return;
				}
				const chunks: Buffer[] = [];
				let total = 0;
				let settled = false;
				const finish = () => {
					if (settled) return;
					settled = true;
					resolve({ status, location, contentType, body: Buffer.concat(chunks, total).toString("utf-8") });
				};
				res.on("data", (chunk: Buffer) => {
					if (settled) return;
					const remaining = maxBytes - total;
					if (chunk.byteLength >= remaining) {
						if (remaining > 0) {
							chunks.push(chunk.subarray(0, remaining));
							total += remaining;
						}
						res.destroy();
						finish();
						return;
					}
					chunks.push(chunk);
					total += chunk.byteLength;
				});
				res.on("end", finish);
				res.on("close", () => {
					if (settled) return;
					if (res.complete) {
						finish();
					} else {
						settled = true;
						reject(new Error("web_fetch connection closed before response completed"));
					}
				});
				res.on("error", (err) => {
					if (!settled) {
						settled = true;
						reject(err);
					}
				});
			},
		);
		req.on("error", reject);
		req.end();
	});
}

export default function (pi: ExtensionAPI) {
	let cachedToken: { value: string; expiresAt: number } | undefined;

	async function getAdcToken(signal?: AbortSignal): Promise<string> {
		if (cachedToken && performance.now() < cachedToken.expiresAt) {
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
		cachedToken = { value: token, expiresAt: performance.now() + TOKEN_TTL_MS };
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

			const rawBody = await response.text();
			let payload: GenerateContentResponse | undefined;
			try {
				payload = rawBody ? (JSON.parse(rawBody) as GenerateContentResponse) : undefined;
			} catch {
				payload = undefined;
			}
			if (!response.ok) {
				if (response.status === 401) cachedToken = undefined;
				const fallback = rawBody.trim().slice(0, 200);
				const msg = payload?.error?.message || fallback || `HTTP ${response.status}`;
				return {
					content: [{ type: "text", text: `web_search failed (${response.status}): ${msg}` }],
					details: { status: response.status },
					isError: true,
				};
			}
			if (!payload) {
				return {
					content: [{ type: "text", text: `web_search failed: invalid JSON response (HTTP ${response.status})` }],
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

			const usage = payload.usageMetadata;
			if (usage) {
				const input = usage.promptTokenCount ?? 0;
				const output = usage.candidatesTokenCount ?? 0;
				const cacheRead = usage.cachedContentTokenCount ?? 0;
				const totalTokens = usage.totalTokenCount ?? input + output;
				if (totalTokens > 0) {
					pi.appendUsage({
						kind: "web_search",
						provider: project ? "google-vertex" : "google",
						model,
						usage: {
							input,
							output,
							cacheRead,
							cacheWrite: 0,
							totalTokens,
							cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
						},
						note: params.query.slice(0, 80),
					});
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
			let currentUrl: URL;
			try {
				currentUrl = new URL(params.url);
			} catch {
				return {
					content: [{ type: "text", text: `Invalid URL: ${params.url}` }],
					details: { error: "invalid_url" },
					isError: true,
				};
			}

			const timeoutSignal = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
			const combinedSignal = signal ? AbortSignal.any([signal, timeoutSignal]) : timeoutSignal;
			let response: PinnedResponse | undefined;
			for (let hop = 0; hop <= MAX_REDIRECTS; hop++) {
				const validated = await resolvePublicHttpsTarget(currentUrl);
				if (validated.error || !validated.target) {
					const reason = validated.error ?? "web_fetch only allows public https:// URLs.";
					return {
						content: [{ type: "text", text: hop > 0 ? `Blocked redirect: ${reason}` : reason }],
						details: { error: hop > 0 ? "blocked_redirect" : "blocked_url" },
						isError: true,
					};
				}
				response = await fetchPinnedHttps(currentUrl, validated.target, combinedSignal, MAX_FETCH_BYTES);
				if (response.status >= 300 && response.status < 400 && response.location) {
					if (hop === MAX_REDIRECTS) {
						return {
							content: [{ type: "text", text: `web_fetch exceeded ${MAX_REDIRECTS} redirects.` }],
							details: { error: "too_many_redirects" },
							isError: true,
						};
					}
					try {
						currentUrl = new URL(response.location, currentUrl);
					} catch {
						return {
							content: [{ type: "text", text: "web_fetch received an invalid redirect URL." }],
							details: { error: "blocked_redirect" },
							isError: true,
						};
					}
					continue;
				}
				break;
			}
			if (!response) {
				return {
					content: [{ type: "text", text: "web_fetch failed: no response received." }],
					details: { error: "no_response" },
					isError: true,
				};
			}
			const finalUrl = currentUrl;
			if (response.status < 200 || response.status >= 300) {
				return {
					content: [{ type: "text", text: `web_fetch failed: HTTP ${response.status} for ${finalUrl.toString()}` }],
					details: { status: response.status },
					isError: true,
				};
			}

			const raw = response.body;
			const contentType = response.contentType;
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
