# Docs: https://fishshell.com/docs/current/index.html
function eza --wraps eza
    command eza --icons=auto --group-directories-first --time-style=relative \
        --ignore-glob='.DS_Store|.git|.ipynb_checkpoints|.mypy_cache|.pytest_cache|.ruff_cache|.ty_cache|__pycache__' $argv
end
