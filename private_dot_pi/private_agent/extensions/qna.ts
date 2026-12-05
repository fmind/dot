/**
 * Q&A extraction extension - extracts questions from the last assistant message
 * into the editor as Q:/A: pairs so you can answer multi-question turns cleanly.
 */

import type { UserMessage } from "@earendil-works/pi-ai";
import { BorderedLoader, type ExtensionAPI } from "@earendil-works/pi-coding-agent";

const SYSTEM_PROMPT = `You are a question extractor. Given text from a conversation, extract any questions that need answering and format them for the user to fill in.

Output format:
- List each question on its own line, prefixed with "Q: "
- After each question, add a blank line for the answer prefixed with "A: "
- If no questions are found, output "No questions found in the last message."

Keep questions in the order they appeared. Be concise.`;

export default function (pi: ExtensionAPI) {
	pi.registerCommand("qna", {
		description: "Extract questions from the last assistant message into the editor",
		handler: async (_args, ctx) => {
			if (ctx.mode !== "tui") {
				ctx.ui.notify("qna requires interactive mode", "error");
				return;
			}
			if (!ctx.model) {
				ctx.ui.notify("No model selected", "error");
				return;
			}

			const branch = ctx.sessionManager.getBranch();
			let lastAssistantText: string | undefined;
			for (let i = branch.length - 1; i >= 0; i--) {
				const entry = branch[i];
				if (entry?.type !== "message") continue;
				const msg = entry.message;
				if (!("role" in msg) || msg.role !== "assistant") continue;
				if (msg.stopReason !== "stop") {
					ctx.ui.notify(`Last assistant message incomplete (${msg.stopReason})`, "error");
					return;
				}
				const textParts = msg.content
					.filter((c: { type?: string; text?: string }): c is { type: "text"; text: string } => c.type === "text")
					.map((c: { type: "text"; text: string }) => c.text);
				if (textParts.length > 0) {
					lastAssistantText = textParts.join("\n");
					break;
				}
			}

			if (!lastAssistantText) {
				ctx.ui.notify("No assistant messages found", "error");
				return;
			}

			const result = await ctx.ui.custom<string | null>((tui, theme, _kb, done) => {
				const loader = new BorderedLoader(tui, theme, `Extracting questions with ${ctx.model!.id}...`);
				loader.onAbort = () => done(null);

				const extract = async () => {
					const userMessage: UserMessage = {
						role: "user",
						content: [{ type: "text", text: lastAssistantText! }],
						timestamp: Date.now(),
					};
					const response = await ctx.modelRegistry.complete(
						ctx.model!,
						{ systemPrompt: SYSTEM_PROMPT, messages: [userMessage] },
						{ signal: loader.signal },
					);
					if (response.stopReason === "aborted") return null;
					pi.appendUsage({
						kind: "qna",
						provider: response.provider,
						model: response.model,
						usage: response.usage,
						note: "qna extraction",
					});
					return response.content
						.filter((c): c is { type: "text"; text: string } => c.type === "text")
						.map((c) => c.text)
						.join("\n");
				};

				extract()
					.then(done)
					.catch(() => done(null));
				return loader;
			});

			if (result === null) {
				ctx.ui.notify("Cancelled", "info");
				return;
			}

			ctx.ui.setEditorText(result);
			ctx.ui.notify("Questions loaded into editor", "info");
		},
	});
}
