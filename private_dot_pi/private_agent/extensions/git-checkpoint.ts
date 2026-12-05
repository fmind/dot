/**
 * Git Checkpoint Extension for Pi.
 *
 * Snapshots tracked git state before each agent run (handling clean, dirty, and turn-1 repos)
 * so `/fork` can safely restore code state. Pins snapshots under a temporary session ref to
 * prevent `git gc` pruning, saves a pre-restore backup before resetting, and refuses destructive
 * resets if HEAD moved since the checkpoint.
 */

import type { ExtensionAPI, ExtensionContext } from "@earendil-works/pi-coding-agent";

export const ROOT_PARENT_ID = "__root__";

export interface GitCheckpoint {
	entryId: string;
	root: string;
	head: string;
	stashRef: string | null;
	pinRef: string | null;
	createdAt: number;
}

const MAX_CHECKPOINTS = 25;
const GIT_TIMEOUT_MS = 5_000;

export function checkpointKey(parentId: string | null | undefined): string {
	return parentId || ROOT_PARENT_ID;
}

export function recordCheckpoint(
	store: Map<string, GitCheckpoint>,
	checkpoint: GitCheckpoint,
	limit = MAX_CHECKPOINTS,
): GitCheckpoint[] {
	const evicted: GitCheckpoint[] = [];
	const existing = store.get(checkpoint.entryId);
	if (existing) {
		store.delete(checkpoint.entryId);
		if (existing.pinRef && existing.pinRef !== checkpoint.pinRef) evicted.push(existing);
	}
	store.set(checkpoint.entryId, checkpoint);
	while (store.size > limit) {
		const oldestKey = store.keys().next().value;
		if (oldestKey === undefined) break;
		const oldest = store.get(oldestKey);
		store.delete(oldestKey);
		if (oldest) evicted.push(oldest);
	}
	return evicted;
}

export default function (pi: ExtensionAPI) {
	const checkpoints = new Map<string, GitCheckpoint>();
	let pinSeq = 0;

	async function git(args: string[], cwd: string) {
		return pi.exec("git", args, { cwd, timeout: GIT_TIMEOUT_MS });
	}

	async function unpin(cp: GitCheckpoint): Promise<void> {
		if (!cp.pinRef) return;
		try {
			await git(["update-ref", "-d", cp.pinRef], cp.root);
		} catch {
			// Best-effort cleanup of session-scoped checkpoint refs.
		}
	}

	async function clearCheckpoints(): Promise<void> {
		const active = [...checkpoints.values()];
		checkpoints.clear();
		await Promise.allSettled(active.map((cp) => unpin(cp)));
	}

	async function capture(ctx: ExtensionContext): Promise<void> {
		const key = checkpointKey(ctx.sessionManager.getLeafEntry()?.id);
		try {
			const rev = await git(["rev-parse", "--show-toplevel", "HEAD"], ctx.cwd);
			if (rev.code !== 0) return;
			const lines = rev.stdout.trim().split(/\r?\n/);
			const root = lines[0]?.trim();
			const head = lines[1]?.trim();
			if (!root || !head) return;
			const stashRes = await git(["stash", "create"], root);
			const stashRef = stashRes.code === 0 && stashRes.stdout.trim() ? stashRes.stdout.trim() : null;
			let pinRef: string | null = null;
			if (stashRef) {
				const candidate = `refs/pi-checkpoints/p${process.pid}-${++pinSeq}`;
				const pinned = await git(["update-ref", candidate, stashRef], root);
				if (pinned.code === 0) pinRef = candidate;
			}
			const evicted = recordCheckpoint(checkpoints, {
				entryId: key,
				root,
				head,
				stashRef,
				pinRef,
				createdAt: Date.now(),
			});
			await Promise.allSettled(evicted.map((cp) => unpin(cp)));
		} catch {
			// Skip checkpointing outside git repos or when git is busy.
		}
	}

	pi.on("agent_start", async (_event, ctx) => {
		await capture(ctx);
	});

	pi.on("session_start", async () => {
		await clearCheckpoints();
	});

	pi.on("session_shutdown", async () => {
		await clearCheckpoints();
	});

	pi.on("session_before_fork", async (event, ctx) => {
		if ((event as { position?: string }).position === "at") return;
		const entry = ctx.sessionManager.getEntry?.(event.entryId);
		const cp = (entry ? checkpoints.get(checkpointKey(entry.parentId)) : undefined) ?? checkpoints.get(event.entryId);
		if (!cp || !ctx.hasUI) return;

		const choice = await ctx.ui.select(
			`Restore tracked git files to checkpoint (${cp.head.slice(0, 7)}${cp.stashRef ? " + dirty snapshot" : ", clean"})?`,
			["Keep current code", "Restore tracked files (saves backup stash first)"],
		);
		if (!choice?.startsWith("Restore")) return;

		try {
			const headRes = await git(["rev-parse", "HEAD"], cp.root);
			const currentHead = headRes.code === 0 ? headRes.stdout.trim() : "";
			if (currentHead !== cp.head) {
				ctx.ui.notify(
					`Skipped restore: HEAD moved (${currentHead.slice(0, 7)} != ${cp.head.slice(0, 7)}). Checkpoint ref: ${cp.stashRef ?? cp.head}`,
					"warning",
				);
				return;
			}
			const backupRes = await git(["stash", "create"], cp.root);
			const backupRef = backupRes.code === 0 && backupRes.stdout.trim() ? backupRes.stdout.trim() : null;
			const reset = await git(["reset", "--hard", "HEAD"], cp.root);
			if (reset.code !== 0) {
				ctx.ui.notify(`Checkpoint restore failed: ${reset.stderr.trim() || "git reset failed"}`, "error");
				return;
			}
			if (cp.stashRef) {
				let applied = await git(["stash", "apply", "--index", cp.stashRef], cp.root);
				if (applied.code !== 0) {
					applied = await git(["stash", "apply", cp.stashRef], cp.root);
				}
				if (applied.code !== 0) {
					let backupHint = "";
					if (backupRef) {
						const stored = await git(["stash", "store", "-m", "pi-checkpoint pre-restore backup", backupRef], cp.root);
						backupHint =
							stored.code === 0
								? " (pre-restore edits saved to git stash list)"
								: ` (pre-restore backup commit: ${backupRef})`;
					}
					ctx.ui.notify(
						`Restored HEAD cleanly, but applying dirty snapshot ${cp.stashRef.slice(0, 7)} failed${backupHint}`,
						"warning",
					);
					return;
				}
			}
			ctx.ui.notify(
				`Code restored to checkpoint ${cp.head.slice(0, 7)}${backupRef ? ` (pre-restore backup: ${backupRef.slice(0, 7)})` : ""}`,
				"info",
			);
		} catch (error) {
			ctx.ui.notify(`Checkpoint restore failed: ${error instanceof Error ? error.message : String(error)}`, "error");
		}
	});

	pi.registerCommand("checkpoints", {
		description: "List git checkpoints recorded in this session",
		handler: async (_args, ctx) => {
			if (checkpoints.size === 0) {
				ctx.ui.notify("No git checkpoints recorded in this session", "info");
				return;
			}
			const lines = [...checkpoints.values()].map(
				(cp) => `${cp.entryId.slice(0, 8)}  ${cp.head.slice(0, 7)}${cp.stashRef ? " +dirty" : " clean"}`,
			);
			ctx.ui.notify(`Git checkpoints (${checkpoints.size}):\n${lines.join("\n")}`, "info");
		},
	});
}
