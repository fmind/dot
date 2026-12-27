# Docs: https://fishshell.com/docs/current/index.html
if status is-interactive
    # a:agy
    abbr -a a agy
    abbr -a aag "agy agents"
    abbr -a ac "agy --continue"
    abbr -a acl "agy conversations clean --dry-run --older-than 14d"
    abbr -a ag "agy --resume"
    abbr -a ahh "agy --model gemini-helium --effort high"
    abbr -a ahl "agy --model gemini-helium --effort low"
    abbr -a ahm "agy --model gemini-helium --effort medium"
    abbr -a ahx "agy --model gemini-helium --effort xhigh"
    abbr -a ai "agy --prompt-interactive"
    abbr -a am "agy models"
    abbr -a anh "agy --model gemini-4-neon --effort high"
    abbr -a anl "agy --model gemini-4-neon --effort low"
    abbr -a anm "agy --model gemini-4-neon --effort medium"
    abbr -a anx "agy --model gemini-4-neon --effort xhigh"
    abbr -a ao "agy --model gemini-pro-orchestrator-neon"
    abbr -a ap "agy --print"
    abbr -a apl "agy --mode=plan"
    abbr -a au "agy usage"
    abbr -a av "agy agentview"
    # b:bat
    abbr -a b bat
    # c:gcloud
    abbr -a c gcloud
    abbr -a clog "dot login gcp"
    # d:docker
    abbr -a d docker
    # e:zellij
    abbr -a e zellij
    abbr -a ea "zellij a -c"
    abbr -a ed "zellij d"
    abbr -a ek "zellij k"
    # f:bf
    abbr -a f bf
    abbr -a fs "bf status"
    abbr -a fw "bf watch"
    # g:git
    abbr -a g git
    abbr -a gl lazygit
    # go:go
    abbr -a gob "go build"
    abbr -a gof "go fix ./..."
    abbr -a gom "go mod tidy"
    abbr -a gor "go run"
    abbr -a gos "go test ./..."
    abbr -a got "go tool"
    abbr -a gov "mise run vuln"
    abbr -a goz gotestsum
    # h:dot
    abbr -a h dot
    abbr -a hc "dot context"
    abbr -a hck "dot check"
    abbr -a hdc "dot doctor"
    abbr -a hdd "dot doctor --deep"
    abbr -a hdh "dot doctor --headroom"
    abbr -a hl "dot login"
    abbr -a hlg "dot login github"
    abbr -a hlw "dot login workspace"
    abbr -a hp "dot pull"
    abbr -a hpr "dot privacy"
    abbr -a hr "dot review"
    abbr -a hs "dot status"
    abbr -a hse "dot secret"
    abbr -a hsf "dot status --fetch --quiet"
    abbr -a hsy "dot sync"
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
    # l:eza (wrapper lazy-loaded from functions/eza.fish)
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
    if test -d /System/Library/CoreServices
        abbr -a o open
    else if command -q xdg-open
        alias open=xdg-open
        abbr -a o xdg-open
    end
    # p:python
    abbr -a p python3
    # q:fzf
    abbr -a q fzf
    # r:ripgrep
    abbr -a r rg
    # s:ssh
    abbr -a s ssh
    # t:typst
    abbr -a t typst
    # u:uv
    abbr -a u uv
    abbr -a uf "uv run --frozen"
    abbr -a ur "uv run"
    abbr -a uvl "uv run --locked"
    abbr -a ux uvx
    # v:nvim
    abbr -a v nvim
    abbr -a vd "nvim -d"
    abbr -a vi nvim
    # w:witr
    abbr -a wt witr
    # x:xh
    abbr -a x xh
    # y:yazi
    abbr -a y yazi
    # z:zoxide (defined by zoxide init in config.fish)
end
