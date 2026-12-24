package links

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/acierto/nexora/internal/config"
)

// Registry is the user's list of workspaces that automatic runs may change.
type Registry struct{ Dir string }

// DefaultRegistry is in the user's configuration folder.
func DefaultRegistry() (Registry, error) {
	if dir := os.Getenv("NEXORA_CONFIG_DIR"); dir != "" {
		return Registry{Dir: dir}, nil
	}
	dir, err := os.UserConfigDir()
	return Registry{Dir: filepath.Join(dir, "nexora")}, err
}

func (r Registry) file() string { return filepath.Join(r.Dir, "workspaces.json") }

// List returns the registered configuration files.
func (r Registry) List() ([]string, error) {
	data, err := os.ReadFile(r.file())
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var stored struct {
		Format     int      `json:"format"`
		Workspaces []string `json:"workspaces"`
	}
	if err := json.Unmarshal(data, &stored); err != nil || stored.Format != 1 {
		return nil, fmt.Errorf("%s is not a valid workspace list", r.file())
	}
	return append([]string{}, stored.Workspaces...), nil
}

func (r Registry) write(files []string) error {
	slices.Sort(files)
	data, err := json.MarshalIndent(map[string]any{"format": 1, "workspaces": files}, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(r.file(), append(data, '\n'))
}

// Add registers a configuration file that declares a workspace.
func (r Registry) Add(file string) error {
	cfg, err := config.Load(file)
	if err != nil {
		return err
	}
	if cfg.Workspace == nil {
		return fmt.Errorf("%s does not declare a workspace", file)
	}
	files, err := r.List()
	if err != nil || slices.Contains(files, file) {
		return err
	}
	return r.write(append(files, file))
}

// Remove forgets a configuration file, which need not exist anymore.
func (r Registry) Remove(file string) error {
	files, err := r.List()
	if err != nil {
		return err
	}
	i := slices.Index(files, file)
	if i < 0 {
		return fmt.Errorf("%s is not registered", file)
	}
	return r.write(slices.Delete(files, i, i+1))
}

// Auto links the project that contains dir if it is in a registered workspace.
// The project is nil when there is nothing Nexora may do here.
func Auto(ctx context.Context, r Registry, dir string) (*Project, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	files, err := r.List()
	if err != nil {
		return nil, err
	}
	chosen, root := "", ""
	for _, file := range files {
		at, err := filepath.EvalSymlinks(filepath.Dir(file))
		if err == nil && within(at, dir) && len(at) > len(root) { // the innermost workspace
			chosen, root = file, at
		}
	}
	if root == "" {
		return nil, nil
	}
	cfg, err := config.Load(chosen)
	if err != nil {
		return nil, err
	}
	if cfg.Workspace == nil {
		return nil, fmt.Errorf("%s no longer declares a workspace", chosen)
	}
	name, err := projectAt(ctx, cfg, root, dir)
	if err != nil || name == "" {
		return nil, err
	}
	project := &Project{Name: name, Result: Result{Links: []Link{}}}
	project.runConfigured(ctx, cfg, root, false)
	return project, nil
}

// projectAt names the innermost project containing dir, following the same rules
// as discover, or returns "".
func projectAt(ctx context.Context, cfg config.Config, root, dir string) (string, error) {
	for at := dir; at != root; at = filepath.Dir(at) {
		rel, err := filepath.Rel(root, at)
		if err != nil {
			return "", err
		}
		name := filepath.ToSlash(rel)
		if slices.Contains(cfg.Workspace.Include, name) {
			return name, nil
		}
		info, err := os.Lstat(filepath.Join(at, ".git"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		for _, part := range strings.Split(name, "/") {
			if part == "node_modules" || part == ".venv" || part == ".nexora" {
				return "", nil
			}
		}
		if info.Mode().IsRegular() {
			return name, nil // a worktree
		}
		ignored, err := ignoredByParent(ctx, root, at)
		if err != nil || ignored {
			return "", err
		}
		return name, nil
	}
	return "", nil
}

// ignoredByParent reports whether a clone lies in a folder that the repository
// around it, inside the workspace, ignores.
func ignoredByParent(ctx context.Context, root, dir string) (bool, error) {
	for at := filepath.Dir(dir); at != root && within(root, at); at = filepath.Dir(at) {
		if !exists(filepath.Join(at, ".git")) {
			continue
		}
		_, err := git(ctx, at, "check-ignore", "-q", "--", dir)
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return false, nil
		}
		return err == nil, err
	}
	return false, nil
}
