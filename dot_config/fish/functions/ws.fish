# Docs: https://fishshell.com/docs/current/cmds/function.html
function ws --description "Fuzzy-switch to a Zellij session or git workspace repository"
    if not command -q fzf
        echo "ws: fzf is required" >&2
        return 1
    end

    set -l entries
    set -l seen_paths

    # 1. Active Zellij sessions first for immediate switching.
    if command -q zellij
        for sess in (zellij list-sessions --no-formatting --short 2>/dev/null)
            test -n "$sess"; or continue
            set -a entries (printf '[session] %s\t%s\tsession' "$sess" "$sess")
        end
    end

    # 2. Collect workspace roots from ~/.config/dot.yaml (fallback ~/fmind) plus chezmoi source.
    set -l roots "$HOME/fmind"
    if test -r "$HOME/.config/dot.yaml"; and command -q yq
        set -l configured (yq -r '.pull.directories[]? // empty' "$HOME/.config/dot.yaml" 2>/dev/null)
        if test (count $configured) -gt 0
            set roots $configured
        end
    end

    set -l repo_dirs
    if test -d "$HOME/.local/share/chezmoi/.git"
        set -a repo_dirs "$HOME/.local/share/chezmoi"
    end
    for raw_root in $roots
        set -l root (string replace -r '^~(?=/|$)' "$HOME" -- "$raw_root")
        test -d "$root"; or continue
        if command -q fd
            for git_marker in (fd --hidden --no-ignore --max-depth 3 --glob '.git' -- "$root" 2>/dev/null)
                set -a repo_dirs (path dirname -- "$git_marker")
            end
        else if test -e "$root/.git"
            set -a repo_dirs "$root"
        end
    end

    for dir in $repo_dirs
        set -l resolved (path resolve -- "$dir" 2>/dev/null); or set resolved "$dir"
        if contains -- "$resolved" $seen_paths
            continue
        end
        set -a seen_paths "$resolved"
        set -l label (path basename -- "$resolved")
        if test "$resolved" = "$HOME/.local/share/chezmoi"
            set label dot
        end
        set -a entries (printf '[repo]    %s\t%s\trepo' "$label" "$resolved")
    end

    # 3. Recent zoxide directories not already listed.
    if command -q zoxide
        for dir in (zoxide query -l 2>/dev/null)
            test -d "$dir"; or continue
            set -l resolved (path resolve -- "$dir" 2>/dev/null); or set resolved "$dir"
            if contains -- "$resolved" $seen_paths
                continue
            end
            set -a seen_paths "$resolved"
            set -l label (path basename -- "$resolved")
            set -a entries (printf '[recent]  %s\t%s\trepo' "$label" "$resolved")
        end
    end

    if test (count $entries) -eq 0
        echo "ws: no sessions or workspaces found" >&2
        return 1
    end

    set -l fzf_args \
        --delimiter=\t \
        --with-nth=1,2 \
        --prompt="workspace> " \
        --header="Enter: switch/create Zellij session (or cd outside Zellij)" \
        --preview='if [ {3} = session ]; then printf "Active Zellij session: %s\n" {2}; else lsd --tree --depth 2 --icon=always --color=always -- {2} 2>/dev/null | head -n 60; fi'
    if test (count $argv) -gt 0
        set -a fzf_args --query=(string join ' ' -- $argv) --select-1 --exit-0
    end

    set -l picked (printf '%s\n' $entries | env SHELL=/bin/sh fzf $fzf_args)
    test -n "$picked"; or return 0

    set -l fields (string split \t -- "$picked")
    set -l target $fields[2]
    set -l kind $fields[3]

    if test "$kind" = session
        if set -q ZELLIJ
            command zellij action switch-session -- "$target"
        else
            command zellij attach -- "$target"
        end
        return $status
    end

    if set -q ZELLIJ
        set -l base (path basename -- "$target")
        if test "$target" = "$HOME/.local/share/chezmoi"
            set base dot
        end
        set -l session_name (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$base" | string trim -c '-')
        test -n "$session_name"; or set session_name workspace
        command zellij action switch-session --cwd "$target" -- "$session_name"
    else
        cd -- "$target"
    end
end
