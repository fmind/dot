<!-- Authoring starter: replace every {{...}} value, keep plain English with zero prose backticks or middot strips, and enrich visually for showcase repos without stuffing internal flags into prose. Badge syntax stays in a fenced block so unpublished placeholder URLs are not requested by link checks. Unfence after filling in real URLs. -->

<p align="center">
  <img src="docs/assets/logo.svg" alt="{{Project}} logo" width="128" height="128">
</p>

<h1 align="center">{{Project}}</h1>

<p align="center">
  <strong>{{Concrete outcome in one plain sentence.}}</strong>
</p>

<!-- Add only badges backed by existing resources. Adapt package and license choices. -->

```markdown
[![CI](https://github.com/{{owner}}/{{repo}}/actions/workflows/{{workflow}}/badge.svg?branch={{branch}})](https://github.com/{{owner}}/{{repo}}/actions/workflows/{{workflow}}) [![PyPI](https://img.shields.io/pypi/v/{{package}})](https://pypi.org/project/{{package}}/) [![Python](https://img.shields.io/pypi/pyversions/{{package}})](https://pypi.org/project/{{package}}/) [![License](https://img.shields.io/github/license/{{owner}}/{{repo}})](LICENSE)
```

{{First short plain paragraph: the concrete problem this removes.}}

{{Second short plain paragraph: what the project does and who it serves, in plain English.}}

```mermaid
flowchart LR
  accTitle: {{Project}} overview
  accDescr: {{One-sentence summary of inputs, core flow, and outputs.}}
  In["{{Input}}"] --> Core["{{Core step}}"] --> Out["{{Output}}"]
```

- **{{Benefit 1}}:** {{Plain observable outcome without jargon or inline backticks.}}
- **{{Benefit 2}}:** {{Plain observable outcome without jargon or inline backticks.}}
- **{{Benefit 3}}:** {{Plain observable outcome without jargon or inline backticks.}}

## Quickstart

{{State supported platforms and prerequisites in one short sentence.}}

```bash
{{verified installation command}}
{{first concrete, realistic command}}
```

<!-- Optional: compact recorded terminal demo GIF showing the exact workflow above. Remove rather than ship a placeholder.
<p align="center">
  <img src="docs/assets/demo.gif" alt="{{Summary of recorded workflow}}" width="760">
</p>
-->

## How it works

<!-- Optional for flagship showcases: replace or supplement the top Mermaid overview with a dark-mode-safe Typst 2x PNG (with .typ source beside it). Remove rather than ship a placeholder. -->

- **{{Component or stage 1}}:** {{Concrete behavior in one crisp sentence.}}
- **{{Component or stage 2}}:** {{Concrete behavior in one crisp sentence.}}
- **{{Component or stage 3}}:** {{Concrete behavior in one crisp sentence.}}

## When not to use

- {{Clear boundary 1 where another tool fits better.}}
- {{Clear boundary 2 calibrating scale, deployment, or trust expectations.}}

---

<!-- Keep only links backed by existing files, URLs, or owner-level .github policies (omit Contributing/Security when unused). -->

[Documentation]({{docs_url}}) | [Examples]({{examples_url}}) | [License](LICENSE)
