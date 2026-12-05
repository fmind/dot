# Docs: https://fishshell.com/docs/current/index.html
if status is-interactive
    abbr -a a agy
    abbr -a ac "agy --continue"
    abbr -a ahh "agy --model gemini-4-hydrogen --effort high"
    abbr -a ahl "agy --model gemini-4-hydrogen --effort low"
    abbr -a ahm "agy --model gemini-4-hydrogen --effort medium"
    abbr -a ahx "agy --model gemini-4-hydrogen --effort xhigh"
    abbr -a ai "agy --prompt-interactive"
    abbr -a anh "agy --model gemini-4-neon --effort high"
    abbr -a anl "agy --model gemini-4-neon --effort low"
    abbr -a anm "agy --model gemini-4-neon --effort medium"
    abbr -a anx "agy --model gemini-4-neon --effort xhigh"
    abbr -a ao "agy --model gemini-pro-orchestrator-neon"
    abbr -a ap "agy --print"
    abbr -a ar "agy --resume"
    abbr -a au "agy usage"
    abbr -a av agentsview
    abbr -a avs "agentsview serve"
    abbr -a avu "agentsview report usage daily"

    abbr -a b bat
    abbr -a bfs "bf status"
    abbr -a bfw "bf status --watch"
    abbr -a c gcloud
    abbr -a d docker
    abbr -a e exit
    abbr -a f fmind

    abbr -a g git
    abbr -a gl lazygit

    abbr -a h dot
    abbr -a ha "dot audit"
    abbr -a hc "dot context"
    abbr -a hd "dot doctor"
    abbr -a hh "dot doctor --headroom"
    abbr -a hl "dot login"
    abbr -a hp "dot pull"
    abbr -a hs "dot status --fetch --needs-attention"

    abbr -a i copilot
    abbr -a ic "copilot --continue"
    abbr -a ipr "copilot -p"
    abbr -a ir "copilot --resume"
    abbr -a j fd
    abbr -a k duckdb

    alias ls="lsd"
    abbr -a l "lsd --long --all"
    abbr -a la "lsd --all"
    abbr -a ll "lsd --long"
    abbr -a lt "lsd --tree"

    abbr -a m mise
    abbr -a mr "mise run"
    abbr -a n npm

    if test (uname -s) = Darwin
        abbr -a o open
    else
        alias open=xdg-open
        abbr -a o xdg-open
    end

    abbr -a p python3
    abbr -a pic "pi --continue"
    abbr -a pipr "pi --print"
    abbr -a pir "pi --resume"
    abbr -a q fzf

    # Truncate long lines on a terminal only; pipes and agents receive full matches.
    function rg --wraps rg
        if isatty stdout
            command rg --max-columns=150 --max-columns-preview $argv
        else
            command rg $argv
        end
    end
    abbr -a r rg

    abbr -a s ssh
    abbr -a t typst

    abbr -a u uv
    abbr -a uf "uv run --frozen"
    abbr -a ur "uv run"
    abbr -a ux uvx

    abbr -a v nvim
    abbr -a vd "nvim -d"
    abbr -a vi nvim

    abbr -a w zellij
    abbr -a wa "zellij a -bc"
    abbr -a wd "zellij d"
    abbr -a wk "zellij k"
    abbr -a x xh
    abbr -a y yazi
    # z:zoxide is defined by zoxide init in plugins.fish.
end
