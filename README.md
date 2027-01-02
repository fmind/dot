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
- **Agents**: **Antigravity**, **Copilot**, and **Pi** share one persona, [skills](skills/), and reviewers.
- **Automation**: `dot` handles health checks, repo sync, trust, privacy scans, and budgets.
- **Development**: Python (`uv`, Ruff, `ty`), Go (`golangci-lint`), and cloud CLIs out of the box.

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

On macOS, `mise` installs Colima and Docker CLI (`colima start`), while Linux uses Docker Engine.

## Install

Inspect [`install.sh`](install.sh), then clone and run it:

```bash
git clone https://github.com/fmind/dot.git ~/.local/share/chezmoi
bash ~/.local/share/chezmoi/install.sh
```

Enter **your own** Git name and email addresses at the prompts, open a new shell, and run `dot doctor`.

Rerun `install.sh` at any time if setup is interrupted.

Ghostty and Zellij launch Fish without changing your login shell.

Start or resume the default `main` Zellij session with `zellij`.

## Usage

### Commands

```bash
dot --help          # List commands
dot config          # Show effective dot.yaml settings
dot doctor          # Check workstation health
dot context --check # Check global and project context budgets
dot privacy .       # Scan files and commits for private emails or tokens
dot status --fetch  # Fetch remotes and show repo status
dot pull            # Fast-forward clean repos
dot trust list      # List trusted workspaces across harnesses
```

Edit sources in `~/.local/share/chezmoi`, preview via `mise run diff`, and apply with `mise run apply`.

Machine-local overrides live in `~/.config/dot.yaml` (see [defaults](dot/internal/config/config.go)).

Aliases and keybindings live in [Fish](dot_config/fish/config.fish), [aliases](dot_config/fish/conf.d/aliases.fish), [Zellij](dot_config/zellij/config.kdl), and [Neovim](dot_config/nvim/lua/config/keymaps.lua).

Use `dot --help` for exact flags and [Workstation & Dot CLI guide](skills/workstation/SKILL.md) for daily workflows.

### Credentials

```bash
login-github && login-gcp                 # Interactive GitHub and GCP ADC login aliases (or hl in Fish)
fnox exec --only MY_KEY -- cmd            # Inject one scoped secret for a single command
gh auth status && gcloud auth list        # Inspect active GitHub and GCP logins
```

Secrets are **never** exported at shell startup or committed to Git.

Harnesses manage their own logins (`agy`, `copilot login`, `pi`).

See [authentication and secrets](skills/workstation/references/authentication.md) and [customer isolation](skills/workstation/references/isolation.md).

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

## AI Agents

- **Skills**: Reusable workflows live in [skills/](skills/) and link into `~/.agents/skills/` on apply.
- **CLI and specs**: Run `dot --help` and read [dot/claims/README.md](dot/claims/README.md) (`dot/claims/json/`).
- **Contributors**: Start with [AGENTS.md](AGENTS.md) before changing sources or skills.

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/dot/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
