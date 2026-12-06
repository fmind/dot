# Docs: https://fishshell.com/docs/current/cmds/function.html
function __dot_palette --description "Floating Zellij command palette for harnesses, workspaces, secrets, and review"
    if not command -q fzf
        echo "__dot_palette: fzf is required" >&2
        return 1
    end

    set -l items \
        "repo	Switch or create repo session (ws)" \
        "sessions	Search past agent sessions (avpick)" \
        "secret	Set or update a scoped secret (with-secret --set)" \
        "pi	Launch Pi in a new pane" \
        "agy	Launch Antigravity in a new pane" \
        "worktree	Create git worktree + trust + Zellij session (gwt)" \
        "diff	Side-by-side Neovim directory diff (git dt)" \
        "scratch	Floating Neovim scratch/review buffer" \
        "status	Check workspace repo status (dot status)" \
        "usage	Check agy quota and AgentsView 7d usage"

    set -l picked (printf '%s\n' $items | fzf \
        --delimiter=\t \
        --with-nth=1,2 \
        --prompt="dot> " \
        --header="Enter: run action · Esc: close" \
        --height=100% \
        --no-preview)
    test -n "$picked"; or return 0

    set -l action (string split \t -- "$picked")[1]
    switch "$action"
        case repo
            ws
        case sessions
            avpick
        case secret
            set -l existing
            if test -d "$HOME/.config/dot/secrets"
                for path in "$HOME/.config/dot/secrets"/*
                    test -f "$path"; or continue
                    set -a existing (path basename -- "$path")
                end
            end
            set -l raw
            if test (count $existing) -gt 0
                set raw (printf '%s\n' $existing | fzf \
                    --print-query \
                    --prompt="secret NAME> " \
                    --header="Pick an existing key or type a new UPPER_CASE name" \
                    --height=100% \
                    --no-preview)
            else
                set raw (fzf \
                    --print-query \
                    --prompt="secret NAME> " \
                    --header="Pick an existing key or type a new UPPER_CASE name" \
                    --height=100% \
                    --no-preview </dev/null)
            end
            set -l rc $status
            test $rc -eq 0 -o $rc -eq 1; or return 0
            set -l secret_name ""
            if test (count $raw) -ge 2; and test -n "$raw[2]"
                set secret_name $raw[2]
            else if test (count $raw) -ge 1
                set secret_name $raw[1]
            end
            set secret_name (string trim -- "$secret_name")
            test -n "$secret_name"; or return 0
            if not with-secret --set "$secret_name"
                read -n 1 -P "Press any key to close..." _
            end
        case pi
            if set -q ZELLIJ
                command zellij action new-pane --close-on-exit -- fish -c pi
            else
                pi
            end
        case agy
            if set -q ZELLIJ
                command zellij action new-pane --close-on-exit -- fish -c agy
            else
                agy
            end
        case worktree
            read -P "Branch name (e.g. feat/topic): " branch
            set branch (string trim -- "$branch")
            test -n "$branch"; or return 0
            if not gwt "$branch"
                read -n 1 -P "Press any key to close..." _
            end
        case diff
            if not command git dt
                read -n 1 -P "Press any key to close..." _
            end
        case scratch
            command nvim -c 'setlocal buftype=nofile bufhidden=wipe noswapfile filetype=markdown'
        case status
            dot status --fetch --needs-attention
            echo ""
            read -n 1 -P "Press any key to close..." _
        case usage
            if command -q agy
                agy usage
                echo ""
            end
            if command -q agentsview
                agentsview report usage daily --since 7d
                echo ""
            end
            read -n 1 -P "Press any key to close..." _
    end
end
