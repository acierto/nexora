# Managed links and workspaces

## Why

Teams keep shared agent files (skills, agent definitions, settings, hooks) in one
repository and link them into each project. Those links are not in Git, so a fresh
clone or a new worktree silently has none of them, and nothing reports it.
Committing copies fixes that but needs a commit in every project for each shared
change. Nexora should declare these links once, create them, repair them, and
report their state, including for projects cloned after the setup.

## What Changes

- Add `packs` (shared folders) and `links` (project path to pack path) to
  `nexora.yaml`. A configuration may contain links without knowledge sources.
- Add `nexora link`, which creates, repairs and removes the declared links, and
  `nexora link --check`, which writes nothing and exits 1 on any difference.
  Existing real files, tracked paths and unknown links are never replaced.
- Keep links out of Git through the repository's local exclude file. The record of
  what Nexora created lives in the Git directory, so no project file changes.
- Add `workspace` to `nexora.yaml`: every Git checkout below a folder gets the
  links, with exclusions and per-project exceptions.
- Add `nexora hook install`, a Git `post-checkout` hook that links new clones and
  worktrees, and `nexora link --auto` for agent session-start hooks. Both act only
  inside workspaces the user registered.
- Add `nexora status`, listing every project as connected, missing, broken,
  conflicting or excluded.
- Support Windows without elevation: symlink, else junction for folders, else a
  tracked copy.
- Let a pack name a Git repository to download when its local folder is absent, for
  CI and cloud sessions.

MVP boundary: links to whole files and folders on one machine. Deferred: merging a
pack folder with a project's own files, signed packs, installing agent
session-start hooks automatically, a background watcher, and packs from
sources other than a local folder or Git.

## Capabilities

### New Capabilities

- managed-links: declared links from a project into a shared pack.
- workspace-links: applying links to every checkout in a folder, automatically.

### Modified Capabilities

- local-cli: configurations that contain links and no knowledge source.

## Impact

New `internal/links` and `internal/workspace` packages, `internal/config`, the CLI,
guides, docs site and changelog. `nexora sync`, `resolve` and the MCP server keep
their behavior. No new Go dependencies. Git is required for `workspace`, the hook
and Git packs, and is called as a command.
