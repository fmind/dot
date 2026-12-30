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

Enter **your own** Git name and email addresses at the prompts, open a new shell, and run `dot doctor`.

Rerun `install.sh` at any time if setup is interrupted.

Ghostty and Zellij launch Fish without changing your login shell.

Start or resume a Zellij session with `zellij attach --create main`.

## Usage

### Commands

```bash
dot --help                             # List commands
dot check -q                           # Audit repositories for pin and baseline drift
dot config                             # Show effective dot.yaml settings
dot doctor                             # Check workstation health
dot context --check                    # Check global and project context budgets
dot privacy .                          # Scan files and commits for private emails or tokens
dot review --mode code --model <model> # Run a headless code review (agy, pi, or copilot)
dot status --fetch                     # Fetch remotes and show repo status
dot pull                               # Fast-forward clean repos
```

Always edit sources in `~/.local/share/chezmoi`, preview with `mise run diff`, and apply with `mise run apply`.

Machine-local overrides live in `~/.config/dot.yaml` (see [defaults](dot/internal/config/config.go)).

Shell aliases and keybindings live in [Fish](dot_config/fish/config.fish), [aliases.fish](dot_config/fish/conf.d/aliases.fish), [Zellij](dot_config/zellij/config.kdl), and [Neovim](dot_config/nvim/lua/config/keymaps.lua).

Use `dot --help` for exact flags and [Dot CLI guide](skills/dot-cli/SKILL.md) for daily workflows.

### Credentials

```bash
dot login                                    # Refresh configured provider logins
dot login --check                            # Exit 1 if any configured provider needs login
fnox exec --only MY_KEY -- cmd               # Inject one scoped secret for a single command
```

Secrets are **never** exported at shell startup or committed to Git.

Harnesses manage their own logins (`agy`, `copilot login`, `pi`).

See [authentication and secrets](skills/dot-cli/references/authentication.md) and [customer isolation](skills/dot-cli/references/isolation.md).

## Development

| Task               | Purpose                                                |
| :----------------- | :----------------------------------------------------- |
| `mise run diff`    | Preview pending chezmoi diffs                          |
| `mise run apply`   | Apply dotfiles and setup scripts                       |
| `mise run doctor`  | Check workstation health (`dot`, chezmoi, and mise)    |
| `mise run full`    | Install locked tools, apply dotfiles, and deploy `dot` |
| `mise run upgrade` | Upgrade tools, dependencies, and plugins               |
| `mise run all`     | Check, test, and build the repository                  |

Run `mise tasks` for the full list.

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/dot/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
