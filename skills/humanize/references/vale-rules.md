# Vale Prose Rules

Mechanical prose lint config for [humanize](../SKILL.md) lives at `~/.config/vale/.vale.ini` (source `dot_config/vale/` in `fmind/dot`).

## Rule severities by scope

- **Skills and guides (`skills/**/*.md`, `.agents/skills/**/*.md`, `**/{SKILL,GUIDE}.md`, excluding `templates/`)**: `Fmind.EmDash`, `Fmind.StatusEmoji`, `Fmind.MiddotStrip`, `Fmind.ProseSemicolon`, and `Fmind.NestedParens` error.
- **General Markdown prose (`.md`, `.mdx`, `.txt`)**: `Fmind.EmDash` and `Fmind.StatusEmoji` error, `Fmind.ProseSemicolon` and `Fmind.NestedParens` warn, and `Fmind.MiddotStrip` stays disabled.
- **HTML and Typst (`.html`, `.htm`, `.typ`)**: `Fmind.EmDash` and `Fmind.StatusEmoji` error, and `Fmind.MiddotStrip` warns.

## Command

Omit `--config` only when a repository root `.vale.ini` loads `Fmind`.

```bash
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON <draft.md>
```
