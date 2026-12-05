# Docs: https://fishshell.com/docs/current/cmds/function.html
function gwt --description "Create a git worktree, trust it for harnesses, and open a Zellij session or tab"
    set -l harness ""
    set -l open_tab 0
    set -l positional

    for arg in $argv
        switch "$arg"
            case -h --help
                echo "Usage: gwt [--agy|--pi] [--tab] <branch> [base]"
                return 0
            case --agy
                set harness agy
            case --pi
                set harness pi
            case --tab
                set open_tab 1
            case '-*'
                echo "gwt: unknown option: $arg" >&2
                return 2
            case '*'
                set -a positional "$arg"
        end
    end

    if test (count $positional) -lt 1 -o (count $positional) -gt 2
        echo "Usage: gwt [--agy|--pi] [--tab] <branch> [base]" >&2
        return 2
    end

    set -l branch $positional[1]
    set -l base HEAD
    if test (count $positional) -eq 2
        set base $positional[2]
    end

    set -l root (command git rev-parse --show-toplevel 2>/dev/null)
    if test $status -ne 0 -o -z "$root"
        echo "gwt: not inside a git repository" >&2
        return 1
    end

    set -l slug (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$branch" | string trim -c '-')
    if test -z "$slug"
        echo "gwt: invalid branch name: $branch" >&2
        return 2
    end

    set -l repo_name (path basename -- "$root")
    set -l parent_dir (path dirname -- "$root")
    set -l dest "$parent_dir/$repo_name-$slug"
    if test -e "$dest"
        echo "gwt: destination already exists: $dest" >&2
        return 1
    end

    if command git -C "$root" show-ref --verify --quiet "refs/heads/$branch"
        command git -C "$root" worktree add -- "$dest" "$branch"; or return $status
    else
        command git -C "$root" worktree add -b "$branch" -- "$dest" "$base"; or return $status
    end

    if command -q dot
        command dot trust "$dest"
    end

    set -l session_name (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$repo_name-$slug" | string trim -c '-')
    if set -q ZELLIJ
        if test $open_tab -eq 1
            command zellij action new-tab --cwd "$dest" --name "$slug"
            if test -n "$harness"
                command zellij action new-pane --close-on-exit --cwd "$dest" -- fish -c "$harness"
            end
        else if test -n "$harness"
            set -l layout (printf 'layout { pane command="fish" { args "-c" "%s"; } }' "$harness")
            command zellij action switch-session --cwd "$dest" --layout-string "$layout" -- "$session_name"
        else
            command zellij action switch-session --cwd "$dest" -- "$session_name"
        end
    else
        cd -- "$dest"
        echo "Created worktree: $dest"
        if test -n "$harness"
            $harness
        end
    end
end
