# README Standard

Answer three questions fast: **Is this for me? What will I get? How do I use it?**

Use the [README starter](../templates/README.md) with a framed SVG header banner, short plain headings, and no manual ToC (GitHub renders an outline).

## Structure

1. **Banner SVG**: Centered `v01-framed-card` pure-vector SVG (`logo`, name, tagline, outlined `Google Sans`, transparent outside `#174EA6` border).
   - Place it at `docs/assets/banner.svg` (or `.github/assets/banner.svg` in chezmoi repos).
1. **`# Title` and badges**: Project name plus 3 to 5 evidence-backed badges (skip third-party badges on private repos).
1. **Description**: 1 to 3 short plain sentences, one per paragraph.
1. **Mindmap**: One compact inline [Mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md) `mindmap` (or `flowchart LR`) with zero hardcoded colors.
1. **`## Features`**: 3 to 5 bold-led single-line bullets of concrete outcomes.
1. **`## Prerequisites` (optional)**: Omit for static single binaries, or list runtimes in a short table.
1. **`## Install`**: Copyable install command and smoke check.
1. **`## Usage`**: Real commands and short `###` subsections when earned, linking `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md`.
1. **`## Development`**: Key `mise` tasks in a short table (plus native commands if no `mise.toml`).
1. **`## Security`**: Link `https://github.com/<owner>/<repo>/security/policy` on public repos (omit on private repos without `SECURITY.md`).
1. **`## License`**: Link `[MIT](LICENSE)` (or the repo license) with copyright line.

## Writing Style

- **One short sentence per line**: Separate lines with a blank line (`dprint` merges adjacent lines) and aim under ~120 chars as a soft preference.
- **Concrete openings**: Skip hype, `"Try it in 30 seconds"`, and `foo/bar` examples.
- **Complete quickstart**: Keep enough in `README.md` to run the project without reading source code.
- **Split by intent**: Use ~250 lines as a review trigger to move deep dives into flat [plain `docs/*.md`](docs.md).
- **Single owner**: `--help` owns CLI flags, `pkg.go.dev` owns Go APIs, `claims/` owns behavior guarantees, and GitHub Releases own changelogs.

## Badges by Repo Type

Omit vanity badges and link CI badges to a branch workflow, release badges after publishing, and license badges to `LICENSE`.

| Repo type                        | Recommended badges (3 to 5 max)                  | Notes                                             |
| :------------------------------- | :----------------------------------------------- | :------------------------------------------------ |
| **Private / Lean**               | None, or `CI` if Actions runs                    | Skip third-party shields.io badges                |
| **Go library or CLI + library**  | `CI`, `Go Reference`, `Release`, `Go`, `License` | Drop `Go Reference` without public API            |
| **Python package**               | `CI`, `PyPI`, `Python`, `License` (opt. `Docs`)  | Add `PyPI`/`Python` only after publish            |
| **Dotfiles / standalone binary** | `CI`, `Release`, `License`                       | Skip runtime badges listed in prerequisites       |
| **Web app / service**            | `CI`, `Release` (if tagged), `License` (public)  | Derive compatibility badges from checked metadata |

## Verify

- Run install and quickstart commands clean, and check every command, flag, link, anchor, and light/dark Mermaid render.

## Documentation

- [GitHub READMEs](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes)
- [GitHub workflow badges](https://docs.github.com/en/actions/how-tos/monitor-workflows/add-a-status-badge)
- [plain docs](docs.md)
