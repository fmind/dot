/**
 * Official Google Search grounding tool for Pi via Vertex AI ADC (or GEMINI_API_KEY).
 *
 * Uses documented Vertex AI (`aiplatform.googleapis.com`) or Gemini Developer API
 * (`generativelanguage.googleapis.com`) endpoints only, with zero third-party deps.
 */

import * as fs from "node:fs";
import * as os from "node:os";
import * as path from "node:path";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Text } from "@earendil-works/pi-tui";
import { Type } from "typebox";
import { fetchPinnedHttps, htmlToReadableText, type PinnedResponse, resolvePublicHttpsTarget } from "./fetch.ts";

const DEFAULT_MODEL = "gemini-3.8-flash";
const TOKEN_TTL_MS = 45 * 60 * 1000;
const REQUEST_TIMEOUT_MS = 30_000;
const MAX_FETCH_BYTES = 512 * 1024;
const MAX_FETCH_CHARS = 24_000;
const MAX_REDIRECTS = 5;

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

export function readAdcQuotaProject(adcPath?: string): string | undefined {
	const resolved =
		adcPath ||
		process.env.GOOGLE_APPLICATION_CREDENTIALS ||
		path.join(os.homedir(), ".config", "gcloud", "application_default_credentials.json");
	try {
		const parsed = JSON.parse(fs.readFileSync(resolved, "utf8")) as { quota_project_id?: unknown };
		if (typeof parsed.quota_project_id === "string" && parsed.quota_project_id.trim()) {
			return parsed.quota_project_id.trim();
		}
	} catch {
		/* ADC file absent or unreadable */
	}
	return undefined;
}

export default function (pi: ExtensionAPI) {
	let cachedToken: { value: string; expiresAt: number } | undefined;
	let cachedProject: { value: string | undefined; expiresAt: number } | undefined;

	// Tool execute results cannot set runtime error state directly, so patch it through the result hook.
	pi.on("tool_result", (event) => {
		if (event.toolName !== "web_search" && event.toolName !== "web_fetch") return;
		const details = event.details as { isError?: boolean } | undefined;
		if (details?.isError) return { isError: true };
	});

	async function resolveAdcProject(signal?: AbortSignal): Promise<string | undefined> {
		const envProject =
			process.env.GOOGLE_CLOUD_PROJECT || process.env.GCLOUD_PROJECT || process.env.ANTIGRAVITY_CLOUD_PROJECT;
		if (envProject?.trim()) return envProject.trim();
		const adcProject = readAdcQuotaProject();
		if (adcProject) return adcProject;
		if (cachedProject && performance.now() < cachedProject.expiresAt) {
			return cachedProject.value;
		}
		try {
			const res = await pi.exec("gcloud", ["config", "get-value", "project"], { signal, timeout: 5_000 });
			if (res.code !== 0) return undefined;
			const val = res.stdout.trim();
			const project = val && val !== "(unset)" ? val : undefined;
			cachedProject = { value: project, expiresAt: performance.now() + TOKEN_TTL_MS };
			return project;
		} catch {
			return undefined;
		}
	}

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
			const project = await resolveAdcProject(signal);
			const location = process.env.GOOGLE_CLOUD_LOCATION || "global";
			const model = process.env.PI_WEB_SEARCH_MODEL || DEFAULT_MODEL;
			const apiKey = process.env.GEMINI_API_KEY;

			let url: string;
			const headers: Record<string, string> = { "Content-Type": "application/json" };

			if (project) {
				const token = await getAdcToken(signal);
				url = resolveVertexEndpoint(project, location, model);
				headers.Authorization = `Bearer ${token}`;
				const quotaProject = process.env.GOOGLE_CLOUD_QUOTA_PROJECT || readAdcQuotaProject();
				if (quotaProject) {
					headers["x-goog-user-project"] = quotaProject;
				}
			} else if (apiKey) {
				url = `https://generativelanguage.googleapis.com/v1beta/models/${encodeURIComponent(model)}:generateContent`;
				headers["x-goog-api-key"] = apiKey;
			} else {
				return {
					content: [
						{
							type: "text",
							text: "web_search requires Google ADC with a configured GCP project (`gcloud auth application-default login` + `gcloud config set project` or `GOOGLE_CLOUD_PROJECT`).",
						},
					],
					details: { error: "missing_credentials", isError: true },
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
					details: { status: response.status, isError: true },
				};
			}
			if (!payload) {
				return {
					content: [{ type: "text", text: `web_search failed: invalid JSON response (HTTP ${response.status})` }],
					details: { status: response.status, isError: true },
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
					details: { error: "invalid_url", isError: true },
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
						details: { error: hop > 0 ? "blocked_redirect" : "blocked_url", isError: true },
					};
				}
				response = await fetchPinnedHttps(currentUrl, validated.target, combinedSignal, MAX_FETCH_BYTES);
				if (response.status >= 300 && response.status < 400 && response.location) {
					if (hop === MAX_REDIRECTS) {
						return {
							content: [{ type: "text", text: `web_fetch exceeded ${MAX_REDIRECTS} redirects.` }],
							details: { error: "too_many_redirects", isError: true },
						};
					}
					try {
						currentUrl = new URL(response.location, currentUrl);
					} catch {
						return {
							content: [{ type: "text", text: "web_fetch received an invalid redirect URL." }],
							details: { error: "blocked_redirect", isError: true },
						};
					}
					continue;
				}
				break;
			}
			if (!response) {
				return {
					content: [{ type: "text", text: "web_fetch failed: no response received." }],
					details: { error: "no_response", isError: true },
				};
			}
			const finalUrl = currentUrl;
			if (response.status < 200 || response.status >= 300) {
				return {
					content: [{ type: "text", text: `web_fetch failed: HTTP ${response.status} for ${finalUrl.toString()}` }],
					details: { status: response.status, isError: true },
				};
			}

			const raw = response.body;
			const contentType = response.contentType;
			const cleaned = contentType.includes("html") ? htmlToReadableText(raw) : raw.trim();
			const requestedMax = Number.isFinite(params.maxChars) ? (params.maxChars as number) : 16_000;
			const cap = Math.max(1000, Math.min(MAX_FETCH_CHARS, Math.round(requestedMax)));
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
