---
name: chat
description: "Format Google Chat markup modes, check payloads, send thread replies, and verify messages."
---

# Google Chat Content and Threads

Delegate voice, brevity, and pre-send gates to [humanize](../../humanize/SKILL.md) and [channel examples](../../humanize/references/examples.md#channel-examples-chat-email-prs-docs).

## Message structure and safety

- Keep main posts short (`~50` to `80` words) with zero emojis, putting flags, permissions, and links in a thread reply.
- Replace language-tagged fences with bare ` ``` ` fences, pick one syntax mode per message, and scan outbound text with `betterleaks stdin --redact < message.txt`.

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

- Always set `markupSyntax` (`MARKUP_SYNTAX_CHAT` or `MARKUP_SYNTAX_MARKDOWN`) because omitting it turns `*bold*` into italics on Markdown-default apps.
- On `PATCH`, pass `updateMask=text` (not `markupSyntax`) and include both `text` and `markupSyntax` in the body ([message formatting](https://developers.google.com/workspace/chat/format-messages)).
- Never set output-only `formattedText`, and author user OAuth messages as plain text (`cardsV2` requires a Chat app).
- Resolve user IDs explicitly (`<users/ID>` in native Chat, `chat-user` in Markdown) and never mention `@all` unasked.

```bash
# simple unformatted message:
gws chat +send --space spaces/SPACE --text "$(cat message.txt)" --dry-run
# explicit markupSyntax payload for formatted or threaded posts:
jq -n --rawfile text message.txt '{text: $text, markupSyntax: "MARKUP_SYNTAX_CHAT"}' > body.json
jq -n --rawfile text message.md '{text: $text, markupSyntax: "MARKUP_SYNTAX_MARKDOWN"}' > body.json
```

## Reply to an existing thread

- Include `thread: {name: "spaces/SPACE/threads/THREAD"}` (from `thread.name`, distinct from `message.name`) in the JSON body.
- Set `parent` and `messageReplyOption: "REPLY_MESSAGE_OR_FAIL"` in `--params` so bad references fail closed instead of opening a new thread.
- Preview with `--dry-run`, reuse a stable `requestId` on retries, and never send test messages without approval.
- Verify authorized sends by reading back `text`, `formattedText`, `thread`, and `markupSyntax`.

```bash
gws chat spaces messages get --params '{"name":"spaces/SPACE/messages/MESSAGE"}'
```
