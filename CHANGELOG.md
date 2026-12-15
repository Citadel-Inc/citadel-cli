# Changelog

All notable changes to `citadel-cli` are documented here.

## [Unreleased]

## [0.7.0] - 2026-12-15

### Removed

- **BREAKING:** `repo webhook list` and `namespace webhook list` no longer take `--limit`, `--cursor` or `--all`. Migration: drop these flags from scripts. The endpoint is unpaginated and returns every webhook in one response, and the cursor was never sent.

### Fixed

- List commands no longer reject `--cursor` values the server issued. `pr list`, `issue list` and `kg` failed before sending because the CLI checked cursors against one codec. Cursors are now passed through as the server gave them.

### Added

- `provenance` fetches and verifies signed change-provenance reports for a pull request, commit range, or date range.
- `workload login` signs in as a server-side workload (OIDC token file or ambient AWS credentials) with no developer login.

## [0.5.0] - 2026-11-05

### Changed

- Hook sessions send git credentials with the first request, so a clone or push skips the 401 round trip.
- The CLI verifies a server against the root that vouched for it in the last 24 hours, which skips loading the system certificate store on each run. Hostname, chain and expiry are still checked on every connection.

### Fixed

- Git over SSH on a port other than 22 works through the session wrapper.
- An expired login token renews through the stored login instead of being dropped.

### Added

- `login` names the server before anything is sent.

## [0.3.0] and [0.4.0]

### Fixed

- Cursor hook sessions record `client: cursor` and a `cursor-<hostname>` agent, not `claude-code`.
- `citadel-cli` in a Cursor shell acts as the agent session instead of the stored login.
- `hook install --client cursor --scope project` writes a `.cursor/cli.json` Cursor accepts. Without `permissions.deny` Cursor refused to start in that workspace; re-running install repairs an existing file.
- `hook install --client cursor` writes the `kg` allow rule where Cursor reads it when `CURSOR_CONFIG_DIR` or `XDG_CONFIG_HOME` is set.
- Parallel Cursor sessions in one repository keep their own HTTPS identity: a push no longer uses another session's credential helper, or loses it when that session ends.

### Removed

- `self-host telemetry`: the switch had no sender. The CLI sends no telemetry.

### Added

- `doctor` and `hook install` print the server in use and where the setting came from, so an unconfigured self-host machine sees it is on the hosted default.
- Added `hook install`/`uninstall` and the `session-start`, `renew` and `session-end` hooks, which give each Claude Code session in a src.land repo its own agent identity, ephemeral SSH key and short-lived token.
- `hook session-start` now registers a host-scoped git credential helper (`hook git-credential`) for `https://` origins, so hook sessions clone and push over Smart HTTP with the session token and no prompt.
- `hook` sessions use host-scoped SSH (`hook git-ssh`): the session key is offered only to Citadel hosts, so SSH git to other hosts keeps working.
- `hook install --scopes` sets the session scopes (now including `pulls:*` and `issues:*` by default), and `--require` denies `git push` to a Citadel host while no live agent session exists.
- `hook renew` reissues an expired session on a new key (written over the old key file, so `GIT_SSH_COMMAND` keeps working) and the same scopes; CLI calls in the session read the current token from session state.
- `auth login` now requests `sessions:write` for the stored token, which hook sessions need. Tokens from earlier logins get a clear "run `citadel-cli auth login` again" message from `hook session-start`.
- `hook install --client cursor` registers the same session lifecycle in Cursor's `hooks.json` (`sessionStart`, `preToolUse`, `sessionEnd`; user `~/.cursor/hooks.json` or project `.cursor/hooks.json`), per <https://cursor.com/docs/hooks>. Because Cursor does not pass `sessionStart`'s `env` to the agent's shell, the hook also sets the repo-local `core.sshCommand` and credential helper at session start and removes them at session end. `preToolUse` also rewrites git `Shell` commands to set the session's `GIT_SSH_COMMAND`, because Cursor's sandbox sets its own, which outranks `core.sshCommand`; plain `http://` loopback remotes get the credential helper too.
- `auth git` opens an 8-hour human SSH session for you (fresh key, your own grants) and sets `core.sshCommand` to the host-scoped `hook git-ssh` wrapper, for organizations that require session credentials for pushes. It needs the refresh token from `auth login`.
- A revoked session (renew returns 410 `session_revoked`) is not reissued: the hook removes its key and token, warns, and stays revoked for the rest of that Claude Code session. A new Claude Code session starts fresh.

## [0.2.0] - 2026-09-21

### Added

- Added webhook delivery ID shell completion for `get`/`redeliver`, and
  `--offset` on deliveries list (first page only) with docs.
