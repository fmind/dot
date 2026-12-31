# Docs: https://fishshell.com/docs/current/index.html
# Paths (fish_add_path skips missing directories, including Homebrew on Linux).
fish_add_path -ag /usr/local/bin /usr/local/sbin
fish_add_path -mg ~/.local/bin /opt/homebrew/bin /opt/homebrew/sbin ~/homebrew/bin ~/homebrew/sbin
# Scripts do not run interactive mise activation, so they need the static shims.
if not status is-interactive
    fish_add_path -mg ~/.local/share/mise/shims
end

# Non-login and headless shells can omit XDG_CONFIG_HOME, a valid SHELL, or systemd ssh-agent.
test -n "$XDG_CONFIG_HOME"; or set -gx XDG_CONFIG_HOME "$HOME/.config"
test -x "$SHELL"; or set -gx SHELL (status fish-path)
if test -z "$SSH_AUTH_SOCK"; and test -n "$XDG_RUNTIME_DIR"; and test -S "$XDG_RUNTIME_DIR/openssh_agent"
    set -gx SSH_AUTH_SOCK "$XDG_RUNTIME_DIR/openssh_agent"
end

set -gx EDITOR "$HOME/.local/bin/nvim-tty"
set -gx VISUAL "$EDITOR"
set -gx LANG en_US.UTF-8
set -gx LESS -FRSXMK
set -gx LESSHISTFILE -
set -gx MANPAGER less
set -gx PAGER bat

# Telemetry opt-outs for tools outside mise [env] in non-interactive shells.
set -gx AGENTS_CLI_TELEMETRY 0
set -gx AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED true
set -gx CF_SEND_TELEMETRY 0
set -gx DO_NOT_TRACK 1

# Defaults for non-shimmed tools (project .venv Python, harness-bundled rg) across mise deactivate.
set -gx PYTHONDONTWRITEBYTECODE 1
set -gx RIPGREP_CONFIG_PATH "$XDG_CONFIG_HOME/ripgrep/config"

# Theme paths outside interactive mode so Zellij fish -c launchers refresh stale server env.
if test -r "$HOME/.agents/themes/fzf/fmind.conf"
    set -gx FZF_DEFAULT_OPTS_FILE "$HOME/.agents/themes/fzf/fmind.conf"
end
if test -r "$HOME/.agents/themes/glamour/fmind.json"
    set -gx GLAMOUR_STYLE "$HOME/.agents/themes/glamour/fmind.json"
end
if test -r "$HOME/.agents/themes/lazygit/fmind.yml"
    set -gx LG_CONFIG_FILE "$XDG_CONFIG_HOME/lazygit/config.yml,$HOME/.agents/themes/lazygit/fmind.yml"
end

if status is-interactive
    # fzf defaults.
    set -gx FZF_DEFAULT_COMMAND 'fd --type f --hidden'
    set -gx FZF_CTRL_T_COMMAND "$FZF_DEFAULT_COMMAND"
    set -gx FZF_ALT_C_COMMAND 'fd --type d --hidden'
    set -gx FZF_DEFAULT_OPTS \
        "--bind=ctrl-/:toggle-preview" \
        --border \
        "--height=50%" \
        "--info=inline" \
        "--layout=reverse"
    set -gx FZF_ALT_C_OPTS "--preview 'eza --tree --level=3 --git-ignore --icons=always --color=always --group-directories-first -- {} | head -200'"
    set -gx FZF_CTRL_T_OPTS "--preview 'bat --sanitize=always --number --color=always --line-range=:500 -- {}'"
end
