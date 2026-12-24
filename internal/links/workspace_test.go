package links

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/acierto/nexora/internal/config"
)

// newWorkspace puts repositories next to the pack, below the config folder.
func newWorkspace(t *testing.T, repos ...string) *fixture {
	t.Helper()
	f := newFixture(t, true)
	f.cfg.Dir = f.root
	f.cfg.Packs[0].Path = "pack"
	f.cfg.Workspace = &config.Workspace{}
	for _, r := range repos {
		f.write(r+"/README.md", r)
		f.git(f.path(r), "init", "-q")
		f.git(f.path(r), "add", "README.md")
		f.git(f.path(r), "commit", "-qm", "first")
	}
	return f
}

func (f *fixture) all(check bool) WorkspaceResult {
	f.t.Helper()
	res, err := RunWorkspace(context.Background(), f.cfg, check)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) states(res WorkspaceResult, want ...string) {
	f.t.Helper()
	got := []string{}
	for _, p := range res.Projects {
		got = append(got, p.Name+" "+p.State)
	}
	if !slices.Equal(got, want) {
		f.t.Fatalf("got  %v\nwant %v\n%+v", got, want, res)
	}
}

func TestWorkspaceFindsEveryCheckout(t *testing.T) {
	f := newWorkspace(t, "group/deep/api", "project/nested")
	f.git(f.project, "worktree", "add", "-q", f.path("project/.worktrees/one"))
	f.write("project/node_modules/dep/.git/HEAD", "")
	f.write("env/pyvenv.cfg", "")
	f.write("env/lib/dep/.git/HEAD", "")
	f.write("plain/file", "")
	f.symlink("project", "alias")
	names := []string{"group/deep/api", "project", "project/.worktrees/one", "project/nested"}
	with := func(state string) []string {
		out := []string{}
		for _, n := range names {
			out = append(out, n+" "+state)
		}
		return out
	}
	f.states(f.all(true), with(Missing)...)
	f.states(f.all(false), with(Connected)...)
	f.states(f.all(true), with(Connected)...)
	if res := f.all(false); res.Changed() || !res.Healthy() {
		t.Fatalf("second run: %+v", res)
	}
	for _, n := range names {
		if f.read(n+"/.claude/skills/review/SKILL.md") != "review v1\n" {
			t.Fatal(n)
		}
	}
	f.clean(f.path("group/deep/api"))
	f.clean(f.path("project/nested"))

	// A project cloned later needs no configuration.
	f.git(f.root, "clone", "-q", f.project, f.path("later"))
	f.all(false)
	if f.read("later/.claude/settings.json") != "{}\n" {
		t.Fatal("new clone was not linked")
	}
	f.clean(f.path("later"))
}

func TestWorkspaceStates(t *testing.T) {
	f := newWorkspace(t, "own", "skipping", "old", "scratch/a", "stale")
	f.write("hub/file", "")
	f.cfg.Workspace = &config.Workspace{
		Include: []string{"hub", "gone"},
		Exclude: []string{"old", "scratch/*"},
		Projects: map[string]config.ProjectException{
			"skipping": {Skip: []string{".claude/settings.json"}, Links: []config.Link{{To: "extra", Pack: "shared", From: "other"}}},
			"typo":     {},
		},
	}
	f.write("own/.claude/settings.json", "mine")
	f.write("skipping/.claude/settings.json", "mine")
	f.write("lost/.git", "gitdir: /nonexistent/.git/worktrees/x\n")
	f.write("project/fake/.git/keep", "") // Git would fall back to project
	res := f.all(false)
	f.states(res, "hub connected", "lost broken", "old excluded", "own conflicting", "project connected",
		"project/fake broken", "scratch/a excluded", "skipping connected", "stale connected")
	if !res.Problems() || res.Healthy() || len(res.Warnings) != 2 {
		t.Fatalf("%+v", res)
	}
	if f.read("own/.claude/settings.json") != "mine" || f.read("skipping/.claude/settings.json") != "mine" {
		t.Fatal("replaced a project's own file")
	}
	if f.read("skipping/extra/x") != "other\n" {
		t.Fatal("extra link missing")
	}
	for _, untouched := range []string{"old/.claude", "scratch/a/.claude", "lost/.claude", "project/fake/.claude", "gone"} {
		if _, err := os.Lstat(f.path(untouched)); !os.IsNotExist(err) {
			t.Errorf("%s was written", untouched)
		}
	}

	// A managed link whose place changed is broken until the next run.
	f.cfg.Links[0].From = "other"
	status := f.all(true)
	i := slices.IndexFunc(status.Projects, func(p Project) bool { return p.Name == "stale" })
	if status.Projects[i].State != Broken || !strings.HasPrefix(status.Projects[i].Summary(), "1 of 2 (") {
		t.Fatalf("%+v", status.Projects[i])
	}
}