- Added webhook delivery management: `repo`/`namespace webhook deliveries`
  `list`/`get`/`redeliver` with filters, pagination, dry-run, and docs.
- Added `make install` for the binary and section-1 man pages, raw JSON request
  bodies via `api --input`, and operator project-graph recovery scans via
  `project admin recovery-scan`.
- Added client-side `oauth clients list --dcr` filtering, MCP list/read retries,
  and root help command groups.

### Changed

- Go module path is `github.com/Citadel-Inc/citadel-cli`. Install docs require Go 1.27.1+ and prefer GitHub Release binaries over `go install`.
- `doctor` probes `GET /healthz` on the resolved REST host (`api.src.land` when the configured server is `mcp.src.land`) so a live MCP endpoint cannot mask an API outage.

## [0.1.0] - 2026-05-07

Initial visible release of the Citadel command-line client.

### Added

- Added the Cobra-based `citadel-cli` binary with version injection, global server selection, quiet/verbose/debug HTTP flags, color controls, pager support, shell completion, manpage generation, and `doctor` diagnostics.
- Added browser OAuth login with PKCE, headless `auth set-token`, eager JWT-to-agent-token migration, token status/logout flows, OAuth provider list/link/unlink, and one-shot 401 recovery via agent-token rotation.
- Added agent-token management, `agent create` with initial-token issuance, and agent list/get/delete/rotate-token workflows.
- Added repository, namespace, and account surfaces: repo/namespace/agent CRUD, namespace alias `ns`, account settings via the web panel, account SSH keys, org invitations, namespace profiles, and namespace notifications.
- Added repository workflows for clone/push/pull over SSH, branch and tag management, deploy tokens, webhooks, commit list/get, tree/blob browsing, topics, and repository insights.
- Added namespace issue workflows including list/view/create/comment/close/reopen/label/close-refs and issue milestone list/view/create/edit/delete.
- Added top-level project graph verbs, authenticated global search, audit event list/show, audit session list/show, and extended Knowledge Graph queries.
- Added MCP client commands for tools, calls, resources, and prompts, including typed MCP error handling and protocol-version mismatch reporting.
- Added machine-readable output modes (`json`, `yaml`, `ndjson`, `csv`, and table where supported), cursor pagination, watch/SSE streaming for list verbs, frozen CSV projections, and structured error envelopes.
- Added dynamic API-backed shell completion with on-disk caching, repo-context resolution from `-R`, `CITADEL_REPO`, and git remotes, and dry-run support on destructive verbs.
- Added cross-platform release builds for linux-amd64, linux-arm64, darwin-arm64, and windows-amd64, published by the GitHub Actions release workflow on `v*` tags.

### Changed

- Default server routing now uses the configured Citadel server URL, with production REST calls coerced to the correct API host while OAuth and MCP continue through the MCP host.
- Repository git wrappers now use Citadel-provided SSH remotes instead of HTTPS askpass flows, preserving normal system `git` behavior.
- API access is centralized through shared HTTP clients, retry/trace transports, typed HTTP errors, Retry-After handling, per-client timeouts, and context propagation across command handlers.
- Command output helpers, flag helpers, destructive-confirmation paths, and get/list emitters were consolidated for consistent behavior across the command tree.
- The release toolchain now targets Go `1.25.10` and refreshed indirect module dependencies, including the `github.com/go-jose/go-jose/v3` update that supersedes the Dependabot bump.
- Documentation was reorganized into README, HUMANS, AGENTS, CONTRIBUTING, and `docs/cli.md`, with the command reference expanded to cover the shipped surface.

### Fixed

- Fixed auth login so the authorization URL is always printed before browser opening is attempted.
- Fixed repo push to use explicit branch refspecs and corrected repo wrapper behavior around SSH remotes.
- Fixed watch/SSE streams so long-running streams are not closed by request timeouts.
- Fixed local validation and `--dry-run` paths so they do not require authentication before returning validation output.
- Fixed the release workflow so tag builds run lint through the pinned `golangci-lint` action available on GitHub-hosted runners.
- Fixed completion ordering, MCP unauthorized detection, KG impact repo resolution, API host handling, and several lint/staticcheck issues.
- Bumped dependencies and Go tooling, including the Go toolchain update needed for standard-library vulnerability coverage.

### Tests

- Added broad handler, helper, and command-tree coverage across auth, repo, issue, notification, webhook, audit, project graph, completion, MCP, config, HTTP, SSE, pager, and output-format paths.
- Added opt-in live smoke tests for OAuth, repositories, issues, milestones, deploy tokens, audit, project graph, search, SSH keys, and related API-backed workflows.
- Established `make verify` as the release gate: `go vet`, `go test -race ./...`, and `golangci-lint run`.
