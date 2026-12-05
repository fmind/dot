# Docs: https://fishshell.com/docs/current/cmds/function.html
function pi --description "Run pi with mise shims first and no git, gh, or gcloud prompts"
    __dot_run_harness pi -- $argv
end
