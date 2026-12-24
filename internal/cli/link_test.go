package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkCommand(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	put(t, filepath.Join(root, "pack", "skills", "a", "SKILL.md"), "a")
	put(t, filepath.Join(root, "pack", "settings.json"), "{}")
	put(t, filepath.Join(project, "nexora.yaml"), "schema_version: 1\nproject: demo\npacks:\n  - {id: shared, path: ../pack}\nlinks:\n  - {to: .claude/skills, pack: shared, from: skills}\n  - {to: .claude/settings.json, pack: shared, from: settings.json}\n")
	put(t, filepath.Join(project, ".claude", "settings.json"), "mine")

	if code, out, err := invoke(t, project, "validate"); code != 0 || !strings.Contains(out, "Links: 2") || err != "" {
		t.Fatal(code, out, err)
	}
	for _, args := range [][]string{{"list"}, {"resolve"}, {"index"}, {"search", "--query", "x"}, {"sync", "--agent", "claude"}, {"mcp"}} {
		if code, out, err := invoke(t, project, args...); code != 1 || out != "" || !strings.Contains(err, "no knowledge source is configured") {
			t.Fatal(args, code, out, err)
		}
	}
	if code, out, _ := invoke(t, project, "link", "--check"); code != 1 || !strings.Contains(out, "would create") {
		t.Fatal(code, out)
	}
	if _, err := os.Lstat(filepath.Join(project, ".claude", "skills")); !os.IsNotExist(err) {
		t.Fatal("check wrote a link")
	}
	code, out, _ := invoke(t, project, "link", "--json")
	var result struct {
		Links []struct{ Path, Action, Reason string }
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || code != 1 || len(result.Links) != 2 {
		t.Fatal(code, out, err)
	}
	if result.Links[0].Action != "create" || result.Links[1].Action != "conflict" || result.Links[1].Reason == "" {
		t.Fatal(out)
	}
	if data, _ := os.ReadFile(filepath.Join(project, ".claude", "settings.json")); string(data) != "mine" {
		t.Fatal("replaced the project's file")
	}
	if err := os.Remove(filepath.Join(project, ".claude", "settings.json")); err != nil {
		t.Fatal(err)
	}
	if code, out, err := invoke(t, project, "link"); code != 0 || err != "" {
		t.Fatal(code, out, err)
	}
	if code, out, _ := invoke(t, project, "link", "--check"); code != 0 || !strings.Contains(out, "up to date") {
		t.Fatal(code, out)
	}
	if err := os.RemoveAll(filepath.Join(root, "pack", "skills")); err != nil {
		t.Fatal(err)
	}
	if code, _, err := invoke(t, project, "validate"); code != 1 || !strings.Contains(err, ".claude/skills") {
		t.Fatal(code, err)
	}
}

func TestWorkspaceCommands(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "pack", "skills", "a", "SKILL.md"), "a")
	put(t, filepath.Join(root, "hub", "file"), "")
	put(t, filepath.Join(root, "mine", ".claude", "skills", "own.md"), "mine")
	put(t, filepath.Join(root, "pack", "nexora.yaml"), "schema_version: 1\nproject: studio\npacks:\n  - {id: shared, path: pack}\nlinks:\n  - {to: .claude/skills, pack: shared, from: skills}\nworkspace:\n  include: [hub, mine]\n")
	// The configuration is stored in the pack; the link's folder is the workspace.
	if err := os.Symlink(filepath.Join("pack", "nexora.yaml"), filepath.Join(root, "nexora.yaml")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := invoke(t, root, "status")
	if code != 1 || errOut != "" || !strings.Contains(out, "missing") || !strings.Contains(out, "conflicting") || !strings.Contains(out, "a real folder exists") {
		t.Fatal(code, out, errOut)
	}
	if code, out, _ := invoke(t, root, "link", "--check"); code != 1 || !strings.Contains(out, "would create") {
		t.Fatal(code, out)
	}
	if _, err := os.Lstat(filepath.Join(root, "hub", ".claude")); !os.IsNotExist(err) {
		t.Fatal("a read-only command wrote a link")
	}
	if code, out, _ := invoke(t, root, "link"); code != 1 || !strings.Contains(out, "create") {
		t.Fatal(code, out)
	}
	if err := os.RemoveAll(filepath.Join(root, "mine")); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := invoke(t, root, "status"); code != 0 || !strings.Contains(out, "1 of 1 (symlink)") || !strings.Contains(out, "Warning: included folder mine") {
		t.Fatal(code, out)
	}
	code, out, _ = invoke(t, root, "status", "--json")
	var result struct {
		Projects []struct {
			Name, State string
			Links       []struct{ Path, Method string }
		}
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || code != 0 || len(result.Projects) != 1 || result.Projects[0].State != "connected" || result.Projects[0].Links[0].Method != "symlink" {
		t.Fatal(code, out, err)
	}
}
