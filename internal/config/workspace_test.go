package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nexora.yaml")
	base := "schema_version: 1\nproject: x\npacks:\n  - {id: s, path: pack}\nlinks:\n  - {to: a, pack: s, from: a}\n  - {to: b/c, pack: s, from: c}\n"
	load := func(data string) (Config, error) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(file)
	}
	if cfg, err := load(base); err != nil || cfg.Workspace != nil {
		t.Fatal(cfg.Workspace, err)
	}
	if cfg, err := load(base + "workspace: {}\n"); err != nil || cfg.Workspace == nil {
		t.Fatal("an empty workspace must still be a workspace", err)
	}
	cfg, err := load(base + `workspace:
  include: [docs/]
  exclude: ["scratch/*", old]
  projects:
    team/api:
      skip: [b/c]
      links:
        - {to: b, pack: s, from: b}
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ProjectLinks("team/api", ""); len(got) != 2 || got[0].To != "a" || got[1].To != "b" {
		t.Fatalf("%+v", got)
	}
	if got := cfg.ProjectLinks("tree", "team/api"); len(got) != 2 || got[1].To != "b" {
		t.Fatalf("a worktree must use its main checkout's exception: %+v", got)
	}
	if got := cfg.ProjectLinks("other", ""); len(got) != 2 || got[1].To != "b/c" {
		t.Fatalf("%+v", got)
	}
	for name, want := range map[string]bool{"old": true, "old/nested": true, "scratch": false, "scratch/a": true, "scratch/a/b": true, "older": false, "x/old": false} {
		if cfg.Workspace.Excludes(name) != want {
			t.Errorf("Excludes(%q) != %t", name, want)
		}
	}
	for name, extra := range map[string]string{
		"escaping include": "  include: [../x]\n",
		"escaping exclude": "  exclude: [../x]\n",
		"bad pattern":      "  exclude: [\"[\"]\n",
		"escaping project": "  projects: {../x: {skip: [a]}}\n",
		"unknown skip":     "  projects: {p: {skip: [typo]}}\n",
		"unknown pack":     "  projects: {p: {links: [{to: z, pack: other, from: z}]}}\n",
		"overlap":          "  projects: {p: {links: [{to: b, pack: s, from: z}]}}\n",
		"twice":            "  projects: {p: {skip: [a]}, ./p: {skip: [a]}}\n",
		"duplicate key":    "  projects: {p: {skip: [a]}, p: {skip: [a]}}\n",
		"unknown field":    "  projects: {p: {force: true}}\n",
		"null exception":   "  projects:\n    p:\n",
	} {
		if _, err := load(base + "workspace:\n" + extra); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if _, err := load("schema_version: 1\nproject: x\nworkspace: {}\n"); err == nil {
		t.Error("accepted a workspace without links")
	}
}
