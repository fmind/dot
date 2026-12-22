# macOS LaunchAgents

Check installed `man launchctl` and `man launchd.plist`, version the plist in its source repo, and deploy to `~/Library/LaunchAgents/`.

## Plist Contract

Generate templated plists via Python `plistlib` with a reverse-DNS `Label` (`dev.example.report`), absolute `WorkingDirectory`, and bounded log paths:

| Field                   | Contract                                                                                  |
| ----------------------- | ----------------------------------------------------------------------------------------- |
| `ProgramArguments`      | Literal arg array starting with an absolute executable (`~`, `$HOME`, globs never expand) |
| `EnvironmentVariables`  | Explicit non-secret env vars only (login shell is not inherited)                          |
| `StartCalendarInterval` | Explicit `Hour` and `Minute` for daily local-time runs                                    |

- Omit `KeepAlive` and `RunAtLoad` unless requested, and enforce runtime timeouts inside the app (`ExitTimeOut` is shutdown grace only).

## Lint and Load

```bash
plutil -lint "$HOME/Library/LaunchAgents/dev.example.report.plist"
# After authorization and deployment:
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/dev.example.report.plist"
launchctl print "gui/$(id -u)/dev.example.report"
```

## Verify and Unload

- **Existing labels**: Inspect labels before `bootstrap` (on macOS 13+, check Login Items & Extensions or run `sfltool dumpbtm` if BTM blocks it).
- **Manual test**: Test with `launchctl kickstart "gui/$(id -u)/dev.example.report"` and omit `-k` unless killing active runs.
- **Sleep behavior**: `StartCalendarInterval` coalesces wake-from-sleep misses only.
- **Cleanup**: Prove a real scheduled firing beyond `plutil` or `kickstart`, unload via `launchctl bootout`, and remove definitions in the owning repo.

## Documentation

- [Apple LaunchAgents](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html)
- [Apple scheduled jobs](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/ScheduledJobs.html)
