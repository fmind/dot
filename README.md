<p align="center">
  <img src=".github/assets/banner.svg" alt="dot: AI-driven, CLI-first dotfiles for Linux and macOS" width="760">
</p>

# Dot

[![CI](https://github.com/fmind/dot/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/dot/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/fmind/dot)](https://github.com/fmind/dot/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)

Personal dotfiles for **AI-driven, CLI-first development** on Linux and macOS.

Managed with [chezmoi](https://www.chezmoi.io/) and [mise](https://mise.jdx.dev/) so you can rebuild a consistent workstation from one declarative repo.

```mermaid
mindmap
  root((dot))
    Terminal
      Ghostty
      Zellij
      Fish
    Editor
      Neovim
      LazyVim
      fmind/theme
    Agents
      Antigravity
      Copilot
      Pi
      Skills
      Supagents
    Dev
      Python
      Go
    Core
      chezmoi
      mise
      dot
      git
```

## Features

- **Editor**: Neovim (LazyVim) styled consistently with [fmind/theme](https://github.com/fmind/theme).
- **Terminal**: Ghostty, Zellij, and Fish tuned for keyboard speed and ultrawide layouts.
- **Agents**: **Antigravity** (`agy`), **Copilot** (`copilot`), and **Pi** (`pi`) share one persona, [skill catalog](skills/), and reviewer suite.
- **Automation**: `dot` handles health checks, multi-repo sync, provider logins, trust, privacy scans, and context budgets.
- **Development**: Python (`uv`, Ruff, `ty`) and Go (`golangci-lint`) plus cloud CLIs, while projects pin their own stack tools.

## Prerequisites

| Platform            | Requirements                            | CI coverage                                  |
| :------------------ | :-------------------------------------- | :------------------------------------------- |
| Linux x86-64        | glibc 2.39+ (Debian 13 / Ubuntu 24.04+) | Full CI gate and builds                      |
| Linux arm64         | glibc 2.39+ (Debian 13 / Ubuntu 24.04+) | Tool locks verified in CI, exercised locally |
| macOS Apple Silicon | macOS 15+, Xcode Command Line Tools     | Chezmoi checks and test suite                |

Install host packages first.

Everything else runs in **user space**:

```bash
# Debian / Ubuntu
sudo apt install -y git curl file libatomic1 build-essential gnome-keyring xclip wl-clipboard fonts-noto-color-emoji

# macOS
xcode-select --install
```

For containers, `mise` installs Colima and Docker CLI tools on macOS (`colima start`), while Linux uses Docker Engine.

## Install

Inspect [`install.sh`](install.sh), then clone and run it:

```bash
git clone https://github.com/fmind/dot.git ~/.local/share/chezmoi
bash ~/.local/share/chezmoi/install.sh
```

Enter **your own** Git name, email, and personal-repo email at the prompts, open a new shell, and run `dot doctor`.

Rerun `install.sh` to resume (`SKIP_GIT_PULL=true` skips upstream fetch), or run `mise run full` on an initialized checkout.

Ghostty and Zellij launch Fish without changing your login shell.

Run `ea main` (or `zellij attach --create main`) for Zellij.

## Usage

### Commands

```bash
dot --help                             # List commands
dot check skill <dir>                  # Statically audit an untrusted skill directory
dot config                             # Show resolved dot.yaml and effective settings
dot doctor                             # Check workstation health (--headroom for disk/memory)
dot context --check                    # Check global and project context budgets
dot privacy .                          # Scan files and commits for private emails or tokens
dot review --mode code --model <model> # Run a preflighted headless agy review
dot status --fetch                     # Fetch remotes and show repo status
dot pull                               # Fast-forward clean repos
```

Always edit sources in `~/.local/share/chezmoi`, preview with `mise run diff`, and apply with `mise run apply`.

Machine-local overrides live in unmanaged `~/.config/dot.yaml` (see [defaults](dot/internal/config/config.go)).

Keyboard configs live in [Fish](dot_config/fish/config.fish), [aliases.fish](dot_config/fish/conf.d/aliases.fish), [Zellij](dot_config/zellij/config.kdl), and [Neovim](dot_config/nvim/lua/config/keymaps.lua).

Full command reference: [Dot CLI guide](skills/dot-cli/SKILL.md).

### Credentials

```bash
dot login                 # Reconcile configured providers (auth.login)
dot login --check         # Exit 1 if any configured provider needs login
dot secret exec MY_KEY -- cmd # Inject one env or ~/.config/dot/secrets/ key
```

Secrets are **never** exported at shell startup or committed to Git.

Harnesses manage their own logins (`agy`, `copilot login`, `pi`).

See [authentication](skills/dot-cli/references/authentication.md), [commit signing](skills/dot-cli/references/authentication.md#commit-signing), [scoped secrets](skills/dot-cli/references/authentication.md#scoped-credentials), and [customer isolation](skills/dot-cli/references/isolation.md).

## Development

| Task               | Purpose                                                                                       |
| :----------------- | :-------------------------------------------------------------------------------------------- |
| `mise run diff`    | Preview pending chezmoi diffs                                                                 |
| `mise run apply`   | Apply files and eligible hooks                                                                |
| `mise run doctor`  | Check workstation health (`dot`, chezmoi, and mise)                                           |
| `mise run full`    | Install locked tools, apply dotfiles, deploy `dot`, and refresh completions (non-destructive) |
| `mise run upgrade` | Upgrade dependencies, tools, theme pin, and plugins, then verify via `all` before `full`      |
| `mise run all`     | Check, test, and build the repository (writes `dot/dist/`)                                    |

Run `mise tasks` for the full list.

Executable repository hygiene specifications live in [dot/claims/README.md](dot/claims/README.md).

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/dot/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
