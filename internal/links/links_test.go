package links

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/acierto/nexora/internal/config"
)

type fixture struct {
	t             *testing.T
	root, project string
	cfg           config.Config
	packBefore    string
}

func newFixture(t *testing.T, repo bool) *fixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, root: root, project: filepath.Join(root, "project")}
	f.write("pack/skills/review/SKILL.md", "review v1\n")
	f.write("pack/settings.json", "{}\n")
	f.write("pack/other/x", "other\n")
	f.write("project/README.md", "hello\n")
	f.cfg = config.Config{Dir: f.project, Packs: []config.Pack{{ID: "shared", Path: "../pack"}}}
	f.declare(".claude/skills=skills", ".claude/settings.json=settings.json")
	f.packBefore = f.packDigest()
	if repo {
		f.git(f.project, "init", "-q")
		f.git(f.project, "add", ".")
		f.git(f.project, "commit", "-qm", "first")
	}
	t.Cleanup(func() {
		if got := f.packDigest(); got != f.packBefore {
			t.Errorf("the pack changed:\n%s\nwant:\n%s", got, f.packBefore)
		}
	})
	return f
}

func (f *fixture) declare(pairs ...string) {
	f.cfg.Links = nil
	for _, p := range pairs {
		to, from, _ := strings.Cut(p, "=")
		f.cfg.Links = append(f.cfg.Links, config.Link{To: to, Pack: "shared", From: from})
	}
}

func (f *fixture) path(rel string) string { return filepath.Join(f.root, filepath.FromSlash(rel)) }

func (f *fixture) write(rel, data string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path(rel)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path(rel), []byte(data), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) read(rel string) string {
	f.t.Helper()
	data, err := os.ReadFile(f.path(rel))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *fixture) symlink(dest, rel string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path(rel)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(filepath.FromSlash(dest), f.path(rel)); err != nil {
		if runtime.GOOS == "windows" {
			f.t.Skip("this Windows account cannot create symlinks")
		}
		f.t.Fatal(err)
	}
}

