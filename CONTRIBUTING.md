# Contributing

## Requirements

- Go 1.26+
- Node.js 22+ and pnpm 11 (frontend)
- Optional: Docker for image builds

## Before submitting

```bash
make vet
make test
make secret-scan   # gitleaks must be installed
```

Frontend changes must be rebuilt and committed together with the backend:

```bash
cd frontend && pnpm install --frozen-lockfile && pnpm run build
```

## Conventions

- Business logic lives in `internal/service/`.
- Generated files (`router.go`, `router_gen.go`, `biz/model/**`, `kitex_gen/**`)
  must not be hand-edited.
- Never commit real tokens, webhook URLs, private keys, or environment-specific
  hostnames. Use placeholders and environment variables.
- Add or update tests for behavior changes; `go test -race ./...` must pass.