# Docs: https://fishshell.com/docs/current/cmds/function.html
function avpick --description "Fuzzy-search AgentsView sessions across agy, pi, and copilot and resume or inspect"
    for tool in agentsview fzf jq
        if not command -q $tool
            echo "avpick: $tool is required" >&2
            return 1
        end
    end

    set -l rows
    if test (count $argv) -gt 0
        set -l query (string join ' ' -- $argv)
        set rows (command agentsview session search "$query" --limit 80 --json 2>/dev/null | command jq -r '
            (.matches // [])
            | unique_by(.session_id)
            | .[]
            | [
                ((.timestamp // "")[0:16] | gsub("T"; " ")),
                (.agent // "?"),
                (.project // "-"),
                ((.display_name // .snippet // "") | gsub("[\t\r\n]+"; " ") | .[0:90]),
                (.session_id // ""),
                "",
                ""
              ]
            | @tsv
        ')
    else
        set rows (command agentsview session list --limit 100 --include-source --json 2>/dev/null | command jq -r '
            (.sessions // [])
            | .[]
            | [
                ((.ended_at // .started_at // "")[0:16] | gsub("T"; " ")),
                (.agent // "?"),
                (.project // "-"),
                ((.display_name // .first_message // "") | gsub("[\t\r\n]+"; " ") | .[0:90]),
                (.id // ""),
                (.cwd // ""),
                (.file_path // "")
              ]
            | @tsv
        ')
    end

    if test (count $rows) -eq 0
        echo "avpick: no matching sessions found" >&2
        return 0
    end

    set -l preview_cmd 'agentsview session messages {5} --direction desc --limit 8 --role user,assistant --json 2>/dev/null | jq -r "(.messages // []) | reverse | .[] | \"### \" + (.role // \"?\") + \" (#\" + ((.ordinal // 0) | tostring) + \")\n\" + ((.content // \"\") | .[0:600]) + \"\n\""'
    set -l selection (printf '%s\n' $rows | env SHELL=/bin/sh fzf \
        --delimiter=\t \
        --with-nth=1,2,3,4 \
        --prompt="sessions> " \
        --header="Enter: resume · Ctrl-V: view transcript · Ctrl-Y: copy ID" \
        --expect=ctrl-v,ctrl-y \
        --preview="$preview_cmd" \
        --preview-window="down:55%:wrap")
    test (count $selection) -ge 2; or return 0

    set -l key $selection[1]
    set -l fields (string split \t -- "$selection[2]")
    set -l agent $fields[2]
    set -l full_id $fields[5]
    set -l session_cwd $fields[6]
    set -l file_path $fields[7]
    test -n "$full_id"; or return 0

    if test -z "$session_cwd" -o -z "$file_path"
        set -l meta (command agentsview session get "$full_id" --json 2>/dev/null)
        if test -n "$meta"
            test -n "$session_cwd"; or set session_cwd (printf '%s' "$meta" | command jq -r '.cwd // ""')
            test -n "$file_path"; or set file_path (printf '%s' "$meta" | command jq -r '.file_path // ""')
        end
    end

    if test "$key" = ctrl-y
        set -l copy_py "$HOME/.agents/skills/clipboard/scripts/copy.py"
        if test -f "$copy_py"
            printf '%s' "$full_id" | python3 -I "$copy_py"
        else
            printf '%s\n' "$full_id"
        end
        return $status
    end

    if test "$key" = ctrl-v
        command agentsview session messages "$full_id" --limit 60 --role user,assistant --json 2>/dev/null \
            | command jq -r '(.messages // []) | .[] | "### " + (.role // "?") + " (#" + ((.ordinal // 0) | tostring) + ")\n" + (.content // "") + "\n"' \
            | bat --language=markdown --paging=always
        return $status
    end

    # Strip "<agent>:" prefix to obtain the native harness conversation ID.
    set -l native_id (string replace -r '^[^:]+:' '' -- "$full_id")
    set -l target_cwd "$PWD"
    if test -n "$session_cwd" -a -d "$session_cwd"
        set target_cwd "$session_cwd"
    end

    set -l resume_cmd
    switch "$agent"
        case antigravity-cli
            set resume_cmd agy --resume "$native_id"
        case pi
            if test -n "$file_path" -a -f "$file_path"
                set resume_cmd pi --session "$file_path"
            else
                set resume_cmd pi --session "$native_id"
            end
        case copilot
            set resume_cmd copilot --resume "$native_id"
        case '*'
            command agentsview session messages "$full_id" --direction desc --limit 30 --role user,assistant --json 2>/dev/null \
                | command jq -r '(.messages // []) | reverse | .[] | "### " + (.role // "?") + "\n" + (.content // "") + "\n"' \
                | bat --language=markdown --paging=always
            return $status
    end

    if set -q ZELLIJ
        set -l fish_cmd (string join ' ' -- (string escape -- $resume_cmd))
        command zellij action new-pane --close-on-exit --cwd "$target_cwd" -- fish -c "$fish_cmd"
    else
        cd -- "$target_cwd"
        $resume_cmd
    end
end
