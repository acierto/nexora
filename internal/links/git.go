package links

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// checkout locates the Git data of a project folder. The zero gitDir means the
// folder is not in a Git repository.
type checkout struct {
	dir       string // physical project folder
	gitDir    string // this checkout's own Git directory
	commonDir string // shared by all worktrees of the repository
	prefix    string // project folder relative to the repository root, "" or "sub/"
}

func findCheckout(ctx context.Context, dir string) (checkout, error) {
	c := checkout{dir: dir}
	found, depth := false, 0
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			found = true
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return c, err
		}
		if at == filepath.Dir(at) {
			break
		}
		depth++
	}
	if !found {
		return c, nil
	}
	out, err := git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--show-prefix")
	if err != nil {
		return c, err
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	if len(lines) < 3 || lines[0] == "" || lines[1] == "" {
		return c, fmt.Errorf("git returned an unexpected repository location for %s", dir)
	}
	// Git skips an invalid .git and uses the next repository above it. Writing
	// there would change a different repository.
	if strings.Count(lines[2], "/") != depth {
		return c, fmt.Errorf("the .git of %s is not a valid repository", dir)
	}
	c.gitDir, c.commonDir, c.prefix = filepath.FromSlash(lines[0]), filepath.FromSlash(lines[1]), lines[2]
	return c, nil
}

// tracked returns the paths Git tracks at or below the given project paths.
func (c checkout) tracked(ctx context.Context, paths []string) ([]string, error) {
	if c.gitDir == "" || len(paths) == 0 {
		return nil, nil
	}
	out, err := git(ctx, c.dir, append([]string{"--literal-pathspecs", "ls-files", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

// git runs a read-only Git command. Variables that a calling Git hook sets are
// dropped, because they would point Git at another repository.
func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.fsmonitor=false"}, args...)...)
	for _, entry := range os.Environ() {
		switch name, _, _ := strings.Cut(entry, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE":
		default:
			cmd.Env = append(cmd.Env, entry)
		}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return nil, fmt.Errorf("git in %s: %s", dir, text)
		}
		return nil, fmt.Errorf("git in %s: %w", dir, err)
	}
	return out, nil
}
