package links

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// withCopies makes every link a copy, as on a Windows system without symlinks.
func withCopies(t *testing.T) {
	old := connect
	connect = func(source, file string, _ bool) (entry, error) { return makeCopy(source, file) }
	t.Cleanup(func() { connect = old })
}

func TestCopies(t *testing.T) {
	f := newFixture(t, true)
	withCopies(t)
	f.symlink("../../other/x", "pack/skills/review/linked.md") // stays in the pack
	f.packBefore = f.packDigest()
	f.want(f.run(), ".claude/skills create", ".claude/settings.json create")
	if f.read("project/.claude/skills/review/linked.md") != "other\n" {
		t.Fatal("a link inside the pack was not followed")
	}
	f.clean(f.project)
	f.settled()

	// The pack changes: files are updated, added and removed.
	f.write("pack/skills/review/SKILL.md", "v2\n")
	f.write("pack/skills/new/SKILL.md", "new\n")
	f.remove("pack/skills/review/linked.md")
	f.packBefore = f.packDigest()
	if res := f.runIn(f.project, true); res.Links[0].Action != Refresh || res.Links[0].Method != methodCopy {
		t.Fatalf("%+v", res.Links[0])
	}
	f.want(f.run(), ".claude/skills refresh", ".claude/settings.json unchanged")
	if f.read("project/.claude/skills/review/SKILL.md") != "v2\n" || f.read("project/.claude/skills/new/SKILL.md") != "new\n" {
		t.Fatal("not refreshed")
	}
	if exists(f.path("project/.claude/skills/review/linked.md")) {
		t.Fatal("removed pack file kept")
	}
	f.settled()

	// Edited, extended or shortened copies belong to the user.
	for name, edit := range map[string]func(*fixture){
		"edited":  func(f *fixture) { f.write("project/.claude/skills/new/SKILL.md", "mine") },
		"added":   func(f *fixture) { f.write("project/.claude/skills/mine.md", "mine") },
		"deleted": func(f *fixture) { f.remove("project/.claude/skills/new/SKILL.md") },
		"linked":  func(f *fixture) { f.symlink("x", "project/.claude/skills/link") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, true)
			f.write("pack/skills/new/SKILL.md", "new\n")
			f.packBefore = f.packDigest()
			f.run()
			edit(f)
			f.want(f.run(), ".claude/skills conflict", ".claude/settings.json unchanged")
			f.declare()
			f.run()
			if !exists(f.path("project/.claude/skills/review/SKILL.md")) {
				t.Fatal("an edited copy was removed")
			}
		})
	}

	f.declare(".claude/settings.json=settings.json")
	f.want(f.run(), ".claude/skills remove", ".claude/settings.json unchanged")
	if exists(f.path("project/.claude/skills")) {
		t.Fatal("copy still exists")
	}
	f.settled()
}

func TestCopyRefusesPackFilesFromOutside(t *testing.T) {
	f := newFixture(t, false)
	withCopies(t)
	f.write("secret/key", "secret")
	f.symlink("../../secret", "pack/skills/leak") // first: it skips the test where symlinks are not allowed
	f.write("pack/.git/HEAD", "")                 // the pack is a repository, so its folder is the limit
	if res := f.run(); res.Links[0].Action != Failed || !strings.Contains(res.Links[0].Reason, "outside the pack") {
		t.Fatalf("%+v", res.Links[0])
	}
	if exists(f.path("project/.claude/skills")) {
		t.Fatal("a partial copy was left")
	}
	f.remove("pack/skills/leak")
	f.symlink("..", "pack/skills/loop")
	if res := f.run(); res.Links[0].Action != Failed || !strings.Contains(res.Links[0].Reason, "link to itself") {
		t.Fatalf("%+v", res.Links[0])
	}
	f.remove("pack/skills/loop")
	f.remove("pack/.git/HEAD")
	f.remove("pack/.git")
	if entries, _ := filepath.Glob(f.path("project/.claude/.nexora-*")); len(entries) != 0 {
		t.Fatal("temporary files left:", entries)
	}
}

func TestParallelWorktreesKeepAllExcludes(t *testing.T) {
	f := newFixture(t, true)
	trees := []string{}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		f.git(f.project, "worktree", "add", "-q", f.path("tree-"+n))
		trees = append(trees, f.path("tree-"+n))
	}
	var wait sync.WaitGroup
	for i, tree := range trees {
		wait.Add(1)
		go func() {
			defer wait.Done()
			to := "link-" + string(rune('a'+i))
			if _, err := Run(context.Background(), tree, []Declared{{To: to, Source: f.path("pack/skills")}}, false); err != nil {
				t.Error(err)
			}
		}()
	}
	wait.Wait()
	for _, tree := range trees {
		f.clean(tree)
	}
	if exists(f.path("project/.git/nexora/lock")) {
		t.Fatal("lock left behind")
	}
}

func TestGitPack(t *testing.T) {
	f := newFixture(t, true)
	t.Setenv("NEXORA_PACK_CACHE", f.path("cache"))
	remote := f.path("remote")
	if err := os.CopyFS(remote, os.DirFS(f.path("pack"))); err != nil {
		t.Fatal(err)
	}
	f.git(f.root, "init", "-q", remote)
	f.git(remote, "add", ".")
	f.git(remote, "commit", "-qm", "one")
	f.cfg.Packs[0].Git = remote
	// Git for Windows converts line endings by default; a pack must keep its own.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.autocrlf")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	download := func(warnings int) {
		t.Helper()
		got, err := Download(context.Background(), f.cfg)
		if err != nil || len(got) != warnings {
			t.Fatal(got, err)
		}
	}
	// The local folder wins and nothing is downloaded.
	download(0)
	if exists(f.path("cache")) {
		t.Fatal("downloaded although the local folder exists")
	}
	f.cfg.Packs[0].Path = "../not-here"
	if _, err := Resolve(f.cfg); !errors.Is(err, ErrNotDownloaded) {
		t.Fatal(err)
	}
	download(0)
	f.want(f.run(), ".claude/skills create", ".claude/settings.json create")
	if dest, _ := os.Readlink(f.path("project/.claude/skills")); !filepath.IsAbs(dest) || !strings.HasPrefix(dest, f.path("cache")) {
		t.Fatalf("dest: %s", dest)
	}
	f.write("remote/skills/review/SKILL.md", "remote v2\n")
	f.git(remote, "commit", "-qam", "two")
	download(0)
	if f.read("project/.claude/skills/review/SKILL.md") != "remote v2\n" {
		t.Fatal("not updated")
	}
	f.settled()

	// A failed update keeps the earlier download.
	if err := os.Rename(remote, remote+"-gone"); err != nil {
		t.Fatal(err)
	}
	download(1)
	if f.read("project/.claude/skills/review/SKILL.md") != "remote v2\n" {
		t.Fatal("download lost")
	}
	f.cfg.Packs[0].Ref = "other" // never downloaded
	if _, err := Download(context.Background(), f.cfg); err == nil {
		t.Fatal("accepted a missing first download")
	}
	if left, _ := filepath.Glob(f.path("cache/.download-*")); len(left) != 0 {
		t.Fatal("partial downloads left", left)
	}
}
