# Docs: https://fishshell.com/docs/current/cmds/function.html
function gwt --description "Create a git worktree, inherit parent harness trust, and open a Zellij session"
    if test (count $argv) -lt 1 -o (count $argv) -gt 2
        echo "Usage: gwt <branch> [base]" >&2
        return 2
    end
    if contains -- "$argv[1]" -h --help
        echo "Usage: gwt <branch> [base]"
        return 0
    end
    if string match -q -- '-*' "$argv[1]"
        echo "Usage: gwt <branch> [base]" >&2
        return 2
    end

    set -l branch $argv[1]
    set -l base HEAD
    test (count $argv) -eq 2; and set base $argv[2]

    set -l porcelain (command git worktree list --porcelain 2>/dev/null)
    if test $status -ne 0 -o (count $porcelain) -eq 0
        echo "gwt: not inside a git repository" >&2
        return 1
    end
    set -l root ""
    for line in $porcelain
        if string match -q 'worktree *' -- "$line"
            set root (path resolve -- (string sub -s 10 -- "$line"))
            break
        end
    end
    if test -z "$root"
        echo "gwt: not inside a git repository" >&2
        return 1
    end

    set -l slug (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$branch" | string trim -c '-')
    if test -z "$slug"
        echo "gwt: invalid branch name: $branch" >&2
        return 2
    end

    set -l repo_name (path basename -- "$root")
    test "$root" = (path resolve -- "$HOME/.local/share/chezmoi"); and set repo_name dot
    set -l dest (path dirname -- "$root")"/$repo_name-$slug"
    if test -e "$dest"
        echo "gwt: destination already exists: $dest" >&2
        return 1
    end

    if command git -C "$root" show-ref --verify --quiet "refs/heads/$branch"
        command git -C "$root" worktree add -- "$dest" "$branch"; or return $status
    else
        command git -C "$root" worktree add -b "$branch" -- "$dest" "$base"; or return $status
    end

    set -l dot_bin "$HOME/.local/bin/dot"
    if not test -x "$dot_bin"
        echo "gwt: dot CLI not found; skipping auto-trust for $dest" >&2
    else if command "$dot_bin" trust --check "$root" >/dev/null 2>&1
        command "$dot_bin" trust "$dest"
    else
        echo "gwt: parent repo is not trusted (or trust check failed); skipping auto-trust for $dest" >&2
    end

    if set -q ZELLIJ
        set -l session_name (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$repo_name-$slug" | string trim -c '-')
        command zellij action switch-session --cwd "$dest" -- "$session_name"
    else
        cd -- "$dest"
        echo "Created worktree: $dest"
    end
end
