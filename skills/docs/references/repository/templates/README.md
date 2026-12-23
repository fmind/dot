<!-- Replace every {{...}} placeholder, keep headings short, use ### only under ## Usage when earned, write one short sentence per line, and omit manual TOCs. Keep badge syntax fenced until real URLs exist so link checks ignore placeholders. -->

<p align="center">
  <img src="docs/assets/banner.svg" alt="{{Project}}: {{Short tagline}}" width="760">
</p>

# {{Project}}

```markdown
[![CI](https://github.com/{{owner}}/{{repo}}/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/{{owner}}/{{repo}}/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/{{owner}}/{{repo}})](https://github.com/{{owner}}/{{repo}}/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)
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

## Features

- **{{Benefit 1}}**: {{Plain observable outcome in one short line.}}
- **{{Benefit 2}}**: {{Plain observable outcome in one short line.}}
- **{{Benefit 3}}**: {{Plain observable outcome in one short line.}}

## Prerequisites

<!-- Optional: omit this section for static single binaries with no host packages. -->

| Platform / Mode | Requirement                             |
| :-------------- | :-------------------------------------- |
| {{Platform}}    | {{Runtime or host package requirement}} |

## Install

```bash
{{verified install command}}
```

## Usage

```bash
{{first concrete command}}
```

{{Link `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md` for full reference details.}}

## Development

| Task           | Purpose                |
| :------------- | :--------------------- |
| `mise run all` | Check, test, and build |

## Security

Report vulnerabilities via the [security policy](https://github.com/{{owner}}/{{repo}}/security/policy).

## License

[MIT](LICENSE) © {{Author}}
