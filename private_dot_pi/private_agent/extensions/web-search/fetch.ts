/**
 * Pure SSRF-guarded HTTPS fetch and HTML readability helpers for the Pi web-search extension.
 */

import { lookup } from "node:dns/promises";
import * as https from "node:https";
import { isIP } from "node:net";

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

export function isPrivateHost(hostname: string): boolean {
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

export function htmlToReadableText(html: string): string {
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

export interface ValidatedTarget {
	address: string;
	family: 4 | 6;
}

export async function resolvePublicHttpsTarget(
	url: URL,
	lookupFn: typeof lookup = lookup,
): Promise<{ target?: ValidatedTarget; error?: string }> {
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
		const resolved = (await lookupFn(host, { all: true, verbatim: true })) as Array<{
			address: string;
			family: number;
		}>;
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

export interface PinnedResponse {
	status: number;
	location?: string;
	contentType: string;
	body: string;
}

export function fetchPinnedHttps(
	url: URL,
	target: ValidatedTarget,
	signal: AbortSignal,
	maxBytes: number,
	requestFn: typeof https.request = https.request,
): Promise<PinnedResponse> {
	return new Promise((resolve, reject) => {
		const hostname = url.hostname.replace(/^\[|\]$/g, "");
		let settled = false;
		const fail = (err: Error) => {
			if (settled) return;
			settled = true;
			reject(err);
		};
		const req = requestFn(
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
					if (!settled) {
						settled = true;
						resolve({ status, location, contentType, body: "" });
					}
					return;
				}
				const chunks: Buffer[] = [];
				let total = 0;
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
						finish();
						res.destroy();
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
						fail(new Error("web_fetch connection closed before response completed"));
					}
				});
				res.on("error", fail);
			},
		);
		req.on("error", fail);
		req.end();
	});
}
