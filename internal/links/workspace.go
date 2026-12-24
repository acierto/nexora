package links

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/acierto/nexora/internal/config"
)

// States of a project.
const (
	Connected   = "connected"
	Missing     = "missing"
	Broken      = "broken"
	Conflicting = "conflicting"
	Excluded    = "excluded"
)

// Project is one checkout or included folder of a workspace.
type Project struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
	Result
}

// Problems reports whether the project needs the user's attention.
func (p Project) Problems() bool { return p.Error != "" || p.Result.Problems() }

// Summary describes the project's working links and how they are made.
func (p Project) Summary() string {
	if p.State == Excluded || p.Error != "" {
		return "-"
	}
	ok, total := 0, 0
	methods := []string{}
	for _, l := range p.Links {
		if l.Action == Remove || l.Action == Release {
			continue
		}
		total++
		if l.Action == Unchanged || l.Action == Record {
			ok++
			if !slices.Contains(methods, l.Method) {
				methods = append(methods, l.Method)
			}
		}
	}
	text := fmt.Sprintf("%d of %d", ok, total)
	if ok > 0 {
		sort.Strings(methods)
		text += " (" + strings.Join(methods, ", ") + ")"
	}
	return text
}

// Note describes a planned link as a state, for a report that changes nothing.
func (l Link) Note() string {
	switch l.Action {
	case Create:
		return "missing"
	case Replace:
		return "broken or outdated"
	case Refresh:
		return "the copy is out of date"
	case Record:
		return "works, but was not made by Nexora; nexora link will manage it"
	case Remove:
		return "no longer configured; nexora link will remove it"
	case Release:
		return "no longer configured; " + l.Reason
	}
	return l.Reason
}

// WorkspaceResult describes every project of a workspace.
type WorkspaceResult struct {
	Workspace string    `json:"workspace"`
	Projects  []Project `json:"projects"`
	Warnings  []string  `json:"warnings"`
}

func (r WorkspaceResult) Changed() bool {
	return slices.ContainsFunc(r.Projects, func(p Project) bool { return p.Changed() })
}

func (r WorkspaceResult) Problems() bool { return slices.ContainsFunc(r.Projects, Project.Problems) }

// Healthy reports whether every project is connected or excluded.
func (r WorkspaceResult) Healthy() bool {
	return !slices.ContainsFunc(r.Projects, func(p Project) bool { return p.State != Connected && p.State != Excluded })
}

// ResolveAll checks the sources of all links, including those of single projects.
func ResolveAll(cfg config.Config) error {
	all := slices.Clone(cfg.Links)
	if cfg.Workspace != nil {
		for _, name := range sortedKeys(cfg.Workspace.Projects) {
			all = append(all, cfg.Workspace.Projects[name].Links...)
		}
	}
	_, err := resolve(cfg, all)
	return err
}

// Status reports the state of the configured folder or workspace without writing.
func Status(ctx context.Context, cfg config.Config) (WorkspaceResult, error) {
	if cfg.Workspace != nil {
		return RunWorkspace(ctx, cfg, true)
	}
	declared, err := Resolve(cfg)
	if err != nil {
		return WorkspaceResult{}, err
	}
	project := Project{Name: cfg.Project}
	project.run(ctx, cfg.Dir, declared, true)
	return WorkspaceResult{Workspace: cfg.Dir, Projects: []Project{project}, Warnings: []string{}}, nil
}

