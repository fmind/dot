# Docs: https://fishshell.com/docs/current/index.html
# Non-login and headless shells can omit XDG_CONFIG_HOME, a valid SHELL, or systemd ssh-agent.
if not set -q XDG_CONFIG_HOME; or test -z "$XDG_CONFIG_HOME"
    set -gx XDG_CONFIG_HOME "$HOME/.config"
end
if not set -q SHELL; or not test -x "$SHELL"
    set -gx SHELL (status fish-path)
end
if not set -q SSH_AUTH_SOCK; and set -q XDG_RUNTIME_DIR; and test -S "$XDG_RUNTIME_DIR/openssh_agent"
    set -gx SSH_AUTH_SOCK "$XDG_RUNTIME_DIR/openssh_agent"
end

set -gx EDITOR "$HOME/.local/bin/nvim-tty"
set -gx VISUAL "$EDITOR"
set -gx LANG en_US.UTF-8
set -gx LESS -FRSXMK
set -gx LESSHISTFILE -
set -gx MANPAGER less
set -gx PAGER bat

# Telemetry opt-outs for non-mise tools in non-interactive shells; mise owns tool [env].
set -gx AGENTS_CLI_TELEMETRY 0
set -gx AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED true
set -gx CF_SEND_TELEMETRY 0
set -gx DO_NOT_TRACK 1

if test -r "$HOME/.config/glamour/fmind.json"
    set -gx GLAMOUR_STYLE "$HOME/.config/glamour/fmind.json"
end
if test -r "$HOME/.config/lazygit/theme.yml"
    set -gx LG_CONFIG_FILE "$HOME/.config/lazygit/config.yml,$HOME/.config/lazygit/theme.yml"
end
