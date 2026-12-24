# Shared links

[Read online](https://acierto.github.io/nexora/#links) · [Documentation home](https://acierto.github.io/nexora/)

Keep skills, agent definitions, settings, and hooks in one folder or repository,
the *pack*, and let Nexora link them into every project. You edit a shared file once
and all projects see it. Nothing is committed in the projects.

Links are separate from [native sync](agents.md#native-sync), which writes selected
knowledge into agent files. A configuration can use either or both, but not for the
same path.

## Link one project

```yaml
schema_version: 1
project: billing-api
packs:
  - {id: shared, path: ../agent-pack}
links:
  - {to: .claude/skills, pack: shared, from: claude/skills}
  - {to: .claude/settings.json, pack: shared, from: claude/settings.json}
```

`to` is a path in the project and `from` a path in the pack. Then run:

```shell
nexora link            # create missing links, repair broken ones, remove undeclared ones
nexora link --check    # write nothing; exit 1 if something would change
nexora status          # show the state
```

Nexora adds the links to the repository's local exclude file, so `git status` stays
clean, and keeps its record in the Git directory. No tracked file changes.

**Your files are safe.** Nexora changes only links it made. A real file or folder, a
link you made or changed, and any path where Git tracks files are reported as a
conflict and left alone; the other links are still made. To resolve a conflict, move
or remove your file, or do not declare that link. Removing a link never touches the
pack.

## Link every project in a folder

Put one `nexora.yaml` in the folder that holds your checkouts and add `workspace`:

```yaml
workspace:
  include: [docs-hub]            # folders that are not Git checkouts
  exclude: [scratch/*]
  projects:
    billing-api:
      skip: [.claude/settings.json]        # it has its own
      links:
        - {to: .codex/hooks, pack: shared, from: billing/hooks}
```

`workspace: {}` is enough without exceptions. The links then apply to every Git
checkout below the folder, including nested clones and worktrees, but not to the
folder itself. A worktree follows the exceptions of its main checkout.

A clone inside a folder that its surrounding repository ignores is usually a
downloaded dependency and is left out. List it under `include` if it is a project.

The configuration file can itself live in the pack. Link it into the folder; Nexora
uses the folder of the path you give, not the link's target.

## Link new clones automatically

Automatic runs act only in workspaces you register. They ignore a `nexora.yaml`
inside a cloned repository, so cloning something never links files it chose.

```shell
nexora workspace add --config ~/projects/nexora.yaml
nexora hook install
```

`hook install` sets up a Git `post-checkout` hook for future clones, through Git's
`init.templateDir` setting, and for the repositories already in your workspaces. It
runs only for a new clone or worktree and never makes `git clone` fail. If you
already have such a hook, a template folder, or a `core.hooksPath`, Nexora keeps it
and prints the line to add. `nexora hook remove` undoes all of it.

Git runs no hook for `git init`, and links can be deleted later. A session-start
hook covers both. It is silent when there is nothing to do and never fails.

Claude Code, in `~/.claude/settings.json`:

```json
{
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "nexora link --auto"}]}
    ]
  }
}
```

Codex, in `~/.codex/config.toml`; Codex asks you to trust a new hook once:

```toml
[[hooks.SessionStart]]
[[hooks.SessionStart.hooks]]
type = "command"
command = "nexora link --auto"
```

Agents read their skills before this hook runs. Links it creates are used from the
**next** session, and it prints a line saying so. Links made by the Git hook are
there from the first session.

## CI and other machines

Give the pack a Git address. Nexora downloads it when the local folder is absent:

```yaml
packs:
  - id: shared
    path: ../agent-pack                          # used when it exists
    git: https://github.com/your-team/agent-pack.git
    ref: main                                    # optional: a branch, tag, or commit
```

```yaml
# GitHub Actions
- uses: actions/checkout@v4
- run: curl -fsSL https://raw.githubusercontent.com/acierto/nexora/main/scripts/install.sh | sh
- run: ~/.local/bin/nexora link
```

A private pack needs read access through Git's own credential settings; addresses
containing a password or token are rejected. Every `nexora link` fetches the newest
commit of `ref`. If that fails, the earlier download stays in use and the command
exits 1. `--check`, `--auto`, and `status` never use the network.

## Windows

Windows allows symlinks only with Developer Mode or administrator rights. Without
them Nexora uses a junction for a folder and a copy for a single file, neither of
which needs special rights. `nexora status` shows the method.

A copy does not follow the pack by itself: the next `nexora link` refreshes it. If you
edited the copy, Nexora reports a conflict instead. Avoid Git symlinks inside a pack
that Windows users share, because Git may check them out as plain text files.

## States

| `nexora status` | Meaning | What to do |
| --- | --- | --- |
| connected | Every declared link works | Nothing |
| missing | A link does not exist | Run `nexora link` |
| broken | A link points to the wrong place, or the checkout is damaged | Run `nexora link`; for a damaged checkout, read the message |
| conflicting | Something of yours is at the path | Remove it, or skip that link |
| excluded | Left out by `exclude` | Nothing |

## Trust

Nexora does not run anything from a pack, but a linked settings or hook file can make
your agent run commands. Link only packs you trust, and review changes to them as you
would review code.
