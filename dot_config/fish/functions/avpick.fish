# Docs: https://fishshell.com/docs/current/cmds/function.html
function avpick --description "Fuzzy-search AgentsView sessions and resume in agy, pi, or copilot"
    for tool in agentsview fzf jq
        command -q $tool; or begin
            echo "avpick: $tool is required" >&2
            return 1
        end
    end

    set -l rows (command agentsview session list --limit 100 --include-source --json 2>/dev/null | command jq -r '
        (.sessions // [])[] | [
            ((.ended_at // .started_at // "")[0:16] | gsub("T"; " ")),
            (.agent // "?"),
            (.project // "-"),
            ((.display_name // .first_message // "") | gsub("[\t\r\n]+"; " ") | .[0:90]),
            (.id // ""), (.cwd // ""), (.file_path // "")
        ] | @tsv')
    test "$pipestatus" = "0 0"; or return 1
    if test (count $rows) -eq 0
        echo "avpick: no sessions found" >&2
        return 0
    end

    set -l fzf_args --delimiter=\t --with-nth=1,2,3,4 --prompt="sessions> " --no-preview
    if test (count $argv) -gt 0
        set -a fzf_args --query=(string join ' ' -- $argv)
    end
    set -l picked (printf '%s\n' $rows | fzf $fzf_args)
    test -n "$picked"; or return 0

    set -l fields (string split \t -- "$picked")
    set -l agent $fields[2]
    set -l native_id (string replace -r '^[^:]+:' '' -- "$fields[5]")
    set -l target_cwd "$PWD"
    test -n "$fields[6]" -a -d "$fields[6]"; and set target_cwd "$fields[6]"

    set -l resume_cmd
    switch "$agent"
        case antigravity-cli
            set resume_cmd agy --resume "$native_id"
        case pi
            set -l target "$native_id"
            test -n "$fields[7]" -a -f "$fields[7]"; and set target "$fields[7]"
            set resume_cmd pi --session "$target"
        case copilot
            set resume_cmd copilot --resume "$native_id"
        case '*'
            echo "avpick: cannot resume unsupported agent '$agent' ($fields[5])" >&2
            return 1
    end

    if set -q ZELLIJ
        set -l fish_cmd (string join ' ' -- (string escape -- $resume_cmd))
        command zellij action new-pane --close-on-exit --cwd "$target_cwd" -- fish -c "$fish_cmd"
    else
        cd -- "$target_cwd"
        $resume_cmd
    end
end
