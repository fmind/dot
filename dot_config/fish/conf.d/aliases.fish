# Docs: https://fishshell.com/docs/current/index.html
if status is-interactive
    # a:agy
    abbr -a a agy
    abbr -a ac "agy --continue"
    abbr -a aeh "agy --model gemini-helium --effort high"
    abbr -a ael "agy --model gemini-helium --effort low"
    abbr -a aem "agy --model gemini-helium --effort medium"
    abbr -a aex "agy --model gemini-helium --effort xhigh"
    abbr -a ahh "agy --model gemini-4-hydrogen --effort high"
    abbr -a ahl "agy --model gemini-4-hydrogen --effort low"
    abbr -a ahm "agy --model gemini-4-hydrogen --effort medium"
    abbr -a ahx "agy --model gemini-4-hydrogen --effort xhigh"
    abbr -a ai "agy --prompt-interactive"
    abbr -a anh "agy --model gemini-4-neon --effort high"
    abbr -a anl "agy --model gemini-4-neon --effort low"
    abbr -a anm "agy --model gemini-4-neon --effort medium"
    abbr -a anx "agy --model gemini-4-neon --effort xhigh"
    abbr -a ao 'agy --model gemini-pro-orchestrator-neon --settings '\''{"orchestrator":{"planner":"Gemini Neon (High)","executor":"Gemini Helium (XHigh)"}}'\'''
    abbr -a ap "agy --print"
    abbr -a ar "agy --resume"
    abbr -a au "agy usage"
    abbr -a av "agy agentview"
    abbr -a avn "agy agentview --needs-you"
    # b:bat
    abbr -a b bat
    # c:gcloud
    abbr -a c gcloud
    abbr -a clog "dot login gcp"
    # d:docker
    abbr -a d docker
    # f:bf
    abbr -a f bf
    abbr -a fs "bf status"
    abbr -a fw "bf status --watch"
    # g:git
    abbr -a g git
    abbr -a gl lazygit
    # h:dot
    abbr -a h dot
    abbr -a hc "dot context"
    abbr -a hd "dot doctor"
    abbr -a hh "dot doctor --headroom"
    abbr -a hl "dot login"
    abbr -a hp "dot pull"
    abbr -a hs "dot status --fetch --needs-attention"
    abbr -a ht "dot trust"
    # i:pi, copilot
    abbr -a i pi
    abbr -a ic copilot
    abbr -a icc "copilot --continue"
    abbr -a icp "copilot -p"
    abbr -a icr "copilot --resume"
    abbr -a ii "pi --continue"
    abbr -a ipr "pi --print"
    abbr -a ir "pi --resume"
    # j:fd
    abbr -a j fd
    # k:duckdb
    abbr -a k duckdb
    # l:eza
    function eza --wraps eza
        command eza --icons=auto --group-directories-first --time-style=relative \
            --ignore-glob='.DS_Store|.git|.ipynb_checkpoints|.mypy_cache|.pytest_cache|.ruff_cache|.ty_cache|__pycache__' $argv
    end
    alias ls="eza"
    abbr -a l "eza --long --all"
    abbr -a la "eza --all"
    abbr -a lg "eza --long --git"
    abbr -a ll "eza --long"
    abbr -a lt "eza --tree"
    # m:mise
    abbr -a m mise
    abbr -a mr "mise run"
    # n:npm
    abbr -a n npm
    # o:open
    if test (uname -s) = Darwin
        abbr -a o open
    else
        alias open=xdg-open
        abbr -a o xdg-open
    end
    # p:python
    abbr -a p python3
    # q:fzf
    abbr -a q fzf
    # r:ripgrep
    # Truncate long lines on a terminal only; pipes and agents receive full matches.
    function rg --wraps rg
        if isatty stdout
            command rg --max-columns=150 --max-columns-preview $argv
        else
            command rg $argv
        end
    end
    abbr -a r rg
    # s:ssh
    abbr -a s ssh
    # t:typst
    abbr -a t typst
    # u:uv
    abbr -a u uv
    abbr -a uf "uv run --frozen"
    abbr -a ul "uv run --locked"
    abbr -a ur "uv run"
    abbr -a ux uvx
    # v:nvim
    abbr -a v nvim
    abbr -a vd "nvim -d"
    abbr -a vi nvim
    # w:zellij
    abbr -a w zellij
    abbr -a wa "zellij a -bc"
    abbr -a wd "zellij d"
    abbr -a wk "zellij k"
    # x:xh
    abbr -a x xh
    # y:yazi
    abbr -a y yazi
    # z:zoxide (defined by zoxide init in plugins.fish)
end
