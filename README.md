# Nexora

One knowledge layer. Every AI agent.

**[Documentation](https://acierto.github.io/nexora/)** ·
[Install](https://acierto.github.io/nexora/#install) ·
[Quickstart](https://acierto.github.io/nexora/#start) ·
[Interactive playground](https://acierto.github.io/nexora/#playground)

Nexora keeps project rules, skills, references, and decisions in one versioned
knowledge registry and delivers applicable knowledge to coding agents. Required
rules match project, file, and agent metadata deterministically, with provenance.

Already have a documentation MCP? Keep it. Use Nexora for project knowledge and
your existing service for documentation search, authentication, and permissions.
[Connect an existing documentation service](docs/agents.md#keep-an-existing-documentation-mcp)
without copying its index or distributing database and embedding credentials.

## How it works

```text
Git knowledge --> Nexora --> Native instructions and skills --> Agent
                     |                                         |
                     +--> CLI / MCP: applicable context         +--> Existing docs MCP
                                                                    (optional)

Optional local docs / Confluence / pgvector --> Nexora retrieval --> Agent
```

- **Required rules are deterministic.** Search never decides mandatory inclusion.
- **Traceable context.** Every selected item includes its source, version, and why
  it matched.
- **Complementary delivery.** Native sync generates agent files. Opt-in native
  context cites verified synced rules and skills instead of repeating their bodies.
- **Optional documentation retrieval.** Index local docs for offline keyword
  search, or configure Confluence, embeddings, and pgvector where needed.
- **Explicit partial results.** A retrieval outage preserves selected project
  knowledge and reports unavailable documentation.

Nexora is one Go executable. Local knowledge needs no database, cloud account,
embedding API key, or documentation index.

## Install

macOS and Linux:

```shell
curl -fsSL https://raw.githubusercontent.com/acierto/nexora/main/scripts/install.sh | sh
```

Windows (PowerShell): `irm https://raw.githubusercontent.com/acierto/nexora/main/scripts/install.ps1 | iex`

Other systems: `go install github.com/acierto/nexora/cmd/nexora@latest` with Go
1.23 or newer. Details, manual downloads, checksums, and the Windows SmartScreen
note are in [Install](docs/install.md).

## Start with project knowledge

```shell
nexora init --project my-api
$EDITOR knowledge/rules/authentication.md
nexora validate
nexora sync --agent codex                       # or: --agent claude
nexora resolve --agent codex --file src/auth/service.go
```

Use the generated native files with your agent, or connect `nexora mcp` for
context lookup. If documentation already has a search service, configure
`delivery.documentation` with lookup guidance; no indexing step is needed.
The [agent integration guide](docs/agents.md) covers both delivery modes, and the
[Quickstart](docs/quickstart.md) adds optional Nexora documentation search.

## Share skills and settings across projects

`nexora link` connects shared skills, agent definitions, settings, and hooks from one
folder or Git repository to your projects, without committing anything in them. One
configuration can cover every checkout in a folder, including the ones you clone
later. See [Shared links](docs/links.md).

## Agent skill

[`skills/nexora/SKILL.md`](skills/nexora/SKILL.md) is an agent skill for Claude Code
and other skill-aware agents: before editing a file the agent resolves the rules
that apply to it, and after changing knowledge it validates and syncs. Copy
`skills/nexora` into `~/.claude/skills/` or a project's `.claude/skills/`; see
[Agent skill](docs/agents.md#agent-skill).

## Documentation

**Using Nexora**

- [Install](docs/install.md): prebuilt binaries for macOS, Linux, and Windows, the install scripts, and other systems.
- [Quickstart](docs/quickstart.md): from zero to a connected agent.
- [Write knowledge](docs/knowledge-format.md): rules, skills, references, and decisions.
- [Docs and Confluence](docs/retrieval.md): index documentation, reuse existing vector tables, embeddings, pgvector.
- [Connect agents](docs/agents.md): MCP setup for Claude Code and Codex, and native sync.
- [Shared links](docs/links.md): one place for skills, agents, settings, and hooks of all projects.
- [Examples](examples/README.md): sample projects you can run.

**Reference**

- [Configuration](docs/configuration.md): every `nexora.yaml` field.
- [CLI](docs/cli.md): commands, flags, JSON output, and exit codes.
- [How rules are matched](docs/resolution.md): applicability, ordering, and explanations.
- [Troubleshooting](docs/troubleshooting.md): error messages and fixes.

**Contributing**

- [Contributing](docs/contributing.md): development setup, tests, docs, and releases.
- [Architecture](docs/architecture.md) and [verification record](docs/verification.md).

## Status

Nexora is in early development. Working today: knowledge selection, docs and
Confluence indexing with optional embeddings and pgvector, existing pgvector
tables as sources, the MCP server, and native sync for Claude Code and Codex. Planned: plugins and shareable knowledge
packs, a remote server with permission-aware access, more connectors (Notion,
Google Docs), overrides, and context budgets.

## License

Nexora is open source under the [MIT License](LICENSE).
