# Docs: https://fishshell.com/docs/current/cmds/function.html
function copilot --description "Run copilot with mise shims first and no git, gh, or gcloud prompts"
    # Inside Zellij, let OSC 7501 own desktop alerts.
    if set -q ZELLIJ
        set -fx COPILOT_DISABLE_DESKTOP_NOTIFICATIONS 1
    end
    __dot_run_harness copilot $argv
end
