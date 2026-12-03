/**
 * Official Google Search grounding tool for Pi via Vertex AI ADC (or GEMINI_API_KEY).
 *
 * Uses documented Vertex AI (`aiplatform.googleapis.com`) or Gemini Developer API
 * (`generativelanguage.googleapis.com`) endpoints only, with zero third-party deps.
 */

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { Text } from "@earendil-works/pi-tui";
import { Type } from "typebox";

const DEFAULT_MODEL = "gemini-2.5-flash";
const TOKEN_TTL_MS = 45 * 60 * 1000;
const REQUEST_TIMEOUT_MS = 30_000;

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
}
