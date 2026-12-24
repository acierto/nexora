package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinksConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nexora.yaml")
	load := func(links string) (Config, error) {
		t.Helper()
		data := "schema_version: 1\nproject: x\npacks:\n  - {id: shared, path: ../absent}\nlinks:\n" + links
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(file)
	}
	cfg, err := load("  - {to: .claude/skills/, pack: shared, from: ./claude/skills}\n  - {to: .workflow, pack: shared, from: .}\n")
	if err != nil {
		t.Fatal(err) // valid without sources, and without the pack on disk
	}
	if cfg.Links[0].To != ".claude/skills" || cfg.Links[0].From != "claude/skills" || cfg.Links[1].From != "." {
		t.Fatalf("not normalized: %+v", cfg.Links)
	}
	for _, to := range []string{"", ".", "/abs", "../other", "a/../../b", `a\\b`, "C:/x", ".git/hooks", "sub/.GIT/x", ".nexora", ".Nexora/links.json", "a.", "a /b", `a\nb`, `a\u200Cb`} {
		if _, err := load("  - {to: \"" + to + "\", pack: shared, from: x}\n"); err == nil || !strings.Contains(err.Error(), "links") {
			t.Errorf("to %q: %v", to, err)
		}
	}
	for _, from := range []string{"", "/abs", "..", "a/../../b", `a\\b`} {
		if _, err := load("  - {to: a, pack: shared, from: \"" + from + "\"}\n"); err == nil {
			t.Errorf("accepted from %q", from)
		}
	}
	for name, links := range map[string]string{
		"unknown pack": "  - {to: a, pack: other, from: x}\n",
		"equal":        "  - {to: a, pack: shared, from: x}\n  - {to: A, pack: shared, from: y}\n",
		"nested":       "  - {to: .claude/skills, pack: shared, from: x}\n  - {to: .claude, pack: shared, from: y}\n",
		"unknown key":  "  - {to: a, pack: shared, from: x, force: true}\n",
	} {
		if _, err := load(links); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if _, err := load("  - {to: a/b, pack: shared, from: x}\n  - {to: a/bc, pack: shared, from: y}\n"); err != nil {
		t.Errorf("siblings sharing a name prefix: %v", err)
	}
	for name, packs := range map[string]string{"duplicate": "  - {id: a, path: x}\n  - {id: a, path: y}\n", "no path": "  - {id: a}\n", "no id": "  - {path: a}\n",
		"ref only": "  - {id: a, path: x, ref: main}\n", "option as git": "  - {id: a, git: --upload-pack=x}\n", "option as ref": "  - {id: a, git: x, ref: -f}\n",
		"password": "  - {id: a, git: 'https://me:secret@example.com/x'}\n", "token": "  - {id: a, git: 'https://token@example.com/x'}\n"} {
		if err := os.WriteFile(file, []byte("schema_version: 1\nproject: x\nlinks:\n  - {to: a, pack: a, from: x}\npacks:\n"+packs), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(file); err == nil {
			t.Errorf("accepted pack with %s", name)
		}
	}
	for _, git := range []string{"git@example.com:team/pack.git", "https://example.com/team/pack.git", "ssh://git@example.com/pack.git"} {
		if err := os.WriteFile(file, []byte("schema_version: 1\nproject: x\nlinks:\n  - {to: a, pack: a, from: x}\npacks:\n  - {id: a, git: '"+git+"'}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(file); err != nil {
			t.Error(git, err)
		}
	}
}