func TestWorktreeFollowsItsMainCheckout(t *testing.T) {
	f := newWorkspace(t, "old")
	f.git(f.project, "worktree", "add", "-q", f.path("tree"))
	f.git(f.path("old"), "worktree", "add", "-q", f.path("old-tree"))
	f.cfg.Workspace = &config.Workspace{Exclude: []string{"old"}, Projects: map[string]config.ProjectException{"project": {Skip: []string{".claude/settings.json"}}}}
	res := f.all(false)
	f.states(res, "old excluded", "old-tree excluded", "project connected", "tree connected")
	if len(res.Projects[3].Links) != 1 {
		t.Fatalf("%+v", res.Projects[3])
	}
}

func TestIncludedFolderMustBeInsideTheWorkspace(t *testing.T) {
	f := newWorkspace(t)
	outside := t.TempDir()
	f.symlink(outside, "hub")
	f.cfg.Workspace = &config.Workspace{Include: []string{"hub"}}
	f.states(f.all(false), "hub broken", "project connected")
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("wrote through a linked folder")
	}
}

func TestStatusOfOneProject(t *testing.T) {
	f := newFixture(t, true)
	f.cfg.Project = "solo"
	for _, want := range []string{"solo " + Missing, "solo " + Connected} {
		res, err := Status(context.Background(), f.cfg)
		if err != nil {
			t.Fatal(err)
		}
		f.states(res, want)
		f.run()
	}
	if !strings.Contains(f.read("project/.git/info/exclude"), ".claude") {
		t.Fatal("not linked")
	}
}

func TestIgnoredFolders(t *testing.T) {
	f := newWorkspace(t)
	f.write("project/.gitignore", "/build/\n/.worktrees/\n/demo/\n")
	f.git(f.project, "add", ".")
	f.git(f.project, "commit", "-qm", "ignore")
	for _, dir := range []string{"project/build/deps/lib", "project/demo"} {
		f.git(f.root, "clone", "-q", f.project, f.path(dir))
	}
	f.git(f.project, "worktree", "add", "-q", f.path("project/.worktrees/one"))
	f.git(f.project, "worktree", "add", "-q", f.path("project/build/a/b/c/deep"))
	f.write("project/.worktrees/lost/.git", "gitdir: /nonexistent/.git/worktrees/lost\n")
	f.cfg.Workspace.Include = []string{"project/demo"}
	f.states(f.all(true), "project missing", "project/.worktrees/lost broken", "project/.worktrees/one missing",
		"project/build/a/b/c/deep missing", "project/demo missing")

	// A repository around the whole workspace often ignores the projects in it.
	f.git(f.root, "init", "-q")
	f.write(".gitignore", "/*/\n")
	f.cfg.Workspace.Include = nil
	if res := f.all(true); len(res.Projects) != 4 || res.Projects[0].Name != "project" {
		t.Fatalf("%+v", res.Projects)
	}
}
