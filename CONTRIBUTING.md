# Contributing

## Setup

1. Install Go 1.26+ and FFmpeg (`winget install GoLang.Go Gyan.FFmpeg`).
2. `go test ./...`

To run from source:

```powershell
go build -ldflags "-H windowsgui" -o bin\ldc.exe .\cmd\ldc
.\bin\ldc.exe
```

Tests:

```powershell
go test ./internal/...                  # unit tests
go test -v -timeout 10m ./tests/e2e     # streaming tests, needs FFmpeg
go test -v ./tests/ui                   # interface tests, needs Edge and FFmpeg
.\scripts\benchmark.ps1                 # resource measurements
```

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
