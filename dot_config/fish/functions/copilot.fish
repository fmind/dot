# Docs: https://fishshell.com/docs/current/cmds/function.html
function copilot --description "Run copilot with mise shims first and no git, gh, or gcloud prompts"
    # Skip bash -l PATH re-sourcing so mise shims stay first; inside Zellij, let OSC 7501 own desktop alerts.
    set -l extra COPILOT_DISABLE_LOGIN_SHELL_ENV=1
    if set -q ZELLIJ
        set -a extra COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1
    end
    __dot_run_harness copilot $extra -- $argv
end
