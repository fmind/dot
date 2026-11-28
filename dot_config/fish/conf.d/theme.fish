# Docs: https://fishshell.com/docs/current/cmds/fish_config.html#theme-files
# Load the data-only fmind theme directly without spawning fish_config or cache files.
if status is-interactive; and test -f "$__fish_config_dir/themes/fmind.theme" -a -r "$__fish_config_dir/themes/fmind.theme"
    while read -l key val
        if string match -qr '^fish_(?:pager_)?color_[A-Za-z0-9_]+$' -- "$key"; and test -n "$val"
            set -g -- "$key" (string split -n ' ' -- "$val")
        end
    end <"$__fish_config_dir/themes/fmind.theme"
end