// RunWorkspace links every project below the configuration's folder. A project
// that fails is reported and does not stop the others.
func RunWorkspace(ctx context.Context, cfg config.Config, check bool) (WorkspaceResult, error) {
	if err := ResolveAll(cfg); err != nil {
		return WorkspaceResult{}, err
	}
	root, err := filepath.EvalSymlinks(cfg.Dir)
	if err != nil {
		return WorkspaceResult{}, err
	}
	res := WorkspaceResult{Workspace: root, Projects: []Project{}, Warnings: []string{}}
	names, warnings, err := discover(ctx, root)
	if err != nil {
		return WorkspaceResult{}, err
	}
	res.Warnings = append(res.Warnings, warnings...)
	unsafe := map[string]string{}
	for _, name := range cfg.Workspace.Include {
		if slices.Contains(names, name) {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if errors.Is(err, os.ErrNotExist) {
			res.Warnings = append(res.Warnings, "included folder "+name+" does not exist")
			continue
		}
		names = append(names, name)
		if reason := parentProblem(root, name); reason != "" {
			unsafe[name] = reason
		} else if err != nil {
			unsafe[name] = err.Error()
		} else if !info.IsDir() {
			unsafe[name] = "it is a link or a file, not a real folder"
		}
	}
	sort.Strings(names)
	for _, name := range sortedKeys(cfg.Workspace.Projects) {
		if !slices.Contains(names, name) {
			res.Warnings = append(res.Warnings, "configured project "+name+" was not found")
		}
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		project := Project{Name: name, Result: Result{Links: []Link{}}}
		if reason := unsafe[name]; reason != "" && !cfg.Workspace.Excludes(name) {
			project.fail(errors.New(reason))
		} else {
			project.runConfigured(ctx, cfg, root, check)
		}
		res.Projects = append(res.Projects, project)
	}
	return res, nil
}

// runConfigured applies the workspace's links and exceptions to one project.
func (p *Project) runConfigured(ctx context.Context, cfg config.Config, root string, check bool) {
	if cfg.Workspace.Excludes(p.Name) {
		p.State = Excluded
		return
	}
	dir := filepath.Join(root, filepath.FromSlash(p.Name))
	c, err := findCheckout(ctx, dir)
	if err != nil {
		p.fail(err)
		return
	}
	main := mainCheckout(root, c)
	if main != "" && cfg.Workspace.Excludes(main) {
		p.State = Excluded
		return
	}
	declared, err := resolve(cfg, cfg.ProjectLinks(p.Name, main))
	if err != nil {
		p.fail(err)
		return
	}
	p.run(ctx, dir, declared, check)
}

func (p *Project) fail(err error) { p.State, p.Error = Broken, err.Error() }

func (p *Project) run(ctx context.Context, dir string, declared []Declared, check bool) {
	result, err := Run(ctx, dir, declared, check)
	if result.Links == nil {
		result.Links = []Link{}
	}
	p.Result = result
	if err != nil {
		p.fail(err)
		return
	}
	p.State = Connected
	for _, l := range result.Links {
		switch {
		case l.Action == Conflict:
			p.State = Conflicting
			return
		case l.Action == Failed || check && (l.Action == Replace || l.Action == Refresh):
			p.State = Broken
		case check && l.Action == Create && p.State == Connected:
			p.State = Missing
		}
	}
}

// mainCheckout names the main checkout of a worktree, or "" if the project is not
// a worktree or its main checkout is outside the workspace.
func mainCheckout(root string, c checkout) string {
	if c.gitDir == "" || filepath.Clean(c.gitDir) == filepath.Clean(c.commonDir) || filepath.Base(c.commonDir) != ".git" {
		return ""
	}
	main, err := filepath.EvalSymlinks(filepath.Dir(c.commonDir))
	if err != nil || !within(root, main) {
		return ""
	}
	rel, err := filepath.Rel(root, main)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// discover returns the relative paths of all Git checkouts below root, including
// nested clones and worktrees. It does not follow links or enter installed
// packages. Clones in folders that their surrounding repository ignores are
// usually downloaded dependencies, so only worktrees are looked for there.
func discover(ctx context.Context, root string) (names, warnings []string, err error) {
	found, ignored := map[string]bool{}, map[string]bool{}
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if file == root {
			return err
		}
		rel, relErr := filepath.Rel(root, file)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			warnings = append(warnings, "cannot read "+rel)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		switch d.Name() {
		case ".git", "node_modules", ".venv", ".nexora":
			return fs.SkipDir
		}
		if exists(filepath.Join(file, "pyvenv.cfg")) {
			return fs.SkipDir
		}
		if ignored[file] {
			for _, tree := range shallowWorktrees(file, 2) {
				found[tree] = true
			}
			return fs.SkipDir
		}
		if exists(filepath.Join(file, ".git")) {
			found[file] = true
			// Errors are reported when the project itself is processed.
			if c, err := findCheckout(ctx, file); err == nil {
				for _, tree := range liveWorktrees(c) {
					if within(root, tree) && tree != root {
						found[tree] = true
					}
				}
				out, err := git(ctx, file, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
				if err != nil {
					return err
				}
				for _, path := range strings.Split(string(out), "\x00") {
					if strings.HasSuffix(path, "/") {
						ignored[filepath.Join(file, filepath.FromSlash(path))] = true
					}
				}
			}
		}
		return nil
	})
	for file := range found {
		rel, relErr := filepath.Rel(root, file)
		if relErr != nil {
			return nil, nil, relErr
		}
		names = append(names, filepath.ToSlash(rel))
	}
	sort.Strings(names)
	return names, warnings, err
}

// shallowWorktrees finds folders up to depth levels below dir whose .git is a
// file, including worktrees whose repository no longer exists.
func shallowWorktrees(dir string, depth int) []string {
	info, err := os.Lstat(filepath.Join(dir, ".git"))
	if err == nil {
		if info.Mode().IsRegular() {
			return []string{dir}
		}
		return nil // a clone: do not look inside
	}
	if depth == 0 {
		return nil
	}
	out := []string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && e.Name() != "node_modules" {
			out = append(out, shallowWorktrees(filepath.Join(dir, e.Name()), depth-1)...)
		}
	}
	return out
}

// liveWorktrees returns the existing worktrees that a repository has registered.
func liveWorktrees(c checkout) []string {
	out := []string{}
	admin := filepath.Join(c.commonDir, "worktrees")
	entries, _ := os.ReadDir(admin)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(admin, e.Name(), "gitdir"))
		if err != nil {
			continue
		}
		file := filepath.FromSlash(strings.TrimSpace(string(data)))
		if !filepath.IsAbs(file) {
			file = filepath.Join(admin, e.Name(), file)
		}
		if dir, err := filepath.EvalSymlinks(filepath.Dir(file)); err == nil && exists(filepath.Join(dir, ".git")) {
			out = append(out, dir)
		}
	}
	return out
}

func exists(file string) bool { _, err := os.Lstat(file); return err == nil }

func sortedKeys[V any](m map[string]V) []string {
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
