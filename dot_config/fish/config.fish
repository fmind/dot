# Docs: https://fishshell.com/docs/current/index.html

set -g fish_greeting ''

if test -f ~/.public.fish; and test ! -L ~/.public.fish; and test -O ~/.public.fish; and test -r ~/.public.fish
    source ~/.public.fish
end

if status is-interactive
    # Vi modes that keep the emacs-style bindings in every mode.
    set -g fish_key_bindings fish_hybrid_key_bindings

    if test -f "$__fish_config_dir/themes/fmind.theme"; and test -r "$__fish_config_dir/themes/fmind.theme"
        while read -l key val
            string match -qr '^(#|$)' -- $key; and continue
            set -g -- $key (string split --no-empty ' ' -- $val)
        end <"$__fish_config_dir/themes/fmind.theme"
    end

    command -q mise; and mise activate fish | source
    command -q fzf; and fzf --fish | source
    command -q atuin; and atuin init fish | source
    command -q starship; and starship init fish --print-full-init | source
    command -q zoxide; and zoxide init fish | source

    if test -f ~/.private.fish; and test ! -L ~/.private.fish; and test -O ~/.private.fish; and test -r ~/.private.fish
        source ~/.private.fish
    end
end
