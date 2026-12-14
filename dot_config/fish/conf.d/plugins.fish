# Docs: https://fishshell.com/docs/current/index.html
if status is-interactive
    command -q mise; and mise activate fish | source
    command -q fzf; and fzf --fish | source
    command -q atuin; and atuin init fish --disable-ai | source
    if command -q starship
        # Resolve starship via PATH so upgrading and pruning older mise versions does not break open shells.
        starship init fish --print-full-init | string replace --all --regex -- '^([ \t]*)[\x27"]?/.*?starship[\x27"]? (prompt\b)' '$1command starship $2' | source
    end
    command -q zoxide; and zoxide init fish | source

    # Start once after shell initialization; keep Fish available if Zellij exits.
    function auto_zellij --on-event fish_prompt
        functions -e auto_zellij
        if status is-interactive
            and test -t 0 -a -t 1
            and command -q zellij
            and not set -q ZELLIJ
            and not set -q TMUX
            and not set -q NVIM
            and not set -q SSH_CONNECTION
            and not set -q SSH_CLIENT
            and not set -q SSH_TTY
            and not set -q CI
            and not set -q ANTIGRAVITY_AGENT
            and not set -q PI_CODING_AGENT
            and not set -q COPILOT_CLI
            and test "$TERM_PROGRAM" != vscode
            and test "$TERM_PROGRAM" != agy
            and test "$TERM" != dumb
            command zellij attach --create main
        end
    end
end