func (f *fixture) remove(rel string) {
	f.t.Helper()
	if err := os.Remove(f.path(rel)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+filepath.Join(f.root, "no-gitconfig"), "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (f *fixture) packDigest() string {
	var b strings.Builder
	err := filepath.WalkDir(f.path("pack"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		fmt.Fprintf(&b, "%s %x\n", p, sha256.Sum256(data))
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return b.String()
}

func (f *fixture) runIn(dir string, check bool) Result {
	f.t.Helper()
	declared, err := Resolve(f.cfg)
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := Run(context.Background(), dir, declared, check)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) run() Result { f.t.Helper(); return f.runIn(f.project, false) }

func (f *fixture) want(res Result, want ...string) {
	f.t.Helper()
	got := []string{}
	for _, l := range res.Links {
		got = append(got, l.Path+" "+l.Action)
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		f.t.Fatalf("got %+v\nwant %v", res.Links, want)
	}
}

func (f *fixture) clean(dir string) {
	f.t.Helper()
	if out := f.git(dir, "status", "--porcelain", "--untracked-files=all"); out != "" {
		f.t.Fatalf("git status:\n%s", out)
	}
}

// settled checks that another run has nothing to do.
func (f *fixture) settled() {
	f.t.Helper()
	if res := f.runIn(f.project, true); res.Changed() {
		f.t.Fatalf("a second run would change: %+v", res)
	}
}

func TestCreateIsHiddenFromGitAndIdempotent(t *testing.T) {
	f := newFixture(t, true)
	f.want(f.runIn(f.project, true), ".claude/skills create", ".claude/settings.json create")
	if _, err := os.Lstat(f.path("project/.claude")); !os.IsNotExist(err) {
		t.Fatal("check wrote to the project")
	}
	if _, err := os.Lstat(f.path("project/.git/nexora")); !os.IsNotExist(err) {
		t.Fatal("check wrote a record")
	}
	f.want(f.run(), ".claude/skills create", ".claude/settings.json create")
	if f.read("project/.claude/skills/review/SKILL.md") != "review v1\n" {
		t.Fatal("link does not open the pack")
	}
	if dest, _ := os.Readlink(f.path("project/.claude/skills")); filepath.IsAbs(dest) && runtime.GOOS != "windows" {
		t.Fatalf("local link should be relative: %s", dest)
	}
	f.clean(f.project)
	f.settled()

	// An edit in the pack is visible without another run.
	f.write("pack/skills/review/SKILL.md", "review v2\n")
	f.packBefore = f.packDigest()
	if f.read("project/.claude/skills/review/SKILL.md") != "review v2\n" {
		t.Fatal("edit not visible")
	}
	f.settled()
}

func TestRepair(t *testing.T) {
	f := newFixture(t, true)
	f.run()
	f.remove("project/.claude/skills")
	if res := f.runIn(f.project, true); !res.Changed() {
		t.Fatal("check missed a deleted link")
	}
	f.want(f.run(), ".claude/skills create", ".claude/settings.json unchanged")

	// The configuration now points elsewhere.
	f.declare(".claude/skills=other", ".claude/settings.json=settings.json")
	f.want(f.run(), ".claude/skills replace", ".claude/settings.json unchanged")
	if f.read("project/.claude/skills/x") != "other\n" {
		t.Fatal("link not replaced")
	}

	// The pack moved, so recorded links are broken.
	if err := os.Rename(f.path("pack"), f.path("moved")); err != nil {
		t.Fatal(err)
	}
	f.cfg.Packs[0].Path = f.path("moved")
	file := "replace"
	if f.runIn(f.project, true).Links[1].Method == methodCopy {
		file = "unchanged" // a copy does not depend on the pack's place
	}
	f.want(f.run(), ".claude/skills replace", ".claude/settings.json "+file)
	f.clean(f.project)
	f.settled()
	if err := os.Rename(f.path("moved"), f.path("pack")); err != nil {
		t.Fatal(err)
	}
}

func TestExistingCorrectLinks(t *testing.T) {
	f := newFixture(t, true)
	f.symlink("../../pack/skills", "project/.claude/skills") // made by another tool
	f.symlink("../../pack/settings.json", "project/.claude/settings.json")
	f.git(f.project, "add", "-f", ".claude/settings.json")
	f.git(f.project, "commit", "-qm", "tracked link")
	f.want(f.run(), ".claude/skills record", ".claude/settings.json unchanged")
	f.clean(f.project)
	f.settled()

	// Only the recorded one is ever removed.
	f.declare()
	f.want(f.run(), ".claude/skills remove")
	if _, err := os.Lstat(f.path("project/.claude/settings.json")); err != nil {
		t.Fatal("removed a tracked link")
	}
	f.clean(f.project)
}

func TestConflictsAreLeftAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		setup  func(*fixture)
		reason string
	}{
		"real folder":   {func(f *fixture) { f.write("project/.claude/skills/own.md", "mine") }, "real folder"},
		"real file":     {func(f *fixture) { f.write("project/.claude/skills", "mine") }, "real file"},
		"foreign link":  {func(f *fixture) { f.symlink("../../pack/other", "project/.claude/skills") }, "exists"},
		"dangling link": {func(f *fixture) { f.symlink("nowhere", "project/.claude/skills") }, "exists"},
		"user repointed a managed link": {func(f *fixture) {
			f.run()
			f.remove("project/.claude/skills")
			f.symlink("../../pack/other", "project/.claude/skills")
		}, "exists"},
		"user replaced a managed link": {func(f *fixture) {
			f.run()
			f.remove("project/.claude/skills")
			f.write("project/.claude/skills/own.md", "mine")
		}, "real folder"},
		"tracked files under a link": {func(f *fixture) {
			f.write("project/.claude/skills/own.md", "mine")
			f.git(f.project, "add", ".")
			f.git(f.project, "commit", "-qm", "own skills")
			f.remove("project/.claude/skills/own.md")
			f.remove("project/.claude/skills")
			f.symlink("../../pack/skills", "project/.claude/skills")
		}, "Git tracks files"},
		"tracked file deleted from disk": {func(f *fixture) {
			f.write("project/.claude/skills", "mine")
			f.git(f.project, "add", ".")
			f.git(f.project, "commit", "-qm", "own file")
			f.remove("project/.claude/skills")
		}, "Git tracks this path"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, true)
			tc.setup(f)
			before := describe(f.path("project/.claude/skills"))
			res := f.run()
			if res.Links[0].Action != Conflict || !strings.Contains(res.Links[0].Reason, tc.reason) || !res.Problems() {
				t.Fatalf("%+v", res.Links[0])
			}
			if after := describe(f.path("project/.claude/skills")); after != before {
				t.Fatalf("changed from %s to %s", before, after)
			}
			if f.read("project/.claude/settings.json") != "{}\n" {
				t.Fatal("other links were not processed")
			}
			if strings.Contains(f.read("project/.git/info/exclude"), "/.claude/skills") {
				t.Fatal("the user's own path is hidden from Git")
			}
			f.settled()
		})
	}
}

func describe(file string) string {
	info, err := os.Lstat(file)
	if err != nil {
		return "missing"
	}
	dest, _ := os.Readlink(file)
	return fmt.Sprint(info.Mode(), info.ModTime(), dest)
}

