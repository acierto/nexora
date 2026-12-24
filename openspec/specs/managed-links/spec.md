# managed-links Specification

## Purpose
Connect shared files of a pack to a project with links that Nexora records, repairs and removes, without changing tracked files or the user's own.

## Requirements

### Requirement: Declared packs and links
`nexora.yaml` SHALL accept `packs` with a unique `id` and a local `path`, a `git` repository, or both, and `links` with a relative project path `to`, a `pack` and a pack path `from`. Validation MUST reject unknown packs, absolute or escaping paths, targets in `.git` or `.nexora`, equal or nested targets, and a `from` that is missing or resolves outside the pack.

#### Scenario: Escaping target
- **WHEN** a link declares `to: ../other/.claude/skills`
- **THEN** validation fails naming the link and nothing is written

#### Scenario: Nested targets
- **WHEN** links declare both `.claude` and `.claude/skills`
- **THEN** validation fails naming both targets

### Requirement: Create and repair links
`nexora link` SHALL create missing links, replace links it recorded and nothing else has changed when they are broken or no longer the declared place, and record correct untracked links that already exist. A second run without changes SHALL write nothing.

#### Scenario: Fresh clone
- **WHEN** `nexora link` runs in a new clone with a declared `.claude/skills` link
- **THEN** `.claude/skills` opens the pack's folder and `git status` shows no change

#### Scenario: Edited pack
- **WHEN** a file in a symlinked pack folder is edited
- **THEN** the project sees the new content without another run

#### Scenario: Existing correct link
- **WHEN** an untracked link created by another tool already points to the declared place
- **THEN** it is recorded without being recreated

### Requirement: Existing content is never replaced
Nexora MUST NOT replace or delete a real file or folder, a link that points elsewhere and that Nexora did not make or something else changed, an edited copy, or a path at or below which Git tracks files. It SHALL report each as a conflict, process the remaining links and exit 1. A tracked link that already points to the declared place SHALL count as connected and never be removed.

#### Scenario: Project has its own settings
- **WHEN** `.claude/settings.json` is a real file and is also declared as a link
- **THEN** the file is unchanged, other links are created, and the run exits 1 naming the file

#### Scenario: User repoints a managed link
- **WHEN** the user changes a recorded link to point to another folder
- **THEN** it is reported as a conflict and left as the user made it

#### Scenario: Tracked files under the target
- **WHEN** Git tracks `.claude/skills/deploy/SKILL.md` and `.claude/skills` is declared
- **THEN** the target is reported as a conflict and left unchanged

#### Scenario: Parent folder is a link
- **WHEN** `.claude` is itself a link to another folder
- **THEN** nothing is written through it and the target is reported as a conflict

### Requirement: Removal never touches the pack
A recorded link that is no longer declared SHALL be removed only if it is still what Nexora created. Removing a link or junction MUST NOT delete or change any file in the pack.

#### Scenario: Link removed from configuration
- **WHEN** a declared folder link is deleted from `nexora.yaml` and `nexora link` runs
- **THEN** the link is gone and every file in the pack is byte-identical

#### Scenario: Replaced by the user
- **WHEN** the user replaced a recorded link with a real folder and the link is no longer declared
- **THEN** the folder is left in place

### Requirement: Links stay out of Git
Nexora SHALL add each managed path to a marked block in the repository's local exclude file, preserving all other content, and keep its record in the checkout's Git directory. It MUST NOT change a tracked file.

#### Scenario: Worktrees share the exclude file
- **WHEN** a link is removed in one worktree and still used in another
- **THEN** its exclude entry remains

### Requirement: Check mode
`nexora link --check` SHALL write nothing, use no network, and exit 1 when any link is missing, broken, stale or conflicting.

#### Scenario: Deleted link
- **WHEN** a managed link was deleted and `--check` runs
- **THEN** it exits 1 naming the target and does not recreate it

### Requirement: Windows without elevation
On Windows Nexora SHALL use a symlink when permitted, otherwise a junction for a folder on a local volume, otherwise a copy recorded with digests. A later run SHALL refresh an unedited stale copy.

#### Scenario: Symlinks not permitted
- **WHEN** a standard user without Developer Mode links a folder and a file
- **THEN** the folder is a junction, the file is a copy, and `status` names both methods

#### Scenario: Deleting the project
- **WHEN** a junction is removed by `nexora link`, or `git clean -fdx` runs in the project, or the project folder is deleted
- **THEN** every file in the pack still exists

### Requirement: Git packs
When a pack's local path is absent, `nexora link` SHALL download its `git` repository at `ref` into the user cache folder and link to it, using the user's Git credentials and storing none. A failed update SHALL keep the previous download and exit 1.

#### Scenario: Local folder wins
- **WHEN** both the local path and `git` are declared and the local path exists
- **THEN** links point to the local folder and no network is used

#### Scenario: CI checkout
- **WHEN** only the project is checked out and `nexora link` runs with read access to the pack
- **THEN** the declared links open files from the downloaded pack
