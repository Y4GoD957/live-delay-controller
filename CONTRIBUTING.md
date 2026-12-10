# Contributing

## Setup

1. Install Go 1.26+ and FFmpeg (`winget install GoLang.Go Gyan.FFmpeg`).
2. `go test ./...`

## Workflow

- Branch from `develop` (`feature/<topic>` or `fix/<topic>`).
- One logical change per commit, using
  [Conventional Commits](https://www.conventionalcommits.org/):
  `type(scope): summary`.
- Merge only with tests passing, preserving the individual commits.

## Before committing

```
gofmt -l .
go vet ./...
go test ./...
```

Check the diff for credentials. Never commit stream keys, tokens, logs or
recorded media.
