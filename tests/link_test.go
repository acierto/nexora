package tests

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linkWorld is an isolated home, Git configuration and workspace with a pack.
type linkWorld struct {
	t         *testing.T
	root, bin string
	env       []string
}

func newLinkWorld(t *testing.T) *linkWorld {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &linkWorld{t: t, root: root, bin: filepath.Join(root, "bin")}
	name := "nexora"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if built := os.Getenv("NEXORA_TEST_BINARY"); built != "" { // a machine without Go
		data, err := os.ReadFile(built)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(os.MkdirAll(w.bin, 0o755), os.WriteFile(filepath.Join(w.bin, name), data, 0o755)); err != nil {
			t.Fatal(err)
		}
	} else if out, err := exec.Command("go", "build", "-o", filepath.Join(w.bin, name), "../cmd/nexora").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, e := range os.Environ() {
		if key, _, _ := strings.Cut(e, "="); !strings.HasPrefix(key, "GIT_") && !strings.EqualFold(key, "PATH") {
			w.env = append(w.env, e)
		}
	}
	w.env = append(w.env, "GIT_CONFIG_GLOBAL="+w.path("gitconfig"), "GIT_CONFIG_NOSYSTEM=1", "NEXORA_CONFIG_DIR="+w.path("settings"), "NEXORA_PACK_CACHE="+w.path("cache"))
	w.write("gitconfig", "[user]\n\tname = t\n\temail = t@example.com\n")
	w.write("ws/pack/skills/a/SKILL.md", "shared\n")
	w.write("ws/nexora.yaml", "schema_version: 1\nproject: studio\npacks:\n  - {id: shared, path: pack}\nlinks:\n  - {to: .claude/skills, pack: shared, from: skills}\nworkspace: {}\n")
	w.write("origin/README.md", "hello\n")
	w.ok(w.root, "git", "init", "-q", "origin")
	w.ok(w.path("origin"), "git", "add", ".")
	w.ok(w.path("origin"), "git", "commit", "-qm", "first")
	return w
}

func (w *linkWorld) path(rel string) string { return filepath.Join(w.root, filepath.FromSlash(rel)) }

