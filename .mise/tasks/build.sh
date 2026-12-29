#!/usr/bin/env bash
#MISE description="Build static dot Go binary"
#MISE sources=["dot/cmd/dot/**/*.go", "dot/internal/**/*.go", "dot/internal/**/*.json", "dot/go.mod", "dot/go.sum"]
#MISE outputs=["dot/dist/dot"]
set -euo pipefail

ver="$(env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY -u GIT_ALTERNATE_OBJECT_DIRECTORIES \
  git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || echo dev)"
ver="${ver#v}"
ver="${ver:-dev}"
ldflags="-s -w -X github.com/fmind/dot/dot/internal/buildinfo.Version=${ver}"

mkdir -p dot/dist
env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY -u GIT_ALTERNATE_OBJECT_DIRECTORIES \
  CGO_ENABLED=0 go -C dot build -trimpath -ldflags "${ldflags}" -o dist/dot ./cmd/dot
