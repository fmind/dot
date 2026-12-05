# Docs: https://fishshell.com/docs/current/cmds/function.html
function agy --description "Run agy with mise shims first and no git, gh, or gcloud prompts"
    __dot_run_harness agy -- $argv
end
