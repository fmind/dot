# Docs: https://fishshell.com/docs/current/index.html

set -g fish_greeting ''

# Wrap coding-agent harnesses in all shells so `fish -c 'agy ...'` also uses dot-harness.
for harness in agy pi
    function $harness --wraps $harness --inherit-variable harness
        dot-harness $harness $argv
    end
end

function copilot --wraps copilot
    set -l inject_allow_all 1
    if set -q argv[1]
        switch $argv[1]
            case app login help init config update version workflow sessions memories plugin mcp skill instruction lsp sandbox completion -h --help -v --version
                set inject_allow_all 0
        end
    end
    for arg in $argv
        switch $arg
            case --allow-all --yolo --assisted-approval -h --help -v --version
                set inject_allow_all 0
                break
        end
    end
    if test $inject_allow_all -eq 1
        dot-harness copilot --allow-all $argv
    else
        dot-harness copilot $argv
    end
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
end

for file in ~/.public.fish ~/.private.fish
    if test -f $file -a ! -L $file -a -O $file -a -r $file
        source $file
    end
end
