---
name: <name>
description: "<The work the skill performs, with its distinctive tools and triggers (at most 180 characters).>"
---

# <Title>

<One short sentence stating the concrete model delta: decisions, failure modes, or security gates.>

<Split into a second paragraph if another sentence is needed.>

## Workflow

### 1. <Step title>

- <One short, plain-English sentence per bullet, without semicolons or nested parentheses.>
- <Use backticks only for literal flags, filenames, or syntax, keeping tool and service names in plain text.>

```bash
<command>
```

### 2. Verify

- <One sentence stating what must pass before finishing.>

```bash
<verification command>
```

## Gotchas

- **<Rule in 2 to 6 words>**: <One sentence explaining why the trap happens and what to do instead>.

## Task guides

<!-- guides:start -->

- [<guide>](references/<guide>.md): <One-line guide description synced from guide frontmatter>.

<!-- guides:end -->

## Documentation

- [<companion-skill>](../<companion-skill>/SKILL.md)
- [<skill>/<guide>](../<skill>/references/<guide>.md)
