# Docs: https://docs.docker.com/build/building/context/#dockerignore-files
# Strict allowlist: only Go module manifests, production packages, embedded UI/SQL assets, and migrations enter the build context.
*
!*.go
!cmd/
!cmd/**
!go.mod
!go.sum
!internal/
!internal/**
!migrations/
!migrations/**
!pkg/
!pkg/**
!sql/
!sql/**
!static/
!static/**
!templates/
!templates/**
!web/
!web/**
**/*_test.go