func TestParentFolderIsALink(t *testing.T) {
	f := newFixture(t, true)
	if err := os.MkdirAll(f.path("elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.symlink("../elsewhere", "project/.claude")
	f.want(f.run(), ".claude/skills conflict", ".claude/settings.json conflict")
	if entries, _ := os.ReadDir(f.path("elsewhere")); len(entries) != 0 {
		t.Fatal("wrote outside the project")
	}
}

func TestRemoval(t *testing.T) {
	f := newFixture(t, true)
	f.run()
	f.declare(".claude/settings.json=settings.json")
	f.want(f.run(), ".claude/skills remove", ".claude/settings.json unchanged")
	if _, err := os.Lstat(f.path("project/.claude/skills")); !os.IsNotExist(err) {
		t.Fatal("link still exists")
	}
	f.settled()

	// The user replaced a link that is then no longer declared.
	f.remove("project/.claude/settings.json")
	f.write("project/.claude/settings.json", "mine")
	f.declare()
	f.want(f.run(), ".claude/settings.json release")
	if f.read("project/.claude/settings.json") != "mine" {
		t.Fatal("removed the user's file")
	}
	if strings.Contains(f.read("project/.git/info/exclude"), "nexora") {
		t.Fatal("empty exclude block left behind")
	}
	f.settled()
}

func TestWorktreesShareTheExcludeFile(t *testing.T) {
	f := newFixture(t, true)
	tree := f.path("tree")
	f.git(f.project, "worktree", "add", "-q", tree)
	f.run()
	f.want(f.runIn(tree, false), ".claude/skills create", ".claude/settings.json create")
	f.clean(tree)
	f.declare()
	f.run() // removes the links in the main checkout only
	if !strings.Contains(f.read("project/.git/info/exclude"), "/.claude/skills\n") {
		t.Fatal("dropped an entry the worktree needs")
	}
	f.clean(tree)
	f.runIn(tree, false)
	if strings.Contains(f.read("project/.git/info/exclude"), "nexora") {
		t.Fatal("entry kept after the last worktree")
	}
}

func TestExcludeFile(t *testing.T) {
	f := newFixture(t, true)
	f.write("project/.git/info/exclude", "/mine")
	odd := "odd [a]*?"
	if runtime.GOOS == "windows" {
		odd = "odd [a]"
	}
	f.declare(odd + "=skills")
	f.run()
	f.clean(f.project)
	if !strings.HasPrefix(f.read("project/.git/info/exclude"), "/mine\n") {
		t.Fatal("user content changed")
	}
	f.write("project/odd a", "not hidden")
	if out := f.git(f.project, "status", "--porcelain"); !strings.Contains(out, "odd a") {
		t.Fatalf("pattern is not literal: %q", out)
	}
	f.remove("project/odd a")
	f.declare()
	f.run()
	if got := f.read("project/.git/info/exclude"); got != "/mine\n" {
		t.Fatalf("exclude: %q", got)
	}

	// A damaged block stops the run before any link is made.
	f.write("project/.git/info/exclude", excludeBegin+"\n/x\n")
	f.declare(".claude/skills=skills")
	declared, err := Resolve(f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), f.project, declared, false); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.path("project/.claude")); !os.IsNotExist(err) {
		t.Fatal("linked despite the error")
	}
}

func TestSubfoldersOfOneRepository(t *testing.T) {
	f := newFixture(t, true)
	f.write("project/a/keep", "")
	f.write("project/b/keep", "")
	f.git(f.project, "add", ".")
	f.git(f.project, "commit", "-qm", "folders")
	a, b := f.path("project/a"), f.path("project/b")
	f.runIn(a, false)
	f.runIn(b, false)
	f.clean(f.project)
	f.declare()
	f.want(f.runIn(a, false), ".claude/settings.json remove", ".claude/skills remove")
	if f.read("project/b/.claude/settings.json") != "{}\n" {
		t.Fatal("removed another folder's link")
	}
	f.clean(f.project)
}

func TestFolderWithoutGit(t *testing.T) {
	f := newFixture(t, false)
	f.want(f.run(), ".claude/skills create", ".claude/settings.json create")
	f.settled()
	f.declare()
	f.want(f.run(), ".claude/settings.json remove", ".claude/skills remove")
}

func TestIgnoresGitHookEnvironment(t *testing.T) {
	f := newFixture(t, true)
	other := f.path("other-repo")
	f.git(f.root, "init", "-q", other)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	f.run()
	if _, err := os.Stat(f.path("project/.git/nexora/links.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, ".git", "nexora")); !os.IsNotExist(err) {
		t.Fatal("used the repository named by GIT_DIR")
	}
}

func TestBrokenWorktreeIsAnError(t *testing.T) {
	f := newFixture(t, false)
	f.write("project/.git", "gitdir: /nonexistent/.git/worktrees/x\n")
	declared, err := Resolve(f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), f.project, declared, false); err == nil {
		t.Fatal("accepted a checkout without its Git directory")
	}
	if _, err := os.Lstat(f.path("project/.claude")); !os.IsNotExist(err) {
		t.Fatal("wrote to a broken checkout")
	}
}

func TestResolve(t *testing.T) {
	f := newFixture(t, false)
	f.declare("a=absent")
	if _, err := Resolve(f.cfg); err == nil {
		t.Fatal("accepted a missing source")
	}
	outside := f.path("outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	f.write("evil/keep", "")
	f.symlink("../outside", "evil/escape")
	f.cfg.Packs[0].Path = "../evil"
	f.declare("a=escape")
	if _, err := Resolve(f.cfg); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("accepted an escaping source: %v", err)
	}
	f.cfg.Packs[0].Path = ".." // a pack that contains the project
	f.declare("self=.")
	f.want(f.run(), "self conflict")
}
