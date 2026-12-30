# Docs: https://docs.docker.com/build/building/context/#dockerignore-files
# Strict allowlist: only Go module manifests, production packages, embedded UI/SQL assets, and migrations enter the build context.
*
!go.mod
!go.sum
!*.go
!cmd/
!cmd/**
!internal/
!internal/**
!pkg/
!pkg/**
!templates/
!templates/**
!static/
!static/**
!web/
!web/**
!migrations/
!migrations/**
!sql/
!sql/**
**/*_test.go
