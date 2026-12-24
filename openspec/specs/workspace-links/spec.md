# workspace-links Specification

## Purpose
Apply shared links to every checkout in a folder, including new clones and worktrees, and only in workspaces the user registered.

## Requirements

### Requirement: Links for every checkout in a folder
With `workspace`, `nexora link` SHALL apply the declared links to every Git checkout below the configuration's folder, including nested clones and worktrees, and to folders listed in `include`. Clones in folders that their surrounding repository ignores SHALL be omitted unless included. `exclude` SHALL omit projects. `projects.<path>.skip` and `projects.<path>.links` SHALL remove and add links for one project. An unknown project path in the configuration SHALL be a warning, not an error.

#### Scenario: Unlisted project
- **WHEN** a repository not named in the configuration is cloned into the folder and `nexora link` runs
- **THEN** it receives the shared links

#### Scenario: Downloaded dependency
- **WHEN** a build folder ignored by a project contains a clone of a library
- **THEN** the library is not listed and receives no links

#### Scenario: Project exception
- **WHEN** a project skips `.claude/settings.json`
- **THEN** its own file is not a conflict and its other links are created

#### Scenario: One failing project
- **WHEN** one checkout has a missing Git directory
- **THEN** it is reported as broken, left unchanged, and every other project is processed

### Requirement: Registered workspaces only
Automatic runs SHALL act only on workspaces registered with `nexora workspace add`. They MUST NOT search parent folders for configuration, act on a project's own `nexora.yaml`, or use the network.

#### Scenario: Cloned repository declares links
- **WHEN** a repository containing its own `nexora.yaml` with links is cloned
- **THEN** the automatic run does not apply that file

#### Scenario: Outside a workspace
- **WHEN** a repository is cloned outside every registered workspace
- **THEN** nothing is written and nothing is printed

### Requirement: New clones and worktrees
`nexora hook install` SHALL install a Git `post-checkout` hook for future clones and for existing checkouts in registered workspaces. It MUST NOT replace an existing hook or template setting. The hook SHALL act only on a new clone or worktree and MUST always exit 0.

#### Scenario: Clone
- **WHEN** a repository is cloned into a registered workspace
- **THEN** its links exist when `git clone` returns

#### Scenario: New worktree
- **WHEN** `git worktree add` creates a worktree inside a registered workspace
- **THEN** its links exist when the command returns

#### Scenario: Link failure during clone
- **WHEN** a link conflicts or `nexora` is not installed
- **THEN** the clone succeeds with exit 0 and the problem is printed to stderr

#### Scenario: Existing hook
- **WHEN** a repository already has a `post-checkout` hook
- **THEN** it is unchanged and the output shows the line to add

### Requirement: Session-start run
`nexora link --auto` SHALL link the checkout containing the current folder and always exit 0. It SHALL print nothing when nothing changed and one line when links were created or a problem remains.

#### Scenario: Repository created with git init
- **WHEN** `nexora link --auto` runs in a new repository inside a registered workspace
- **THEN** its links are created and one line says so

### Requirement: Status of every project
`nexora status` SHALL list each project as connected, missing, broken, conflicting or excluded, with the affected targets, reasons and link methods. It SHALL support `--json`, write nothing, and exit 1 when any project is missing links, broken or conflicting.

#### Scenario: Mixed workspace
- **WHEN** one project is connected, one has a real file at a target and one is excluded
- **THEN** all three are listed with their states, the file is named, and the command exits 1
