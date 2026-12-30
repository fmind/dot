# Docs: https://fishshell.com/docs/current/index.html

set -g fish_greeting ''

if path is -fr -p user ~/.public.fish; and not path is -l ~/.public.fish
    source ~/.public.fish
end

if status is-interactive
    # Vi modes that keep the emacs-style bindings in every mode.
    set -g fish_key_bindings fish_hybrid_key_bindings

    if path is -fr "$__fish_config_dir/themes/fmind.theme"
        fish_config theme choose fmind
    end

    command -q mise; and mise activate fish | source
    command -q fzf; and fzf --fish | source
    command -q atuin; and atuin init fish | source
    command -q starship; and starship init fish --print-full-init | source
    command -q zoxide; and zoxide init fish | source
    command -q carapace; and carapace _carapace fish | source

    if path is -fr -p user ~/.private.fish; and not path is -l ~/.private.fish
        source ~/.private.fish
    end
end
