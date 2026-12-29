# Docs: https://github.com/charmbracelet/vhs
# Copy ~/.agents/themes/vhs/fmind.tape as theme.tape before validation.
Require python3
Require ffmpeg
Output demo.gif
Set Shell bash
Set FontFamily "GoogleSansCode Nerd Font Mono"
Set FontSize 22
Set Width 1000
Set Height 420
Set TypingSpeed 35ms
Set Framerate 15
Set CursorBlink false
Set Margin 14
Set MarginFill "#F1F3F4"
Source theme.tape
Type `python3 -c 'print("Hello, Ada!")'`
Enter
Wait /Hello, Ada!/
Screenshot final.png
# Screenshot captures the next frame, so keep recording past the request.
Sleep 200ms
