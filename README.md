# Dot

Dotfiles for **AI-driven, CLI-first development** on Linux and macOS.

[Chezmoi](https://www.chezmoi.io/) manages files, and [mise](https://mise.jdx.dev/) manages tools and tasks.

Read, borrow, or fork to build your own workstation.

[![CI](https://github.com/fmind/dot/actions/workflows/ci.yml/badge.svg)](https://github.com/fmind/dot/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/fmind/dot)](https://github.com/fmind/dot/releases/latest) [![License](https://img.shields.io/github/license/fmind/dot)](LICENSE)

[Install](#installation) · [Use](#everyday-use) · [Agents](#agent-layer) · [Credentials](#credentials) · [Adapt](#adapting-this)

<a href=".github/assets/dot-overview.svg">
  <img
    src=".github/assets/dot-overview.svg"
    alt="How dot works: clone dotfiles, persona, skills, and tool locks. install.sh bootstraps mise and chezmoi. chezmoi applies files, mise installs locked tools, and dot checks health across terminal, editor, Python, cloud CLIs, and Antigravity, Copilot, and Pi harnesses."
    width="960"
  >
</a>

## Highlights

- **Terminal:** Ghostty, Zellij, and Fish with Starship, Atuin, zoxide, fzf, yazi, and lazygit, tuned for keyboard speed and ultrawide layouts.
- **Editor:** Neovim (LazyVim), unified across tools with [fmind/theme](https://github.com/fmind/theme).
- **Agents:** Antigravity (`agy`, primary), Copilot (`copilot`), and Pi (`pi`) share one persona, [skill catalog](skills/), and read-only reviewer suite.
- **Development:** Python 3.15 (`uv`, Ruff, `ty`) and Go 1.27 (`golangci-lint`) plus cloud/service CLIs. Projects pin their own stack tools.
- **Automation:** `dot` checks workstation health, manages multi-repo workspaces, handles provider logins and workspace trust, syncs host-shared configs, scans for privacy leaks, and enforces agent context budgets. `with-secret` scopes per-command keys.

## Prerequisites

| Platform            | Requirements                            | CI coverage                                  |
| ------------------- | --------------------------------------- | -------------------------------------------- |
| Linux x86-64        | glibc 2.39+ (Debian 13 / Ubuntu 24.04+) | All checks, tests, starter tests, and builds |
| Linux arm64         | glibc 2.39+ (Debian 13 / Ubuntu 24.04+) | Tool locks verified in CI, exercised locally |
| macOS Apple Silicon | macOS 15+, Xcode Command Line Tools     | Templates, shell, and repository tests       |

macOS follows [Homebrew's supported versions](https://docs.brew.sh/Installation#macos-requirements). Other platforms are untested. CI validates locks, templates, code, and builds without running the host installer end-to-end.

Install host packages first. Everything else runs in user space:

```bash
# Debian / Ubuntu
sudo apt install -y git curl file libatomic1 build-essential gnome-keyring xclip wl-clipboard fonts-noto-color-emoji

# macOS
xcode-select --install
```

The installer requires mise 2026.12.12 or newer and installs it if absent. [Ghostty](https://ghostty.org/docs/install/binary) is the recommended terminal. Containers are optional. On macOS, mise installs Colima, Docker CLI, Compose, and Buildx (`colima start`). On Linux, install Docker Engine from your distribution.

## Installation

> [!WARNING]
> Personal dotfiles: [adapt them](#adapting-this) and back up existing files first. Setup overwrites managed targets without backups, agents run with autonomous permissions, and `chezmoi apply` auto-trusts your allowlisted GitHub repos under `~/fmind` (configured in `~/.config/dot.yaml`). Keep untrusted clones outside trusted folders and review [trust behavior](skills/dot-cli/references/daily-workflows.md#folder-trust) before use.

Inspect [`install.sh`](install.sh), then run:

```bash
git clone https://github.com/fmind/dot.git ~/.local/share/chezmoi
bash ~/.local/share/chezmoi/install.sh
```

Enter **your own** Git name, email, and personal-repo email at the prompts (defaults are mine), then open a new shell and run `dot doctor`.

On a fresh fork without a commit-signing key, `dot doctor` exits `0` and prints a `WARN` row under `secrets` until you configure it:

```text
GROUP    CHECK                      STATUS  DETAILS
secrets  ~/.ssh/id_ed25519_signing  WARN    MISSING
```

Rerun `install.sh` to resume setup (`SKIP_GIT_PULL=true` skips upstream fetch). On an initialized checkout, `mise run full` reapplies files and syncs locked tools, `dot`, and completions.

### Shell

Ghostty and Zellij launch Fish without changing your login shell. Fish attaches to Zellij once on local interactive terminals (skipping agent, IDE, CI, and SSH shells) and drops back to a plain shell on detach or exit. Elsewhere, run `fish` or set your terminal shell to `~/.local/share/mise/shims/fish`.

## Everyday use

```bash
dot --help                # List commands
dot config                # Show resolved dot.yaml path and effective settings
dot doctor                # Check workstation health
dot doctor --headroom     # Check disk and memory before large jobs
dot context --check       # Check global and project context budgets
dot privacy .             # Scan files and commits for private emails or workstation tokens
dot status --fetch        # Fetch remotes and show repo status
dot pull                  # Fast-forward clean repos
```

Edit sources in `~/.local/share/chezmoi`, then preview and apply:

```bash
cd ~/.local/share/chezmoi
mise run diff
mise run apply
```

See the [Dot CLI guide](skills/dot-cli/SKILL.md) for all commands and recovery workflows.

Keyboard ergonomics:

- **Fish abbreviations & helpers:** `a` Antigravity (`agy`), `g` git (`gl` lazygit), `m` mise (`mr` `mise run`), `v` Neovim, `y` yazi, `h` `dot`, plus `ws` (fuzzy session/directory switcher), `gwt` (worktree + trust inheritance + Zellij session), and `gwd` (worktree + Zellij session cleanup) in [functions/](dot_config/fish/functions/). See the full abbreviation list in [aliases.fish](dot_config/fish/conf.d/aliases.fish).
- **Zellij:** `Alt a` `agy`, `Alt g` lazygit (`E` Neovim dir-diff), `Alt y` yazi, `Alt /` sessions, `Alt n` new pane, and `Ctrl o` then `d` detach (full keymap in [config.kdl](dot_config/zellij/config.kdl)).
- **Neovim:** `<leader>gm` merge-base diff, `Tab` accept completion, and `Enter` newline (see [nvim](dot_config/nvim/lua/config/)).

### Dot configuration

Machine-local overrides live in unmanaged `~/.config/dot.yaml` and merge over [built-in defaults](dot/internal/config/config.go). Inspect effective settings with `dot config` or select a `~/.config/dot.*.yaml` profile via `dot --config <path>` or `DOT_CONFIG_PATH`.

## Repository tasks

Run from the checkout (`mise tasks` lists all tasks and aliases):

| Command            | Purpose                                                                         |
| ------------------ | ------------------------------------------------------------------------------- |
| `mise run diff`    | Preview pending chezmoi and managed config diffs                                |
| `mise run apply`   | Apply files and eligible hooks                                                  |
| `mise run doctor`  | Check workstation health (`dot`, chezmoi, and mise)                             |
| `mise run full`    | Install locked repo and global tools, apply dotfiles, deploy `dot`, completions |
| `mise run upgrade` | Upgrade dependencies, tools, theme pin, and plugins (includes `full`)           |
| `mise run all`     | Check, test, and build the repository (read-only, no file rewrites or deploy)   |

Contributor guides: [AGENTS.md](AGENTS.md) and [releases & qualification](.agents/skills/dot-release/SKILL.md).

## Agent layer

<a href=".github/assets/agent-layer.svg">
  <img
    src=".github/assets/agent-layer.svg"
    alt="One agent layer across Antigravity, Copilot, and Pi: shared persona, skill catalog, read-only reviewer roles, and per-host settings deploy via chezmoi, while dot context enforces context budgets."
    width="960"
  >
</a>

Antigravity, Copilot, and Pi share [`dot_agents/AGENTS.md`](dot_agents/AGENTS.md) and [`skills/`](skills/). Launching `agy`, `copilot`, or `pi` from Fish or Zellij (`Alt a` for `agy`) prepends mise shims on `PATH` so commands resolve each project's tool pins.

Eight orthogonal `fmind-review-*` subagents ([`dot_agents/supagents/`](dot_agents/supagents/)) compile via [supagents](https://github.com/fmind/agent-supagents) across Antigravity, Copilot, and Pi for read-only code, design, security, prose, visual, UI/UX, project-hygiene, and fact-check reviews, loading domain skills dynamically as rubrics. Implementation tasks spawn each host's built-in subagents with the relevant skills instead of static roles. See [subagent](skills/subagent/SKILL.md) and [cross-harness agents](skills/agent-harnesses/references/cross-harness-agents.md).

## Agent skills

Setup links [`skills/`](skills/) into `~/.agents/skills/` beside standalone installs (restart open sessions after catalog updates). See [skill authoring (`skillify`)](skills/skillify/SKILL.md) and [catalog maintenance (`dot-skills`)](.agents/skills/dot-skills/SKILL.md).

Common slash commands (`agy -c` resumes a session, and `/compact` shrinks active context):

- **Deliverables:** [`/calibrate`](skills/calibrate/SKILL.md) (voice, layout, and tone calibration), [`/draft`](skills/draft/SKILL.md) (near-final DRAFT-stamped drafts for big docs and decks), [`/write`](skills/write/SKILL.md) (Google Docs, Sheets, Slides and UI mockups, Gmail drafts, Typst decks, and offline HTML), [`/humanize`](skills/humanize/SKILL.md) (simplicity rules, golden examples, and rewrites), and [`/clipboard`](skills/clipboard/SKILL.md) (copy last output)
- **Review & trimming:** [`/full-review`](skills/full-review/SKILL.md) (repo/PR audit, smoke tests, HTTP probing) and [`/subagent`](skills/subagent/SKILL.md) (adversarial reviewers)
- **Workflows & knowledge:** [`/spec`](skills/spec/SKILL.md) (informal specs to colleague drafts, `pytest-claims`/`go-claims`, and verification diffs), [`/skillify`](skills/skillify/SKILL.md) (lesson capture, skill authoring, and token trimming), and [`/bf`](skills/bf/SKILL.md) (Brain Framework notes, loops, and public `fmind.dev` queries)

## Credentials

### Authentication & Logins

```bash
dot login                 # Reconcile configured providers (auth.login); opens browser only if needed
dot login --check         # Exit 1 if any configured provider needs login
dot login github          # GitHub
dot login workspace       # Google Workspace
dot login gcp             # Google Cloud and Application Default Credentials (ADC)
```

GitHub pushes over SSH even for HTTPS clones (add keys in [GitHub settings](https://github.com/settings/keys)), while HTTPS fetches reuse `gh` credentials. `dot login` reconciles default providers (`github`, `gcp`, `workspace`). See [authentication](skills/dot-cli/references/authentication.md) for OAuth setup and scopes.

Harnesses manage their own logins: run `agy` for Antigravity (self-updates), `copilot login` for Copilot, or `pi` for Pi (both locked by mise). See [agent harnesses](skills/agent-harnesses/SKILL.md). Add optional MCP servers via [mcp-setup](skills/agent-harnesses/references/mcp-setup.md).

### Commit signing

Each machine signs commits and annotated tags with a dedicated passphraseless Ed25519 key (`~/.ssh/id_ed25519_signing`) so agents commit unattended and keys revoke per host. Machines without it commit unsigned. Provision once (replace `example.com` with your own domain, and `dot login github` drops the temporary signing scope afterward):

```bash
ssh-keygen -t ed25519 -N '' -C "git-signing@example.com" -f ~/.ssh/id_ed25519_signing
dot login github --grant write:ssh_signing_key
gh ssh-key add ~/.ssh/id_ed25519_signing.pub --type signing --title "git signing $(date +%F)"
dot login github
printf '*@example.com namespaces="git" %s\n' "$(cat ~/.ssh/id_ed25519_signing.pub)" >>"$(chezmoi source-path)/dot_config/git/allowed_signers"
chezmoi apply ~/.gitconfig ~/.config/git/allowed_signers
```

Commit [`allowed_signers`](dot_config/git/allowed_signers) for local verification (`git log --show-signature`), then enable [vigilant mode](https://docs.github.com/en/authentication/managing-commit-signature-verification/displaying-verification-statuses-for-all-of-your-commits) in [GitHub keys](https://github.com/settings/keys). To retire a machine while preserving historical verification, append `valid-before="YYYYMMDD"` (`namespaces="git",valid-before="YYYYMMDD"`) and delete its GitHub key.

### Secret Management

Secrets are never exported at shell startup and never stored in this public repository:

- **Native OAuth & ADC:** sign in interactively per workstation (`gh`, `gcloud`, `gws`, `hf auth login`). Isolate client accounts via [customer overrides](skills/dot-cli/references/authentication.md#customer-overrides-and-isolation).
- **Scoped local secrets:** store a key via hidden TTY input (`with-secret --set NAME`), list stored names (`with-secret --list`), and inject it from env or `0600`/`0400` `~/.config/dot/secrets/<NAME>` into one command via `with-secret` ([scoped credentials](skills/dot-cli/references/authentication.md#scoped-credentials)):

  ```sh
  with-secret INOREADER_APP_KEY -- <command>
  ```

- **Collector configs:** local-only knowledge-collector ([Brain Framework](skills/bf/SKILL.md), `bf`) credentials live in `0600` files under `0700` `~/.config/bf/credentials/`.

## Adapting this

Fork and replace personal defaults:

1. **Identity:** prompts in [`.chezmoi.toml.tmpl`](.chezmoi.toml.tmpl), clone URL in [`install.sh`](install.sh), and [`allowed_signers`](dot_config/git/allowed_signers) before [commit signing](#commit-signing). Put local Git overrides in unmanaged `~/.config/git/config.local`.
1. **Secrets:** keep secrets outside the repository. Sign in via native OAuth/ADC and keep local keys in `0600` `~/.config/dot/secrets/` ([Secret Management](#secret-management)).
1. **Persona:** edit [`dot_agents/AGENTS.md`](dot_agents/AGENTS.md).
1. **Workspaces & trust:** update `pull.directories`, `trust.github_owners`, and `trust.agy_projects` in `~/.config/dot.yaml`, `includeIf` paths in [`dot_gitconfig.tmpl`](dot_gitconfig.tmpl), and `BF_BRAIN` in [`dot_config/mise/config.toml`](dot_config/mise/config.toml) if you use `bf`. Matching Git repositories are trusted in Antigravity, Copilot, and Pi (see [the trust warning](#installation)). Manage mise trust via `mise trust` or unmanaged `~/.config/mise/conf.d/trust.toml`.
1. **Theme & design:** point [`.chezmoiexternal.toml.tmpl`](.chezmoiexternal.toml.tmpl) at your own theme repo instead of [fmind/theme](https://github.com/fmind/theme), which provides app themes, `~/.agents/DESIGN.md`, and `~/.agents/themes/`. `mise run upgrade` advances this pin.

## Uninstall / rollback

> [!WARNING]
> `chezmoi purge` deletes `~/.local/share/chezmoi` (including uncommitted edits). `mise implode --config` removes `~/.local/share/mise` (including active Fish and Zellij binaries).

- **Uninstall:** no single uninstaller exists. Back up uncommitted edits, save `chezmoi managed`, and preview with `chezmoi purge --dry-run`. Then run `chezmoi purge`, switch to a system shell (`bash`/`zsh`) to run `mise implode --config`, and remove leftover deployed files, shell blocks, fonts, and agent state.
- **Roll back:** save local edits, check out the prior release tag, run `mise run full` followed by `mise run vim` to sync Neovim plugins, and verify with `mise run doctor` (newer files and app data remain).

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/dot/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
