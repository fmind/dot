---
name: scheduled-jobs
description: "Schedule/debug local jobs via systemd timers, launchd."
---

# Scheduled Jobs

Schedule bounded commands via native user schedulers and verify triggered runs.

[python/script](../../../python/references/script/GUIDE.md) owns scripts, and [mise](../../../mise/SKILL.md) owns tasks.

## Workflow

### 1. Pick the native scheduler

- Choose [Linux user timers](references/linux.md) or [macOS LaunchAgents](references/macos.md).
- Keep existing project schedulers unless migrating, and leave harness-native schedules to host skills.

### 2. Version definitions in the owning repo

- Invoke an absolute executable path with locked dependencies and a single-writer lock.
- Enable the timer or agent only after the user approves the schedule and recurring effects.

### 3. Prove a real timer-triggered run

- Verify both the scheduled trigger and its actual application outcome, since manual runs or enabled units alone are partial proof.

## Gotchas

- **Stay in user space**: Never use `sudo`, system units, or `loginctl enable-linger` unasked, and note if requested availability exceeds logged-in sessions.
- **Handle missed or timed-out runs explicitly**: Choose skip vs coalesce deliberately and reconcile current state before re-running mutations.

## Documentation

- [systemd timers](https://www.freedesktop.org/software/systemd/man/latest/systemd.timer.html)
- [systemd services](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html)
- [Apple LaunchAgents](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html)
- [Apple scheduled jobs](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/ScheduledJobs.html)
- Companion skills: [python/script](../../../python/references/script/GUIDE.md), [mise](../../../mise/SKILL.md), [dot-cli](../../SKILL.md).
