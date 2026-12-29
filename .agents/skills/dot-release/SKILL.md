---
name: dot-release
description: "Qualify, publish, verify, and recover fmind/dot releases."
---

# Dot Release

Qualify `fmind/dot` and publish releases by pushing `main` and a signed annotated tag `vX.Y.Z` so [cd.yml](../../../.github/workflows/cd.yml) gates, publishes, and attests the tagged commit.

Generic release rules live in [release guide](../../../skills/git-delivery/references/release/GUIDE.md). Run **Qualification** alone without committing, and run **Publish** only on `/dot-release` or an explicit release request.

## Qualification

1. **Review diff since last tag**: Run `git status --short` and `git fetch --tags origin`, and inspect `git diff <tag>` plus uncommitted edits (skipping lockfiles).
1. **Subreviews and tests**: Fan out read-only subreviews on large diffs and add regression tests for behavior fixes.
1. **Sync and gate**: Align docs and skills with live `--help`, `mise tasks`, and JSON schemas, then run `mise run format && mise run all && mise run check:completions`.
1. **Smoke-test checkout `dot`**: Check `--help` and run read-only smoke commands on `./dot/dist/dot` (use `go -C dot run ./cmd/dot` with `..` if skipping `build`).
1. **Check workstation state**: Run `mise run diff && mise run doctor` (`STALE` on installed `dot` is expected before deploy). Stop here on qualification-only runs.

```bash
./dot/dist/dot config --json && ./dot/dist/dot doctor && ./dot/dist/dot doctor --headroom
./dot/dist/dot context --project . --check && ./dot/dist/dot privacy .
./dot/dist/dot status && ./dot/dist/dot sync --source . --check
```

## Publish (`fmind/dot` delta)

- Unlike generic push-`main`, wait-for-CI, then-tag releases, `fmind/dot` pushes `main` and the signed annotated tag together.
- `cd.yml` then gates Linux and macOS CI on the tagged commit itself, uploads draft archives (`dot`), attests `dist/checksums.txt`, and publishes.

```bash
git fetch --tags origin && mise run all && goreleaser release --snapshot --clean
git push origin main
release_sha="$(git rev-parse HEAD)"
git tag -s -m vX.Y.Z vX.Y.Z "$release_sha"
git push origin refs/tags/vX.Y.Z
gh run list --workflow cd.yml --branch vX.Y.Z
gh run watch <run-id> --exit-status
git ls-remote --exit-code --tags origin "refs/tags/vX.Y.Z" "refs/tags/vX.Y.Z^{}"
gh release view vX.Y.Z
mise run deploy && ~/.local/bin/dot --version && ~/.local/bin/dot secret list --json
```

## Gotchas & Recovery

- **Single Trivy config source**: `secure` reads `skills/code-security/references/trivy/templates/trivy.yaml` directly, so never add a duplicate copy under `dot_config/`.
- **Scope Trivy suppressions**: Confirm versions first and log false positives in `.trivyignore.yaml` with `statement` and `expired_at`.
- **Fix upstream tool breaks at source**: Update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.
- **Recovery**: Never move tags or force-push. Failed CD publishes no release, so fix forward on `main` and cut the next tag.
- **Collisions and deploy**: Delete a local tag (`git tag -d <tag>`) only if it never reached remote, and retry `mise run deploy` on deploy failure.

## Documentation

- [release guide](../../../skills/git-delivery/references/release/GUIDE.md)
- [smoke](../../../skills/engineering/references/smoke.md)
- [dot-development](../dot-development/SKILL.md)
- [dot-skills](../dot-skills/SKILL.md)
