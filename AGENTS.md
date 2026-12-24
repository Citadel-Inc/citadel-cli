# citadel-cli — agent primer

LLMs: read this first. Humans: [HUMANS.md](HUMANS.md). Commits: [CONTRIBUTING.md](CONTRIBUTING.md).

## Repository shape

```
main.go              Cobra entry
cmd/                 Subcommands
internal/            apiclient, clicfg (XDG config), completion (cache), httpx,
                     mcpclient (go-sdk), mcptest, pager, pagination, selfhost, sseclient, term
specs/active|parked/ SDD specs
.github/workflows/   ci.yml, release.yml, codeql.yml, dependency-review.yml, scorecard.yml
Makefile             build / verify
```

Specs are edited directly. Releases on `v*` tags.

## Invariants

- Task bullets `- [ ]` / `- [x]`; priority headings only in `tasks.md`.
- Edit spec status, DTG stamps, and `tasks.md` checkboxes directly.
- Account security, avatar and privacy settings belong to the web settings panel: do not restore `account passkey` / `account device`, and no MFA recovery under `account`.

## Test conventions

`go test -race ./...` / `make verify`. Live tests env-gated; safe in CI when unset.
