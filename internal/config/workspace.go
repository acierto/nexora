package config

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Workspace applies the links to every Git checkout below the configuration's
// folder. Project paths are relative to that folder and use /.
type Workspace struct {
	Include  []string                    `yaml:"include"`
	Exclude  []string                    `yaml:"exclude"`
	Projects map[string]ProjectException `yaml:"projects"`
}

// ProjectException changes the links of one project.
type ProjectException struct {
	Skip  []string `yaml:"skip"`
	Links []Link   `yaml:"links"`
}

func (w *Workspace) validate(shared []Link, packs map[string]bool) error {
	if len(shared) == 0 {
		return fmt.Errorf("workspace: links must list at least one shared link")
	}
	for i, include := range w.Include {
		clean, err := projectPath(include)
		if err != nil {
			return fmt.Errorf("workspace.include: %w", err)
		}
		w.Include[i] = clean
	}
	for i, pattern := range w.Exclude {
		clean, err := projectPath(pattern)
		if err == nil {
			_, err = path.Match(clean, "x")
		}
		if err != nil {
			return fmt.Errorf("workspace.exclude %q: %w", pattern, err)
		}
		w.Exclude[i] = clean
	}
	projects := map[string]ProjectException{}
	for name, exception := range w.Projects {
		clean, err := projectPath(name)
		if err != nil {
			return fmt.Errorf("workspace.projects: %w", err)
		}
		if _, dup := projects[clean]; dup {
			return fmt.Errorf("workspace.projects: %s is listed twice", clean)
		}
		for i, skip := range exception.Skip {
			skip = path.Clean(skip)
			if !slices.ContainsFunc(shared, func(l Link) bool { return l.To == skip }) {
				return fmt.Errorf("workspace.projects.%s: skip %s is not a shared link", clean, skip)
			}
			exception.Skip[i] = skip
		}
		if err := normalizeLinks(exception.Links, packs); err != nil {
			return fmt.Errorf("workspace.projects.%s: %w", clean, err)
		}
		if err := noOverlap(exception.apply(shared)); err != nil {
			return fmt.Errorf("workspace.projects.%s: %w", clean, err)
		}
		projects[clean] = exception
	}
	w.Projects = projects
	return nil
}

func projectPath(p string) (string, error) {
	clean := path.Clean(p)
	if p == "" || clean == "." || !fs.ValidPath(clean) || strings.Contains(p, `\`) {
		return "", fmt.Errorf("%q must be a relative path below the workspace, using /", p)
	}
	return clean, nil
}

// apply returns the shared links without the skipped ones, plus the project's own.
func (e ProjectException) apply(shared []Link) []Link {
	out := []Link{}
	for _, link := range shared {
		if !slices.Contains(e.Skip, link.To) {
			out = append(out, link)
		}
	}
	return append(out, e.Links...)
}

// ProjectLinks returns the links of a project. A worktree is looked up by its own
// name first, then by the name of its main checkout.
func (c Config) ProjectLinks(names ...string) []Link {
	for _, name := range names {
		if exception, ok := c.Workspace.Projects[name]; ok {
			return exception.apply(c.Links)
		}
	}
	return c.Links
}

// Excludes reports whether a pattern matches the project or a folder above it.
func (w Workspace) Excludes(name string) bool {
	for at := name; at != "." && at != ""; at = path.Dir(at) {
		for _, pattern := range w.Exclude {
			if ok, _ := path.Match(pattern, at); ok {
				return true
			}
		}
	}
	return false
}
