function __dot_prepare_candidates
    set -g __dot_last_candidates (_DOT_COMPLETE="$(commandline --cut-at-cursor --current-token)" dot (commandline --cut-at-cursor --current-process --tokens-expanded)[2..])
    set -q __dot_last_candidates[1]
end
complete --command dot --no-files --condition __dot_prepare_candidates --arguments '(printf "%s\n" $__dot_last_candidates)'
