# README Standard

Answer three questions fast: **Is this for me? What will I get? How do I use it?**

Use one flat, minimalist default modeled on `fmind/dot`.

## Structure

Keep headings flat (`##` only, no `###` subsections) and omit manual tables of contents because GitHub already renders an outline menu.

Follow this order:

1. **`# Title` and badges**: Project name followed by one row of 3 to 5 evidence-backed badges.
1. **Value pitch**: 1 to 2 short plain sentences naming what the project does and who it serves.
1. **Overview diagram (optional)**: One compact inline [Mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md) `mindmap` (structured capability map) or `flowchart LR` (data flow) with native theming and zero hardcoded colors.
1. **`## Highlights`**: 3 to 5 bold-led single-line outcomes.
1. **`## Prerequisites`**: Supported platforms, required runtime versions, and any host packages.
1. **`## Installation`**: Copyable install command and minimal verification step.
1. **`## Usage`** (or domain headings like `## Everyday use` and `## Commands`): Real commands, a working example, and direct links to `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md`.
1. **`## Development`**: Key `mise` tasks (or native build/test commands).
1. **`## Security`**: On public repos, link `https://github.com/<owner>/<repo>/security/policy` (omit on private repos without a local `SECURITY.md`).
1. **`## License`**: Link `[MIT](LICENSE)` (or the repo's license) with copyright line.

Start from the [README starter](../templates/README.md).

Logos, GIFs, Typst hero images, and `When not to use` sections are optional exceptions, not defaults.

## Writing Style

- **One short sentence per line**: Prefer one short sentence per line (separated by a blank line, because `dprint` with `textWrap: "never"` merges adjacent lines) and keep it under ~120 chars so it fits the viewport width. Treat this as a soft preference, not a hard blocker.
- **Plain, concrete openings**: Skip abstract filler, `"Try it in 30 seconds"` gimmicks, and toy `foo/bar` examples.
- **No dropped facts**: Keep the full quickstart in `README.md` so humans and agents never have to read source code to use the project.
- **Split by intent, not line count**: Treat ~250 lines as a review trigger rather than a cliff. Move distinct deep dives (install matrix, config schema, architecture, migrations) into flat [plain `docs/*.md`](docs.md) files and link each file from `README.md`.
- **Single canonical owner**: Let `--help` own CLI flags, `pkg.go.dev` (`doc.go` and `Example` tests) own Go API reference, `claims/` own behavioral guarantees, and GitHub Releases own upgrade/release notes.

## Badges by Repo Type

Show one row of 3 to 5 badges with alt text and evidence links.

Omit vanity badges (stars, downloads, coverage fluff, static labels for unreleased things) and omit third-party badges on private repos.

Link CI badges to a branch-scoped workflow run, release badges only after publishing a release, and license badges directly to `LICENSE`.

| Repo type                        | Recommended badges (3 to 5 max)                              | Omit / notes                                         |
| :------------------------------- | :----------------------------------------------------------- | :--------------------------------------------------- |
| **Private / Lean**               | None, or `CI` only if Actions runs                           | Skip third-party shields.io badges on private repos  |
| **Go library or CLI + library**  | `CI`, `Go Reference`, `Release`, `Go Version`, `License`     | Drop `Go Reference` for pure apps without public API |
| **Python package**               | `CI`, `PyPI`, `Python` versions, `License` (optional `Docs`) | Add `PyPI` and `Python` only after publishing        |
| **Dotfiles / standalone binary** | `CI`, `Release`, `License`                                   | Skip runtime badges already stated in prerequisites  |
| **Web app / service**            | `CI`, `Release` (if tagged), `License` (public only)         | Derive any compatibility badge from checked metadata |

## Verify

- Run the install and quickstart commands in a clean environment or confirm every command, flag, and path against live code.
- Check light and dark rendering on GitHub at desktop and mobile widths, especially when using a Mermaid `mindmap`.
- Confirm every badge URL, internal link, and heading anchor resolves.

## Documentation

- [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes)
- [GitHub workflow badges](https://docs.github.com/en/actions/how-tos/monitor-workflows/add-a-status-badge)
- [plain docs](docs.md)
- [humanize](../../../../humanize/SKILL.md)
