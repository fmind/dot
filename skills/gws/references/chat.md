# Google Chat content and threads

Delegate voice, brevity, and pre-send gates to [humanize](../../humanize/SKILL.md) ([chat golden example](../../humanize/references/examples/messages.md#1-chat-message-plus-thread-reply): 1 to 2 sentence opener, 3 short bullets, 1-line ask, zero status circles, casual emojis only when matching a teammate thread, and extra numbers or sources in a **thread reply**), and scan outbound payloads via `betterleaks stdin --redact`. For Chat rendering plumbing, replace Markdown headings with bold labels, tables with bullets or links, and language-tagged fences with bare ` ``` ` fences. Pick one syntax per message:

| Element     | Native Chat (default)          | Markdown mode                  |
| ----------- | ------------------------------ | ------------------------------ |
| Bold        | `*bold*`                       | `**bold**`                     |
| Italic      | `_italic_`                     | `*italic*`                     |
| Strike      | `~strike~`                     | `~~strike~~`                   |
| Link        | `<https://example.com\|Label>` | `[Label](https://example.com)` |
| Bullets     | `- Item`                       | `- Item`                       |
| Inline code | Single backticks               | Single backticks               |

Always set `markupSyntax` (`MARKUP_SYNTAX_CHAT` default vs `MARKUP_SYNTAX_MARKDOWN`), since omitting it falls back to Markdown when no Chat app is configured and turns `*bold*` into italics. Never set output-only `formattedText`; author user-authenticated messages as plain Chat text (`cardsV2` cards require a Chat app and are rejected on user OAuth calls):

```bash
python3 -I ~/.agents/skills/gws/scripts/chat_body.py message.txt > body.json
python3 -I ~/.agents/skills/gws/scripts/chat_body.py message.md --syntax markdown > body.json
```

Audit nested/escaped delimiters, images, and mentions (`<users/ID>` in native Chat, `chat-user` in Markdown; resolve user IDs explicitly and never mention `@all` unasked).

## Reply to an existing thread

Observe `thread.name` (`spaces/SPACE/threads/THREAD`, distinct from `message.name` and app thread keys), pass `--thread spaces/SPACE/threads/THREAD` to `chat_body.py`, and set `parent` + `messageReplyOption: "REPLY_MESSAGE_OR_FAIL"` in `--params` so bad references fail closed instead of opening a new thread. Preview via `--dry-run`, keep a stable `requestId` for retries, and verify authorized sends with `gws chat spaces messages get --params '{"name":"spaces/SPACE/messages/MESSAGE"}'` (`text`, `formattedText`, `thread`, `markupSyntax`)—never send test messages without explicit approval.

Sources: [Message formatting](https://developers.google.com/workspace/chat/format-messages), [Message resource](https://developers.google.com/workspace/chat/api/reference/rest/v1/spaces.messages), [Create and reply](https://developers.google.com/workspace/chat/api/reference/rest/v1/spaces.messages/create).
