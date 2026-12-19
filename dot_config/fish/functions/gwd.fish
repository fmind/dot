# Docs: https://fishshell.com/docs/current/cmds/function.html
function gwd --description "Remove a linked git worktree, prune its pane cache, and delete its Zellij session"
    set -l force_args
    set -l targets
    for arg in $argv
        switch $arg
            case -h --help
                echo "Usage: gwd [-f|--force] [worktree-or-branch]"
                return 0
            case -f --force
                set force_args --force
            case '-*'
                echo "Usage: gwd [-f|--force] [worktree-or-branch]" >&2
                return 2
            case '*'
                set -a targets $arg
        end
    end
    if test (count $targets) -gt 1
        echo "Usage: gwd [-f|--force] [worktree-or-branch]" >&2
        return 2
    end

    set -l porcelain (command git worktree list --porcelain 2>/dev/null)
    if test $status -ne 0 -o (count $porcelain) -eq 0
        echo "gwd: not inside a git repository" >&2
        return 1
    end

    set -l wt_paths
    set -l wt_branches
    set -l cur_path ""
    set -l cur_branch ""
    for line in $porcelain
        if string match -q 'worktree *' -- "$line"
            if test -n "$cur_path"
                set -a wt_paths "$cur_path"
                set -a wt_branches "$cur_branch"
            end
            set cur_path (string sub -s 10 -- "$line")
            set cur_branch ""
        else if string match -q 'branch refs/heads/*' -- "$line"
            set cur_branch (string sub -s 19 -- "$line")
        end
    end
    if test -n "$cur_path"
        set -a wt_paths "$cur_path"
        set -a wt_branches "$cur_branch"
    end

    set -l main_root (path resolve -- "$wt_paths[1]")
    set -l main_name (path basename -- "$main_root")
    set -l linked_paths
    set -l linked_branches
    if test (count $wt_paths) -ge 2
        for i in (seq 2 (count $wt_paths))
            set -a linked_paths (path resolve -- "$wt_paths[$i]")
            set -a linked_branches "$wt_branches[$i]"
        end
    end

    set -l target_wt ""
    if test (count $targets) -eq 1
        set -l arg $targets[1]
        set -l resolved_arg (path resolve -- "$arg" 2>/dev/null)
        if test "$resolved_arg" = "$main_root"
            echo "gwd: refusing to remove main worktree: $main_root" >&2
            return 1
        end
        set -l slug (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$arg" | string trim -c '-')
        for i in (seq (count $linked_paths))
            set -l p $linked_paths[$i]
            set -l b $linked_branches[$i]
            set -l base (path basename -- "$p")
            if test "$resolved_arg" = "$p"; or test "$arg" = "$base"; or test "$arg" = "$b"; or test "$main_name-$slug" = "$base"
                set target_wt "$p"
                break
            end
        end
        if test -z "$target_wt"
            echo "gwd: linked worktree not found: $arg" >&2
            return 1
        end
    else
        set -l cur_root (path resolve -- (command git rev-parse --show-toplevel 2>/dev/null))
        if test "$cur_root" != "$main_root"
            set target_wt "$cur_root"
        else if test (count $linked_paths) -eq 0
            echo "gwd: no linked worktrees found" >&2
            return 1
        else if command -q fzf
            set -l entries
            for i in (seq (count $linked_paths))
                set -a entries (printf '%s\t%s' "$linked_branches[$i]" "$linked_paths[$i]")
            end
            set -l picked (printf '%s\n' $entries | fzf --delimiter=\t --with-nth=1,2 --prompt="remove worktree> " --select-1 --exit-0)
            test -n "$picked"; or return 0
            set -l fields (string split \t -- "$picked")
            set target_wt $fields[2]
        else
            echo "gwd: specify a worktree or branch to remove" >&2
            return 2
        end
    end

    set -l pwd_phys (path resolve -- (pwd -P))
    if test "$pwd_phys" = "$target_wt"; or string match -q "$target_wt/*" -- "$pwd_phys"
        cd -- "$main_root"; or return $status
    end

    command git -C "$main_root" worktree remove $force_args -- "$target_wt"; or return $status
    command git -C "$main_root" worktree prune >/dev/null 2>&1

    set -l wt_session (string replace -ra '[^A-Za-z0-9._-]+' '-' -- (path basename -- "$target_wt") | string trim -c '-')
    set -l main_session (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$main_name" | string trim -c '-')
    if string match -qr '^[A-Za-z0-9._-]+$' -- "$wt_session"; and not contains -- "$wt_session" . ..
        set -l cache_root "$XDG_CACHE_HOME"
        test -n "$cache_root"; or set cache_root "$HOME/.cache"
        rm -rf -- "$cache_root/antigravity-cli/zellij-panes/$wt_session"
        if command -q zellij
            if set -q ZELLIJ; and test "$ZELLIJ_SESSION_NAME" = "$wt_session"
                command zellij action switch-session --cwd "$main_root" -- "$main_session"
            end
            command zellij delete-session --force "$wt_session" >/dev/null 2>&1; or true
        end
    end
end
