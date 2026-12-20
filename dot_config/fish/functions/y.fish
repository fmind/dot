# Docs: https://yazi-rs.github.io/docs/quick-start/#shell-wrapper
function y --description "Open Yazi and persist the last working directory on exit"
    set -l tmp (mktemp -t "yazi-cwd.XXXXXX")
    or return 1
    command yazi $argv --cwd-file="$tmp"
    set -l rc $status
    if read -z cwd <"$tmp"; and test -n "$cwd"; and test "$cwd" != "$PWD"; and test -d "$cwd"
        builtin cd -- "$cwd"
    end
    command rm -f -- "$tmp"
    return $rc
end
