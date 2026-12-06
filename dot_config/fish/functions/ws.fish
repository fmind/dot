# Docs: https://fishshell.com/docs/current/cmds/function.html
function ws --description "Fuzzy-switch to a Zellij session or recent zoxide directory"
    if not command -q fzf
        echo "ws: fzf is required" >&2
        return 1
    end

    set -l entries
    if command -q zellij
        for sess in (zellij list-sessions --no-formatting --short 2>/dev/null)
            test -n "$sess"; and set -a entries (printf '[session] %s\t%s\tsession' "$sess" "$sess")
        end
    end
    if command -q zoxide
        for dir in (zoxide query -l 2>/dev/null)
            test -d "$dir"; or continue
            set -l label (path basename -- "$dir")
            test "$dir" = "$HOME/.local/share/chezmoi"; and set label dot
            set -a entries (printf '[dir]     %s\t%s\tdir' "$label" "$dir")
        end
    end
    if test (count $entries) -eq 0
        echo "ws: no sessions or directories found" >&2
        return 1
    end

    set -l fzf_args --delimiter=\t --with-nth=1,2 --prompt="workspace> " --no-preview
    if test (count $argv) -gt 0
        set -a fzf_args --query=(string join ' ' -- $argv) --select-1 --exit-0
    end
    set -l picked (printf '%s\n' $entries | fzf $fzf_args)
    test -n "$picked"; or return 0

    set -l fields (string split \t -- "$picked")
    set -l target $fields[2]
    if test "$fields[3]" = session
        if set -q ZELLIJ
            command zellij action switch-session -- "$target"
        else if string match -q -- '-*' "$target"
            echo "ws: invalid session name: $target" >&2
            return 1
        else
            command zellij attach "$target"
        end
    else if set -q ZELLIJ
        set -l base (path basename -- "$target")
        test "$target" = "$HOME/.local/share/chezmoi"; and set base dot
        set -l session_name (string replace -ra '[^A-Za-z0-9._-]+' '-' -- "$base" | string trim -c '-')
        test -n "$session_name"; or set session_name workspace
        command zellij action switch-session --cwd "$target" -- "$session_name"
    else
        cd -- "$target"
    end
end
