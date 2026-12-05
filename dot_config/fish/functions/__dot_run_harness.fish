# Docs: https://fishshell.com/docs/current/cmds/function.html
# Shared launcher for coding-agent harnesses: strips mise installs/* entries and hook state so
# agent subshells re-resolve workspace pins via shims, and disables git/gh/gcloud prompts.
# Set DOT_HARNESS_EXEC=1 (used by systemd units) to replace fish via `exec` so MainPID stays on the harness.
function __dot_run_harness --description "Run an AI harness with mise shims first and non-interactive git/gh/gcloud"
    set -l tool $argv[1]
    set -l extra_env
    set -l idx 2
    while test $idx -le (count $argv)
        if test "$argv[$idx]" = --
            set idx (math $idx + 1)
            break
        end
        set -a extra_env $argv[$idx]
        set idx (math $idx + 1)
    end
    set -l tool_args
    if test $idx -le (count $argv)
        set tool_args $argv[$idx..-1]
    end

    set -l shims "$HOME/.local/share/mise/shims"
    set -l clean_path
    if test -d "$shims"
        set clean_path "$shims"
    end
    for entry in $PATH
        if test "$entry" = "$shims"; or string match -q "$HOME/.local/share/mise/installs/*" -- "$entry"
            continue
        end
        set -a clean_path "$entry"
    end
    set -l joined_path (string join : -- $clean_path)
    set -l bin (PATH="$joined_path" command -s "$tool"); or return 127
    set -l env_args \
        -u MISE_SHELL \
        -u __MISE_DIFF \
        -u __MISE_ORIG_PATH \
        -u __MISE_SESSION \
        -u __MISE_SHIM \
        -u __MISE_ENV_CACHE_KEY \
        PATH="$joined_path" \
        GIT_TERMINAL_PROMPT=0 \
        GH_PROMPT_DISABLED=1 \
        CLOUDSDK_CORE_DISABLE_PROMPTS=1 \
        $extra_env \
        "$bin" $tool_args
    if test "$DOT_HARNESS_EXEC" = 1
        exec env -u DOT_HARNESS_EXEC $env_args
    else
        command env $env_args
    end
end
