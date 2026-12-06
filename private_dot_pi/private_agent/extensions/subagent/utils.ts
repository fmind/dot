/**
 * Pure concurrency and output-cap helpers for Pi's `subagent` extension.
 */

export const MAX_PARALLEL_TASKS = 8;
const MAX_CONCURRENCY = 4;
const LOCAL_PROVIDERS = new Set(["llama.cpp", "vllm-mlx", "ollama", "lmstudio"]);
const PER_TASK_OUTPUT_CAP = 50 * 1024;

export function resolveParallelConcurrency(
	provider: string | undefined,
	envValue = process.env.PI_SUBAGENT_CONCURRENCY,
): number {
	const parsed = envValue ? Number.parseInt(envValue, 10) : Number.NaN;
	if (Number.isInteger(parsed) && parsed >= 1) {
		return Math.min(MAX_CONCURRENCY, parsed);
	}
	if (provider && LOCAL_PROVIDERS.has(provider.toLowerCase())) {
		return 1;
	}
	return MAX_CONCURRENCY;
}

export function truncateParallelOutput(output: string): string {
	const byteLength = Buffer.byteLength(output, "utf8");
	if (byteLength <= PER_TASK_OUTPUT_CAP) return output;
	let lo = 0;
	let hi = Math.min(output.length, PER_TASK_OUTPUT_CAP);
	while (lo < hi) {
		const mid = (lo + hi + 1) >> 1;
		if (Buffer.byteLength(output.slice(0, mid), "utf8") <= PER_TASK_OUTPUT_CAP) {
			lo = mid;
		} else {
			hi = mid - 1;
		}
	}
	if (lo > 0) {
		const lastCode = output.charCodeAt(lo - 1);
		if (lastCode >= 0xd800 && lastCode <= 0xdbff) {
			lo -= 1;
		}
	}
	const truncated = output.slice(0, lo);
	const omitted = byteLength - Buffer.byteLength(truncated, "utf8");
	return `${truncated}\n\n[Output truncated: ${omitted} bytes omitted. Full output preserved in tool details.]`;
}

export async function mapWithConcurrencyLimit<TIn, TOut>(
	items: TIn[],
	concurrency: number,
	fn: (item: TIn, index: number) => Promise<TOut>,
): Promise<TOut[]> {
	if (items.length === 0) return [];
	const limit = Math.max(1, Math.min(concurrency, items.length));
	const results: TOut[] = new Array(items.length);
	let nextIndex = 0;
	const workers = new Array(limit).fill(null).map(async () => {
		while (true) {
			const current = nextIndex++;
			if (current >= items.length) return;
			results[current] = await fn(items[current], current);
		}
	});
	await Promise.all(workers);
	return results;
}
