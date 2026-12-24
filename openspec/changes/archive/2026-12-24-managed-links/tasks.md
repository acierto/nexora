## 1. Links in one project

- [x] 1.1 Parse and validate `packs` and `links` in internal/config; make `sources` optional with links. Verify: tests for every rejected path form, nested targets, links-only configurations and knowledge commands without sources.
- [x] 1.2 Add internal/links planning: the state table in design.md, the per-checkout record and the exclude block. Verify: one test per table row, plus worktrees sharing one exclude file.
- [x] 1.3 Apply plans on macOS and Linux: create, repair, adopt, remove. Verify: a second run writes nothing; pack digests are identical after every removal test.
- [x] 1.4 Add `nexora link` with `--config`, `--check` and `--json`. Verify: CLI tests for exit codes, conflicts next to successful links, and an unchanged `git status`.

## 2. Workspaces

- [x] 2.1 Discover checkouts, nested clones and worktrees; apply `include`, `exclude`, `skip` and extra links. Verify: fixture workspace with each case and a worktree whose Git directory is missing.
- [x] 2.2 Add `nexora status` with `--json`. Verify: one fixture project per state and exit 1 for missing, broken and conflicting.

## 3. Windows

- [x] 3.1 Add junction and tracked-copy methods with fallback order. Verify: unit tests for selection and for refreshing, editing and removing copies.
- [x] 3.2 Run the link tests on Windows with symlinks and without the right to create them. Done in the `windows` CI job (x64, administrator account with that right removed) instead of the ARM64 VM, which was too slow to finish; a standard account was not used. Verify: pack digests are identical after `nexora link` removal, `git clean -fdx` and deleting the project folder.

## 4. Automatic runs

- [x] 4.1 Add `nexora workspace add|remove|list` and `nexora link --auto`. Verify: silent outside workspaces; a project's own configuration is ignored; no network access.
- [x] 4.2 Add `nexora hook install|remove`. Verify with real Git: clone, `git worktree add`, branch switch (no run), existing hook, existing template setting, missing `nexora`.
- [x] 4.3 Repeat the 4.2 clone and worktree cases on Windows. Done in the `windows` CI job instead of the VM.
- [x] 4.4 Measure whether Claude Code and Codex see links created by a session-start hook in the same session. Record the result and versions in docs/verification.md and word the guide accordingly.

## 5. Git packs

- [x] 5.1 Download and update a pack when its local path is absent. Verify: local folder wins, `ref`, failed update keeps the old download, no credentials in files or output.
- [x] 5.2 Add a runnable CI example that checks out only the project. Verify: the declared links open pack files in the CI run.

## 6. Documentation and release

- [x] 6.1 Add a guide (configuration, workspaces, triggers, Windows, trust) and update the configuration, CLI, architecture and troubleshooting pages, README and agent skill. Verify: `scripts/sync_docs.py --check` and every documented command run as written.
- [x] 6.2 Run gofmt, go vet, `go test ./...` and the release build; add the changelog entry.
- [x] 6.3 Validate strictly, sync the specs and archive the change.
- [x] 6.4 After the owner's approval, merge and publish the release.
