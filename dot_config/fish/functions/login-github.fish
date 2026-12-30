# Docs: https://fishshell.com/docs/current/index.html
function login-github --description 'Ensure GitHub CLI OAuth login and required scopes'
    argparse f/force check 'grant=+' -- $argv
    or return 2

    if set -q GH_TOKEN; and test -n "$GH_TOKEN"
        echo "login-github: unset GH_TOKEN before interactive OAuth login" >&2
        return 1
    end
    if set -q GITHUB_TOKEN; and test -n "$GITHUB_TOKEN"
        echo "login-github: unset GITHUB_TOKEN before interactive OAuth login" >&2
        return 1
    end

    set -l required gist notifications project read:audit_log read:discussion read:enterprise \
        read:gpg_key read:org read:packages read:public_key read:ssh_signing_key read:user \
        repo user:email workflow
    set -l forbidden admin:enterprise manage_billing:enterprise manage_runners:enterprise
    set -l scopes $required

    for g in $_flag_grant
        if contains -- $g $forbidden
            echo "login-github: scope '$g' is forbidden by policy" >&2
            return 2
        end
        if not contains -- $g $scopes
            set -a scopes $g
        end
    end

    set -l raw (gh auth status --hostname github.com --json hosts 2>/dev/null)
    set -l active ""
    set -l granted
    if test $status -eq 0; and test -n "$raw"
        set active (printf '%s' "$raw" | jq -r '.hosts["github.com"][]? | select(.active == true and .state == "success") | .login // empty' | head -n 1)
        set granted (printf '%s' "$raw" | jq -r '.hosts["github.com"][]? | select(.active == true and .state == "success") | (.scopes // "") | split(",")[] | gsub("^[[:space:]]+|[[:space:]]+$"; "") | select(length > 0)')
    end

    set -l ready 0
    if test -n "$active"
        set ready 1
        for req in $scopes
            if not contains -- $req $granted
                set ready 0
                break
            end
        end
        for bad in $forbidden
            if contains -- $bad $granted
                set ready 0
                break
            end
        end
    end

    if set -q _flag_check
        if test $ready -eq 1
            echo "github: ready ($active)"
            return 0
        end
        echo "github: login needed (run login-github)" >&2
        return 1
    end

    if test $ready -eq 1; and not set -q _flag_force
        echo "GitHub is already authenticated ($active) with the required scopes." >&2
        return 0
    end

    set -l clip_flag
    if test -z "$SSH_CONNECTION$SSH_CLIENT$SSH_TTY"; or test -n "$DISPLAY$WAYLAND_DISPLAY"
        set clip_flag --clipboard
    end

    set -l scope_csv (string join ',' -- $scopes)
    set -l remove_csv (string join ',' -- $forbidden)

    if test -z "$active"
        gh auth login --hostname github.com --web --scopes $scope_csv $clip_flag
        return $status
    end
    gh auth refresh --hostname github.com --scopes $scope_csv --remove-scopes $remove_csv $clip_flag
end
