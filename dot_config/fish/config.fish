# Docs: https://fishshell.com/docs/current/index.html

set -g fish_greeting ''

# Wrap coding-agent harnesses in all shells so `fish -c 'agy ...'` also uses dot-harness.
for harness in agy copilot pi
    function $harness --wraps $harness --inherit-variable harness
        dot-harness $harness $argv
    end
end

if test -f ~/.public.fish -a ! -L ~/.public.fish -a -O ~/.public.fish -a -r ~/.public.fish
    source ~/.public.fish
end

if status is-interactive
    # Vi modes that keep the emacs-style bindings in every mode.
    set -g fish_key_bindings fish_hybrid_key_bindings

    if test -f "$__fish_config_dir/themes/fmind.theme" -a -r "$__fish_config_dir/themes/fmind.theme"
        fish_config theme choose fmind
    end

    command -q mise; and mise activate fish | source
    command -q fzf; and fzf --fish | source
    command -q atuin; and atuin init fish | source
    command -q starship; and starship init fish | source
    command -q zoxide; and zoxide init fish | source

    if test -f ~/.private.fish -a ! -L ~/.private.fish -a -O ~/.private.fish -a -r ~/.private.fish
        source ~/.private.fish
    end
end
