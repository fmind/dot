# Docs: https://fishshell.com/docs/current/index.html
function eza --wraps eza
    set -l ignore \
        '.*_cache' \
        .DS_Store \
        .git \
        .ipynb_checkpoints \
        __pycache__
    command eza --icons=auto --group-directories-first --time-style=relative \
        --ignore-glob=(string join '|' -- $ignore) $argv
end
