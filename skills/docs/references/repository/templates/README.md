<!-- Replace every {{...}} placeholder, keep headings flat (## only), prefer one short sentence per line, and omit manual TOCs. Keep badge syntax fenced until real URLs exist so link checks ignore placeholders. -->

# {{Project}}

```markdown
[![CI](https://github.com/{{owner}}/{{repo}}/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/{{owner}}/{{repo}}/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/{{owner}}/{{repo}})](https://github.com/{{owner}}/{{repo}}/releases/latest) [![License](https://img.shields.io/github/license/{{owner}}/{{repo}})](LICENSE)
```

{{Concrete outcome in one short plain sentence.}}

{{Optional second short sentence naming who it serves or the main differentiator.}}

```mermaid
mindmap
  root((project))
    Area One
      Capability A
      Capability B
    Area Two
      Capability C
      Capability D
```

## Highlights

- **{{Benefit 1}}**: {{Plain observable outcome in one short line.}}
- **{{Benefit 2}}**: {{Plain observable outcome in one short line.}}
- **{{Benefit 3}}**: {{Plain observable outcome in one short line.}}

## Prerequisites

{{State supported platforms and required runtime versions in one short sentence.}}

## Installation

```bash
{{verified install command}}
```

## Usage

```bash
{{first concrete command}}
```

{{Link `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md` for full reference details.}}

## Development

```bash
mise run all    # Check, test, and build
```

## Security

Report vulnerabilities via the [security policy](https://github.com/{{owner}}/{{repo}}/security/policy).

## License

[MIT](LICENSE) © {{Author}}
