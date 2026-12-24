package links

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Methods of connecting a path. Only Windows uses the last two.
const (
	methodSymlink  = "symlink"
	methodJunction = "junction"
	methodCopy     = "copy"
)

// connect makes a link, or the best substitute the system allows. A variable, so
// that tests on any system can cover copies.
var connect = connectNative

func symlink(source, file string, absolute bool) (entry, error) {
	dest := source
	if !absolute {
		// Resolve the parent, because a relative link starts at the real folder.
		parent, err := filepath.EvalSymlinks(filepath.Dir(file))
		if err != nil {
			return entry{}, err
		}
		if rel, err := filepath.Rel(parent, source); err == nil { // fails across Windows volumes
			dest = rel
		}
	}
	if err := os.Symlink(dest, file); err != nil {
		return entry{}, err
	}
	return recorded(methodSymlink, file)
}

// recorded reads a new link back, because the system may store it differently.
func recorded(method, file string) (entry, error) {
	dest, err := os.Readlink(file)
	return entry{Method: method, Dest: dest}, err
}

func linkMethod(info fs.FileInfo) string {
	if info.Mode()&os.ModeSymlink != 0 {
		return methodSymlink
	}
	return methodJunction
}

func (e entry) equal(o entry) bool {
	return e.Method == o.Method && e.Dest == o.Dest && maps.Equal(e.Files, o.Files)
}

// matches reports whether the path still is exactly what Nexora made.
func (e entry) matches(file string) bool {
	info, err := os.Lstat(file)
	if err != nil {
		return false
	}
	dest, linkErr := os.Readlink(file)
	if e.Method != methodCopy {
		return linkErr == nil && linkMethod(info) == e.Method && dest == e.Dest
	}
	if linkErr == nil {
		return false
	}
	files, err := ownDigests(file)
	return err == nil && maps.Equal(files, e.Files)
}

// remove deletes what Nexora made. It never deletes recursively: a link is
// removed itself, and a copy file by file, so other content always survives.
func (e entry) remove(file string) error {
	if e.Method != methodCopy {
		return os.Remove(file)
	}
	dirs := map[string]bool{}
	for rel, want := range e.Files {
		target := filepath.Join(file, filepath.FromSlash(rel))
		if got, err := digest(target); err != nil {
			return err
		} else if got != want {
			return fmt.Errorf("%s changed during the run; left in place", rel)
		}
		if err := os.Remove(target); err != nil {
			return err
		}
		for at := rel; at != "."; {
			at = filepath.ToSlash(filepath.Dir(filepath.FromSlash(at)))
			dirs[at] = true
		}
	}
	ordered := []string{}
	for d := range dirs {
		ordered = append(ordered, d)
	}
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
	for _, d := range ordered {
		_ = os.Remove(filepath.Join(file, filepath.FromSlash(d))) // only if empty
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the copy holds other files; left in place")
	}
	return nil
}

// makeCopy copies a pack file or folder. The copy appears only when complete.
func makeCopy(source, file string) (entry, error) {
	files, err := digests(source)
	if err != nil {
		return entry{}, err
	}
	if len(files) == 0 {
		return entry{}, fmt.Errorf("%s has no files to copy", source)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(file), ".nexora-copy-")
	if err != nil {
		return entry{}, err
	}
	defer os.RemoveAll(tmp) // holds only regular files made here
	staged := filepath.Join(tmp, "new")
	for rel := range files {
		if err := copyFile(filepath.Join(source, filepath.FromSlash(rel)), filepath.Join(staged, filepath.FromSlash(rel))); err != nil {
			return entry{}, err
		}
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		return entry{}, fmt.Errorf("something appeared at this path during the run")
	}
	e := entry{Method: methodCopy, Files: files}
	if !e.matches(staged) {
		return entry{}, fmt.Errorf("%s changed while it was copied", source)
	}
	return e, os.Rename(staged, file)
}

func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// digests lists the files of a pack path. Links are followed while they stay in
// the shared path's own pack, which resolve has checked for the path itself.
func digests(source string) (map[string]string, error) {
	real, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	return out, collect(real, ".", packRoot(source), map[string]bool{}, out)
}

// packRoot limits followed links to the repository, or else the parent folder,
// that holds the shared path.
func packRoot(source string) string {
	for at := source; at != filepath.Dir(at); at = filepath.Dir(at) {
		if exists(filepath.Join(at, ".git")) {
			if real, err := filepath.EvalSymlinks(at); err == nil {
				return real
			}
		}
	}
	real, err := filepath.EvalSymlinks(filepath.Dir(source))
	if err != nil {
		return source
	}
	return real
}

func collect(real, rel, root string, active map[string]bool, out map[string]string) error {
	info, err := os.Stat(real)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", real)
		}
		out[rel], err = digest(real)
		return err
	}
	if active[real] {
		return fmt.Errorf("%s contains a link to itself", real)
	}
	active[real] = true
	defer delete(active, real)
	entries, err := os.ReadDir(real)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		child, err := filepath.EvalSymlinks(filepath.Join(real, e.Name()))
		if err != nil {
			return err
		}
		if !within(root, child) {
			return fmt.Errorf("%s leads outside the pack", filepath.Join(real, e.Name()))
		}
		if err := collect(child, strings.TrimPrefix(rel+"/"+e.Name(), "./"), root, active, out); err != nil {
			return err
		}
	}
	return nil
}

// ownDigests lists the files of a copy. Any link in it was not made by Nexora.
func ownDigests(file string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(file, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", p)
		}
		rel, err := filepath.Rel(file, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)], err = digest(p)
		return err
	})
	return out, err
}

func digest(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil)), nil
}
