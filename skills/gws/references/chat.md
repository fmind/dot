# Google Chat content and threads

Delegate voice, brevity, and pre-send gates to [humanize](../../humanize/SKILL.md) ([chat examples](../../humanize/references/examples/messages.md#1-chat-message-plus-thread-reply) and [pushback example](../../humanize/references/examples/collaboration.md#1-team-chat-pushback-plus-thread-reply)). Keep main posts short (`~50` to `80` words): plain 1 to 2 paragraph prose for a quick 1:1 thought, or a 1-line opener, 2 to 3 crisp bold-led bullets, and a 1-line ask for multi-point updates (never dense prose walls), with zero emojis.

On technical disagreement, use shared team framing (`Let's not...` plus a caller check). Keep low-level permissions, sockets, flags, and reference links strictly in a **thread reply**.

Scan outbound payloads via `betterleaks stdin --redact`. Replace language-tagged fences with bare ` ``` ` fences. In native Chat mode, replace headings with bold labels and tables with bullets or links. Markdown mode (`--syntax markdown`) supports `#` to `###` headings and tables (inline on web and "Show table" on mobile, so keep tables compact or link a Sheet). Pick one syntax per message:

| Element     | Native Chat (default)          | Markdown mode                  |
| ----------- | ------------------------------ | ------------------------------ |
| Bold        | `*bold*`                       | `**bold**`                     |
| Italic      | `_italic_`                     | `*italic*`                     |
| Strike      | `~strike~`                     | `~~strike~~`                   |
| Link        | `<https://example.com\|Label>` | `[Label](https://example.com)` |
| Headings    | Bold label (`*Heading*`)       | `#`, `##`, `###` (3 levels)    |
| Tables      | Bullets or Sheet link          | Pipe table (`\| A \| B \|`)    |
| Bullets     | `- Item`                       | `- Item`                       |
| Inline code | Single backticks               | Single backticks               |

Always set `markupSyntax` (`MARKUP_SYNTAX_CHAT` default vs `MARKUP_SYNTAX_MARKDOWN`). Omitting it falls back to the app default (Markdown for new apps) and turns `*bold*` into italics. When updating text via `PATCH`, pass `updateMask=text` (not `markupSyntax`) and include both `text` and `markupSyntax` in the body. Never set output-only `formattedText`, and author user OAuth messages as plain Chat text (`cardsV2` requires a Chat app):

```bash
python3 -I ~/.agents/skills/gws/scripts/chat_body.py message.txt > body.json
python3 -I ~/.agents/skills/gws/scripts/chat_body.py message.md --syntax markdown > body.json
```

Audit nested/escaped delimiters, images, and mentions (`<users/ID>` in native Chat, `chat-user` in Markdown). Resolve user IDs explicitly and never mention `@all` unasked.

## Reply to an existing thread

Observe `thread.name` (`spaces/SPACE/threads/THREAD`, distinct from `message.name` and app thread keys) and pass `--thread spaces/SPACE/threads/THREAD` to `chat_body.py`. Set `parent` and `messageReplyOption: "REPLY_MESSAGE_OR_FAIL"` in `--params` so bad references fail closed instead of opening a new thread.

Preview via `--dry-run`, keep a stable `requestId` for retries, and verify authorized sends with `gws chat spaces messages get --params '{"name":"spaces/SPACE/messages/MESSAGE"}'` (`text`, `formattedText`, `thread`, `markupSyntax`). Never send test messages without explicit approval.

Sources: [Message formatting](https://developers.google.com/workspace/chat/format-messages), [Message resource](https://developers.google.com/workspace/chat/api/reference/rest/v1/spaces.messages), [Create and reply](https://developers.google.com/workspace/chat/api/reference/rest/v1/spaces.messages/create).