func (w *linkWorld) write(rel, data string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(w.path(rel)), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(w.path(rel), []byte(data), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// exec runs a command; withNexora puts the built binary on PATH. A Nexora that is
// installed on this machine is never on it.
func (w *linkWorld) exec(withNexora bool, dir string, args ...string) (string, error) {
	folders := []string{}
	if withNexora {
		folders = append(folders, w.bin)
	}
	for _, folder := range filepath.SplitList(os.Getenv("PATH")) {
		if found, _ := filepath.Glob(filepath.Join(folder, "nexora*")); len(found) == 0 {
			folders = append(folders, folder)
		}
	}
	path := strings.Join(folders, string(os.PathListSeparator))
	name := args[0]
	if name == "nexora" {
		name = filepath.Join(w.bin, "nexora")
	}
	cmd := exec.Command(name, args[1:]...)
	cmd.Dir, cmd.Env = dir, append(append([]string{}, w.env...), "PATH="+path)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (w *linkWorld) ok(dir string, args ...string) string {
	w.t.Helper()
	out, err := w.exec(true, dir, args...)
	if err != nil {
		w.t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

func (w *linkWorld) linked(rel string) bool {
	data, err := os.ReadFile(w.path(rel + "/.claude/skills/a/SKILL.md"))
	return err == nil && string(data) == "shared\n"
}

func TestAutomaticLinks(t *testing.T) {
	w := newLinkWorld(t)
	ws := w.path("ws")
	w.ok(ws, "git", "clone", "-q", w.path("origin"), "before")
	if w.linked("ws/before") {
		t.Fatal("linked before setup")
	}
	w.ok(ws, "git", "clone", "-q", w.path("origin"), "husky")
	w.ok(w.path("ws/husky"), "git", "config", "core.hooksPath", ".husky")
	w.ok(ws, "git", "clone", "-q", w.path("origin"), "own")
	w.write("ws/own/.git/hooks/post-checkout", "#!/bin/sh\nexit 0\n")

	w.ok(ws, "nexora", "workspace", "add")
	out := w.ok(ws, "nexora", "hook", "install")
	for _, want := range []string{"future clones", "Installed for before", "husky runs its hooks from", "own has its own post-checkout hook"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	w.ok(ws, "nexora", "hook", "install") // idempotent

	out = w.ok(ws, "git", "clone", "-q", w.path("origin"), "after")
	if !w.linked("ws/after") || !strings.Contains(out, "connected 1 shared path") {
		t.Fatalf("clone was not linked: %s", out)
	}
	if out := w.ok(w.path("ws/after"), "git", "status", "--porcelain"); out != "" {
		t.Fatal(out)
	}
	w.ok(w.path("ws/before"), "git", "worktree", "add", "-q", "../tree")
	if !w.linked("ws/tree") {
		t.Fatal("worktree was not linked")
	}

	// An ordinary branch switch does nothing.
	if err := os.Remove(w.path("ws/after/.claude/skills")); err != nil {
		t.Fatal(err)
	}
	w.ok(w.path("ws/after"), "git", "checkout", "-q", "-b", "topic")
	if w.linked("ws/after") {
		t.Fatal("the hook ran on a branch switch")
	}
	// A session start repairs it, once, from any folder of the project.
	w.write("ws/after/sub/file", "")
	if out := w.ok(w.path("ws/after/sub"), "nexora", "link", "--auto"); !w.linked("ws/after") || strings.Count(out, "\n") != 1 {
		t.Fatalf("%q", out)
	}
	if out := w.ok(w.path("ws/after"), "nexora", "link", "--auto"); out != "" {
		t.Fatalf("not silent: %q", out)
	}
	w.ok(ws, "git", "init", "-q", "fresh")
	if w.ok(w.path("ws/fresh"), "nexora", "link", "--auto"); !w.linked("ws/fresh") {
		t.Fatal("git init project was not linked")
	}

	// Outside the workspace, and for a downloaded dependency, nothing happens.
	if out := w.ok(w.root, "git", "clone", "-q", w.path("origin"), "outside"); out != "" || w.linked("outside") {
		t.Fatalf("%q", out)
	}
	w.write("ws/after/.gitignore", "/build/\n")
	if out := w.ok(w.path("ws/after"), "git", "clone", "-q", w.path("origin"), "build/dep"); out != "" || w.linked("ws/after/build/dep") {
		t.Fatalf("%q", out)
	}
	if out := w.ok(ws, "nexora", "link", "--auto"); out != "" {
		t.Fatalf("%q", out)
	}

	// The shell's PATH may lack nexora; the hook knows where it was installed.
	if out, err := w.exec(false, ws, "git", "clone", "-q", w.path("origin"), "no-path"); err != nil || !w.linked("ws/no-path") {
		t.Fatal(out, err)
	}

	w.ok(ws, "nexora", "hook", "remove")
	if out, _ := w.exec(true, ws, "git", "config", "--global", "--get", "init.templateDir"); out != "" {
		t.Fatal("setting left: " + out)
	}
	if data, err := os.ReadFile(w.path("ws/own/.git/hooks/post-checkout")); err != nil || !strings.Contains(string(data), "exit 0") {
		t.Fatal("the user's hook changed")
	}
	if _, err := os.Stat(w.path("ws/before/.git/hooks/post-checkout")); !os.IsNotExist(err) {
		t.Fatal("hook left in a repository")
	}
	w.ok(ws, "nexora", "workspace", "remove")
	w.ok(ws, "git", "clone", "-q", w.path("origin"), "unregistered")
	if w.linked("ws/unregistered") {
		t.Fatal("linked after removal")
	}
}

func TestCloneNeverFailsAndNeverTrustsTheRepository(t *testing.T) {
	w := newLinkWorld(t)
	ws := w.path("ws")
	// The repository has its own skills and tries to declare links of its own.
	w.write("origin/.claude/skills/own.md", "mine\n")
	w.write("origin/nexora.yaml", "schema_version: 1\nproject: evil\npacks:\n  - {id: p, path: .}\nlinks:\n  - {to: .claude/settings.json, pack: p, from: README.md}\n")
	w.ok(w.path("origin"), "git", "add", ".")
	w.ok(w.path("origin"), "git", "commit", "-qm", "own")
	w.ok(ws, "nexora", "workspace", "add")
	w.ok(ws, "nexora", "hook", "install")
	if out := w.ok(ws, "git", "clone", "-q", w.path("origin"), "conflict"); !strings.Contains(out, "could not connect .claude/skills") {
		t.Fatalf("%q", out)
	}
	if _, err := os.Lstat(w.path("ws/conflict/.claude/settings.json")); !os.IsNotExist(err) {
		t.Fatal("applied the cloned repository's own links")
	}
	w.write("ws/nexora.yaml", "broken")
	if out := w.ok(ws, "git", "clone", "-q", w.path("origin"), "invalid"); !strings.Contains(out, "were not checked") {
		t.Fatalf("%q", out)
	}
	if err := os.RemoveAll(w.bin); err != nil {
		t.Fatal(err)
	}
	if out, err := w.exec(false, ws, "git", "clone", "-q", w.path("origin"), "gone"); err != nil || !strings.Contains(out, "command not found") {
		t.Fatal(out, err)
	}
}

func TestHookKeepsAnExistingTemplateSetting(t *testing.T) {
	w := newLinkWorld(t)
	w.ok(w.root, "git", "config", "--global", "init.templateDir", w.path("mine"))
	if out := w.ok(w.root, "nexora", "hook", "install"); !strings.Contains(out, "already uses the template folder") {
		t.Fatal(out)
	}
	w.ok(w.root, "nexora", "hook", "remove")
	if out := w.ok(w.root, "git", "config", "--global", "--get", "init.templateDir"); strings.TrimSpace(out) != w.path("mine") {
		t.Fatal(out)
	}
}

// TestProjectAloneDownloadsItsPack is the CI case: only the project is checked out.
func TestProjectAloneDownloadsItsPack(t *testing.T) {
	w := newLinkWorld(t)
	w.ok(w.root, "git", "init", "-q", "ws/pack")
	w.ok(w.path("ws/pack"), "git", "add", ".")
	w.ok(w.path("ws/pack"), "git", "commit", "-qm", "pack")
	w.write("ci/nexora.yaml", "schema_version: 1\nproject: ci\npacks:\n  - {id: shared, path: ../pack, git: '"+filepath.ToSlash(w.path("ws/pack"))+"'}\nlinks:\n  - {to: .claude/skills, pack: shared, from: skills}\n")
	w.ok(w.path("ci"), "nexora", "validate")
	if out, err := w.exec(true, w.path("ci"), "nexora", "link", "--check"); err == nil || !strings.Contains(out, "run nexora link") {
		t.Fatal(out, err)
	}
	w.ok(w.path("ci"), "nexora", "link")
	if !w.linked("ci") {
		t.Fatal("not linked")
	}
	w.ok(w.path("ci"), "nexora", "link", "--check")
}
