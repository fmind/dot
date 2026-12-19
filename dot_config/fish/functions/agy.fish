# Docs: https://fishshell.com/docs/current/cmds/function.html
function agy --description "Run agy with mise shims first and no git, gh, or gcloud prompts"
    __dot_run_harness agy $argv
    set -l code $status
    if test "$ANTIGRAVITY_AGENT" != 1; and set -q ZELLIJ_SESSION_NAME; and set -q ZELLIJ_PANE_ID
        if string match -qr '^[A-Za-z0-9._-]+$' -- "$ZELLIJ_SESSION_NAME"
            and not contains -- "$ZELLIJ_SESSION_NAME" . ..
            and string match -qr '^[0-9]+$' -- "$ZELLIJ_PANE_ID"
            set -l cache_root "$XDG_CACHE_HOME"
            test -n "$cache_root"; or set cache_root "$HOME/.cache"
            set -l state_file "$cache_root/antigravity-cli/zellij-panes/$ZELLIJ_SESSION_NAME/$ZELLIJ_PANE_ID"
            if test -f "$state_file"
                set -l tokens (string split ' ' -- (string trim -- (cat "$state_file" 2>/dev/null)))
                set -l cid $tokens[-1]
                if string match -qr '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' -- "$cid"
                    printf 'idle %s\n' "$cid" >"$state_file" 2>/dev/null
                end
            end
            if command -q zellij
                command zellij action set-resurrect-command -p "terminal_$ZELLIJ_PANE_ID" --clear >/dev/null 2>&1
            end
        end
    end
    return $code
end
