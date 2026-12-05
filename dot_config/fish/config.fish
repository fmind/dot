# Docs: https://fishshell.com/docs/current/index.html

set -g fish_greeting ''

for file in ~/.public.fish ~/.private.fish
    if test -f $file -a ! -L $file -a -O $file -a -r $file
        source $file
    end
end
