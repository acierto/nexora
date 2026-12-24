# Design

## Configuration

```yaml
schema_version: 1
project: studio
packs:
  - id: shared
    path: ../agent-pack                       # used when it exists
    git: git@example.com:studio/agent-pack.git   # optional, otherwise downloaded
    ref: main                                 # optional, default: the remote's default branch
links:
  - {to: .claude/skills, pack: shared, from: claude/skills}
  - {to: .claude/settings.json, pack: shared, from: claude/settings.json}
workspace:
  include: [docs-hub]              # folders that are not Git checkouts
  exclude: [scratch/*]
  projects:
    billing-api:
      skip: [.claude/settings.json]
      links:
        - {to: .codex/hooks, pack: shared, from: codex/hooks}
```

Without `workspace`, links apply to the folder that holds `nexora.yaml`. With it,
they apply to the checkouts below that folder and not to the folder itself. The
folder is the one in the path the user gave; a symlinked `nexora.yaml` is not
resolved first, so the file can itself live in the pack. `sources` becomes optional
when `links` is present. Commands that need knowledge fail with a clear message.

`to` is relative, stays inside the project, and may not be or enter `.git` or
`.nexora` (compared without case). Two targets may not be equal or nested. `from`
must exist and resolve inside the pack; `validate` and `link` check this, while
other commands do not read packs.

## A separate command

`nexora sync` writes knowledge for one agent and requires `--agent`. Links are the
same for every agent and need no knowledge, so they get their own command rather
than a second meaning of `sync`.

## What Nexora may change

Each project has a record, `links.json`: target, method (symlink, junction or
copy), destination, and digests for copies. It is stored in `nexora/` inside the
checkout's own Git directory (`git rev-parse --git-dir`), so it is never committed,
is separate per worktree, and disappears with the checkout. Folders outside
Git use `.nexora/links.json`.

| Found at the target | Action |
| --- | --- |
| Nothing | Create |
| Link to the right place, untracked | Record it as managed; no write |
| Link to the right place, tracked by Git | Connected, never managed or removed |
| Recorded link, unchanged since Nexora made it, but broken or no longer the declared place | Replace |
| Recorded link that something else changed | Conflict |
| Recorded copy, unedited but stale | Refresh |
| Recorded copy, edited | Conflict |
| Unrecorded link to elsewhere, or a real file or folder | Conflict |
| Any path with files tracked by Git at or below it | Conflict |
| A parent folder that is itself a link, or a file | Conflict |
| A shared folder that contains the target | Conflict |

A conflict leaves that target untouched. Other targets are still processed and the
command exits 1. A path in conflict is dropped from the record and the exclude file,
so the user's own files there are never hidden from Git. There is no force flag: the user resolves the conflict.

**Removal.** A recorded target that is no longer declared is removed only if it is
still what Nexora created. Links and junctions are removed with `os.Remove`, after a
fresh `Lstat`, never with a recursive delete, so the pack behind them cannot be
deleted. Copies are removed file by file, and only files whose digest matches.

**Git exclude.** Entries go in a marked block in the common directory's
`info/exclude`, one anchored path per link and without a trailing slash (a pattern
ending in a slash does not match a symlink). Worktrees share this file, so an entry
is dropped only when no worktree's record needs it.

## Methods

macOS and Linux use symlinks: relative to a local pack, absolute to a downloaded
one. On Windows Nexora tries a symlink, then a junction for folders on a local
volume (absolute, no elevation needed), then a copy. Copies follow links only while
they stay inside the pack. The configuration does not name a method; `status` shows
the one in use. A pack whose files are themselves Git symlinks may be checked out as
plain text on Windows; the guide tells pack authors to avoid them.

## Workspace discovery

Nexora walks the folder for `.git` entries (directories for clones, files for
worktrees), continuing into checkouts to find nested ones. It skips `.git`,
`node_modules`, virtual environments and link targets. In folders that the
surrounding repository ignores it finds only worktrees: clones there are usually
downloaded dependencies, such as Swift packages in a build folder, and need an
`include` entry. A repository around the whole workspace does not count, because it
commonly ignores the projects. Projects are named by their
path relative to the workspace. A worktree uses its main checkout's exceptions
unless it has its own, and is excluded when its main checkout is. A checkout whose Git directory is missing is reported broken
and otherwise left alone.

## Automatic runs

`nexora workspace add` records a workspace in the user's configuration
folder. Automatic runs use only this list. They never search parent folders and
never act on a project's own `nexora.yaml`. Otherwise cloning a hostile repository
could connect hooks of its choosing without the user running anything.

`nexora hook install` writes a `post-checkout` hook to Git's template folder, for
future clones, and to existing checkouts in registered workspaces. The script falls back to the
path of the installed executable, because graphical Git clients often have a short
`PATH`. It never replaces
an existing hook or template setting; it reports them with the line to add. The
hook runs only when the previous HEAD is all zeros, which is the case for a new
clone or worktree, so ordinary branch switches cost nothing. A `post-checkout`
failure becomes the exit status of `git clone`, so the hook always exits 0 and
prints problems to stderr. If `nexora` is missing it says so.

`nexora link --auto` links the checkout containing the current folder, or does
nothing outside registered workspaces. It is meant for the session-start hook of an
agent: silent when nothing changed, one line when something did. The guide shows
the Claude Code and Codex configuration; Nexora does not edit agent settings here.
Repositories created with `git init` are covered by this run, not by the Git hook.

`--auto`, `--check` and `status` never use the network.

## Git packs

When `path` is absent or missing, `nexora link` clones the pack with the user's own
Git and credentials into the user cache folder and links to it. Later explicit runs
fetch `ref`; a failed fetch keeps the existing download and exits 1. Nexora stores no
credentials. This is built last: local packs do not need it.

## Trust

Nexora does not execute pack content, but a linked hook or settings file can make an
agent execute it. Only paths declared in `links` are connected, a repository cannot
add to them by being cloned, and the guide says to link only packs you trust.

## Alternatives not chosen

- **Copies everywhere.** They go stale after each edit to the pack.
- **Committed copies or a submodule.** A commit in every project per shared change.
- **Links in the user's home folder.** They also apply to unrelated projects, and
  do not cover settings and hooks.
- **MCP only.** It delivers rules, not settings, hooks or agent definitions.

## Risks

- Claude Code and Codex both read skill folders before their session-start hook, as
  measured in task 4.4. Links it creates are used from the next session, and its
  output says so. The Git hook avoids this by running earlier.
- `init.templateDir` replaces Git's default template. Nexora creates
  `info/exclude` itself when it is missing.
- Moving the pack breaks every link until the next `nexora link`; `status` shows it.
