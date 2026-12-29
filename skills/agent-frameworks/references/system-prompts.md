---
name: system-prompts
description: "Design layered cache-friendly system prompts, guardrails, and schemas."
---

# System Prompts

[request contracts](request-contracts.md) owns per-model request parameters, and [task-prompts](../../agent-harnesses/references/task-prompts/GUIDE.md) owns coding-agent handoffs.

## Principles

### Layering and clarity

- **Layer by stability**: Place static system instructions and tool schemas first for prefix caching, followed by per-turn context, history, and user input (with long documents before the question).
- **State each rule once, with its why**: Drop `CAPS`, `MUST` walls, and legacy nudges (`"if in doubt, use the tool"`) that current Gemini and Claude models over-trigger.
- **Require critical thinking and completeness**: Instruct agents in positive terms to verify premises against grounded evidence, surface uncertainty, handle empty or boundary cases, and finish deliverables end-to-end.

### Safety and schemas

- **Delimit untrusted inputs**: Wrap retrieved text, tool outputs, and memory as untrusted data.
- **Enforce authority in code**: Gate permissions, spend, and destructive actions in runtime or tool code, never prompt-only.
- **Validate structured output**: Use native schemas (ADK `output_schema`, `google-genai` `response_schema`, Go `ResponseJsonSchema` + `encoding/json/v2`, or LangChain `response_format` with Pydantic).
- **Fail closed and isolate edits**: Reject invalid payloads instead of repairing prose, and isolate prompt changes against [evaluation](evaluation/GUIDE.md).

## Documentation

- [Gemini prompting strategies](https://aistudio.google.com/docs/prompting-strategies)
- [Claude prompting best practices](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices)
