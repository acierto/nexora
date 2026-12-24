# Changelog

## v1.1.0 — 2026-12-24

- `nexora link` connects shared skills, agents, settings, and hooks from a local folder
  or Git repository to a project, without a commit in it.
- `workspace` applies links to every checkout in a folder; `nexora status` shows them.
- `nexora workspace` and `nexora hook` link new clones and worktrees automatically;
  `nexora link --auto` is for agents' session-start hooks.
- On Windows, links work without Developer Mode through junctions and tracked copies.
- Configurations with `links` no longer need a knowledge source.

## v1.0.0 — 2026-11-08

- Prebuilt Windows binaries (amd64, arm64) and a PowerShell installer.
- Added the `nexora` agent skill in `skills/nexora/`.
- `mcp --version` selects Windows runtimes from the new zip archives; Windows hosts
  need a v1.0.0 or newer runtime pin.
- Knowledge files and synced agent files checked out with CRLF line endings (Git for
  Windows' default) keep the same versions and count as up to date.

Upgrade: items without an explicit `version` that were stored with CRLF line
endings get a new `sha256:` version once, because digests now read CRLF as LF.
LF files are unaffected. Windows binaries are not code-signed yet; SmartScreen may
warn on first run (More info → Run anyway).


## v0.4.0 — 2026-10-29

- Add `mcp --version latest` and exact release tags, with verified shared runtime caching and offline reuse of exact pins.
- Resolve latest to a release tag on each startup; never silently fall back to another version after a download or integrity failure.
- Own MCP setup diagnostics upstream and keep protocol stdout separate from warnings on stderr; projects need no custom warning hook.
- Add real release-server, cache-integrity, concurrent-install and MCP subprocess integration coverage.


## v0.3.1 — 2026-10-29

- Explain curl certificate trust failures in the shared installer while retaining HTTPS and checksum verification.
- Document one installation shared by projects, direct MCP startup, client PATH, and warning-only handling of missing setup or partial context.
- Test the installer against real release archives and HTTP/HTTPS servers, including checksum and certificate failures.


## v0.3.0 — 2026-10-26

Nexora now works alongside an existing documentation MCP without requiring a
second index or documentation credentials.

- Add `delivery.documentation` to route agents to their existing documentation
  service. Guidance appears in native files and context responses. External-only
  configurations omit Nexora's documentation search from MCP tool discovery.
- Add `resolve --native` and MCP `get_context`'s `native` option. Current, unedited
  synced files are verified before rule and skill bodies are replaced with
  source/version citations and match explanations. Full delivery remains default.
- Preserve selected knowledge when documentation retrieval fails. Context JSON
  includes `documentation.status`; CLI emits partial context and exits 1, and MCP
  retains `structuredContent` with `isError: true`.
- Collapse exact linked passage copies with alternative source attribution and
  prefer live table content over a keyword snapshot for the same passage ID.
- Add a runnable existing-docs integration example, expand practical commerce
  knowledge and handbook fixtures, and clarify freshness and permission boundaries.

Upgrade: run sync again before using native mode. Native verification checks
files next to the config; use full context when syncing elsewhere. Context
consumers should inspect documentation status and handle partial results.
Nexora emits external lookup guidance; it does not proxy another MCP or implement
its authentication. Existing configs and default full-content requests remain valid.
