# Contributing to Sophron

Thanks for helping! Bug reports, ideas, docs fixes and code are all welcome.

## Before you start

- **Bugs and ideas:** open an [issue](https://github.com/Shiva-2103/sophron/issues/new/choose). For a bigger change, open an issue first so we can agree on the approach before you write code.
- **Security problems:** don't open an issue; see [SECURITY.md](SECURITY.md).

## Run it locally

You need Go (the version in `go.mod`) and, for the lab, Docker and kind.

```bash
make test        # unit tests with the race detector
make lint        # gofmt, go vet, golangci-lint
make demo        # the dashboard on sample data: http://localhost:8090 (admin / demo-password-1)
make lab-up      # a kind cluster serving a small model, for the full loop
```

The dashboard is plain HTML, CSS and JavaScript in `internal/web/static/`, built into the binary. No build step: edit and reload `make demo`.

To run the browser test against the demo:

```bash
cd hack/ui-test && npm ci && npx playwright install chromium && node test.mjs
```

## Pull requests

- One change per pull request, with a short description of what and why.
- Add or update tests. CI runs lint, tests, govulncheck, CodeQL, the image build, a `helm install` on a fresh kind cluster, and the browser test; all must pass.
- Keep docs in step: the README for anything a user sees, `docs/` for design.
- Write commit messages that say what changed and why.

## Where things are

| Path | What |
|---|---|
| `cmd/collector` | The one binary: collector, rules, cost, fixes, API, dashboard |
| `internal/rules` | Detectors: what counts as a problem, and the fix for each |
| `internal/cost` | Prices, cost per model and per 1M tokens, savings |
| `internal/fixes` | Policy, approvals, applying fixes, audit log |
| `internal/web/static` | The dashboard |
| `charts/sophron` | The Helm chart |
| `lab/` | The kind lab and chaos scenarios |

By contributing you agree that your contribution is licensed under the [Apache License 2.0](LICENSE), and that you follow the [code of conduct](CODE_OF_CONDUCT.md).
