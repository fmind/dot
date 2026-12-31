---
name: dot-release
description: "Qualify, tag, deploy, and recover fmind/dot releases."
---

# Dot Release

Qualify `fmind/dot` and publish releases by pushing `main`, waiting for [ci.yml](../../../.github/workflows/ci.yml), pushing a signed annotated tag `vX.Y.Z`, and deploying `dot` locally.

Generic release rules live in [release guide](../../../skills/git-delivery/references/release.md). Run **Qualification** alone without committing, and run **Publish** only on `/dot-release` or an explicit release request.

## Qualification

1. **Review diff since last tag**: Run `git status --short` and `git fetch --tags origin`, and inspect `git diff <tag>` plus uncommitted edits (skipping lockfiles).
1. **Subreviews and tests**: Fan out read-only subreviews on large diffs and add regression tests for behavior fixes.
1. **Sync and gate**: Align docs and skills with live `--help`, `mise tasks`, and JSON schemas, then run `mise run format && mise run all`.
1. **Smoke-test checkout `dot`**: Check `--help` and run read-only smoke commands on `./dot/dist/dot` (use `go -C dot run ./cmd/dot` with `..` if skipping `build`).
1. **Check workstation state**: Run `mise run diff && mise run doctor`. Stop here on qualification-only runs.

```bash
./dot/dist/dot config --json && ./dot/dist/dot doctor
./dot/dist/dot context --project . --check && ./dot/dist/dot privacy .
./dot/dist/dot status && ./dot/dist/dot trust list
```

## Publish (`fmind/dot` delta)

- `dot` is a personal workstation CLI deployed from source (`mise run deploy`), so releases use plain signed annotated tags without GoReleaser archives.
- Push `main`, confirm CI is green on the target commit, push `vX.Y.Z`, and deploy `~/.local/bin/dot`.

```bash
git fetch --tags origin && mise run all
git push origin main
release_sha="$(git rev-parse HEAD)"
run_id="$(gh run list --commit "$release_sha" --workflow ci.yml --limit 1 --json databaseId --jq '.[0].databaseId')"
gh run watch "$run_id" --exit-status
git tag -s -m vX.Y.Z vX.Y.Z "$release_sha"
git push origin refs/tags/vX.Y.Z
git ls-remote --exit-code --tags origin "refs/tags/vX.Y.Z" "refs/tags/vX.Y.Z^{}"
mise run deploy && ~/.local/bin/dot --version && ~/.local/bin/dot config --json
```

## Gotchas & recovery

- **Single Trivy config source**: `secure` reads `skills/code-security/templates/trivy.yaml` directly, so never add a duplicate copy under `dot_config/`.
- **Scope Trivy suppressions**: Confirm versions first and log false positives in `.trivyignore` (or pass `--ignorefile .trivyignore.yaml` in `[tasks.secure]` if adding a YAML waiver with `statement` and `expired_at`).
- **Fix upstream tool breaks at source**: Update repo configs and skills rather than deployed copies when an upgraded CLI changes flags or completions.
- **Recovery**: Never move tags or force-push. Fix forward on `main` and cut the next tag.
- **Collisions and deploy**: Delete a local tag (`git tag -d <tag>`) only if it never reached remote, and retry `mise run deploy` on deploy failure.

## Documentation

- [git-delivery/release](../../../skills/git-delivery/references/release.md)
- [dot-development](../dot-development/SKILL.md)
- [dot-skills](../dot-skills/SKILL.md)
