// Package links connects files and folders of a shared pack to a project. It
// changes only links it recorded, and never replaces or deletes other content.
package links

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/acierto/nexora/internal/config"
)

// Actions of a Link.
const (
	Unchanged = "unchanged"
	Create    = "create"
	Replace   = "replace"
	Refresh   = "refresh" // an unedited copy of older pack content
	Record    = "record"  // correct link made by something else; now managed
	Remove    = "remove"  // no longer declared
	Release   = "release" // no longer declared and no longer ours; left in place
	Conflict  = "conflict"
	Failed    = "failed"
)

// Declared is a configured link whose pack path exists.
type Declared struct {
	To       string
	Source   string // absolute path in the pack
	Absolute bool   // the pack is outside the user's own folders
}

// Link is the state of one project path and what a run does about it.
type Link struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Method string `json:"method,omitempty"`
	Source string `json:"source,omitempty"`
	Reason string `json:"reason,omitempty"`

	absolute bool
	made     entry // what exists at the path, now or after the action
	old      entry // recorded entry that may be replaced or removed
}

// Changes reports whether the action writes anything.
func (l Link) Changes() bool {
	return l.Action != Unchanged && l.Action != Conflict && l.Action != Failed
}

// Result describes one project.
type Result struct {
	Project        string `json:"project"`
	Links          []Link `json:"links"`
	ExcludeChanged bool   `json:"exclude_changed"`
}

// Changed reports whether the run changes, or with check would change, anything.
func (r Result) Changed() bool {
	return r.ExcludeChanged || slices.ContainsFunc(r.Links, Link.Changes)
}

// Problems reports whether any link needs the user's attention.
func (r Result) Problems() bool {
	return slices.ContainsFunc(r.Links, func(l Link) bool { return l.Action == Conflict || l.Action == Failed })
}

// Resolve finds the source of the configuration's own links.
func Resolve(cfg config.Config) ([]Declared, error) { return resolve(cfg, cfg.Links) }

// ErrNotDownloaded means a Git pack is needed but nexora link has not run yet.
var ErrNotDownloaded = errors.New("not downloaded yet; run nexora link")

// resolve finds every link's source and checks that it is in its pack.
func resolve(cfg config.Config, links []config.Link) ([]Declared, error) {
	roots := map[string]string{}
	downloaded := map[string]bool{}
	for _, pack := range cfg.Packs {
		root, remote, err := packFolder(cfg, pack)
		if err != nil {
			return nil, fmt.Errorf("pack %s: %w", pack.ID, err)
		}
		root, err = filepath.EvalSymlinks(root)
		if remote && errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("pack %s: %w", pack.ID, ErrNotDownloaded)
		}
		if err != nil {
			return nil, fmt.Errorf("pack %s: %w", pack.ID, err)
		}
		if info, err := os.Stat(root); err != nil {
			return nil, fmt.Errorf("pack %s: %w", pack.ID, err)
		} else if !info.IsDir() {
			return nil, fmt.Errorf("pack %s: %s is not a folder", pack.ID, root)
		}
		roots[pack.ID], downloaded[pack.ID] = root, remote
	}
	out := []Declared{}
	for _, link := range links {
		root := roots[link.Pack]
		source := filepath.Join(root, filepath.FromSlash(link.From))
		real, err := filepath.EvalSymlinks(source)
		if err != nil {
			return nil, fmt.Errorf("link %s: %w", link.To, err)
		}
		if !within(root, real) {
			return nil, fmt.Errorf("link %s: from %s leads outside pack %s", link.To, link.From, link.Pack)
		}
		out = append(out, Declared{To: link.To, Source: source, Absolute: downloaded[link.Pack]})
	}
	return out, nil
}

// Run plans the links of one project folder and, unless check is set, applies
// the plan. Conflicts and failures are reported per link and do not stop others.
func Run(ctx context.Context, dir string, declared []Declared, check bool) (Result, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Result{}, err
	}
	c, err := findCheckout(ctx, dir)
	if err != nil {
		return Result{}, err
	}
	if !check {
		unlock, err := c.lock(ctx)
		if err != nil {
			return Result{}, err
		}
		defer unlock()
	}
	rec, err := readRecord(c.recordFile())
	if err != nil {
		return Result{}, err
	}
	managed := rec.Folders[c.prefix]
	res := Result{Project: dir, Links: []Link{}}
	if res.Links, err = plan(ctx, c, declared, managed); err != nil {
		return Result{}, err
	}
	// Check the exclude file before touching links, so a damaged one stops the
	// run while nothing has changed.
	if _, _, res.ExcludeChanged, err = c.excludePlan(rec.with(c.prefix, next(managed, res.Links))); err != nil {
		return Result{}, err
	}
	if check {
		return res, nil
	}
	for i := range res.Links {
		link := &res.Links[i]
		if err := apply(dir, link); err != nil {
			link.Action, link.Reason = Failed, err.Error()
		}
	}
	// Links come before the record: a link without a record is recorded by the
	// next run, but a record must never claim something Nexora did not make.
	updated := next(managed, res.Links)
	rec = rec.with(c.prefix, updated)
	if !maps.EqualFunc(managed, updated, entry.equal) {
		if err := rec.write(c.recordFile()); err != nil {
			return res, err
		}
	}
	file, text, changed, err := c.excludePlan(rec)
	if err != nil {
		return res, err
	}
	res.ExcludeChanged = changed
	if changed {
		return res, writeAtomic(file, []byte(text))
	}
	return res, nil
}

func plan(ctx context.Context, c checkout, declared []Declared, managed map[string]entry) ([]Link, error) {
	paths := []string{}
	wanted := map[string]bool{}
	for _, d := range declared {
		paths = append(paths, d.To)
		wanted[d.To] = true
	}
	stale := []string{}
	for to := range managed {
		if !wanted[to] {
			stale = append(stale, to)
		}
	}
	slices.Sort(stale)
	tracked, err := c.tracked(ctx, append(paths, stale...))
	if err != nil {
		return nil, err
	}
	out := []Link{}
	for _, to := range stale {
		out = append(out, planStale(c.dir, to, managed[to], tracked))
	}
	for _, d := range declared {
		out = append(out, planDeclared(c.dir, d, managed, tracked))
	}
	return out, nil
}

func planStale(dir, to string, e entry, tracked []string) Link {
	link := Link{Path: to, Method: e.Method, old: e}
	file := filepath.Join(dir, filepath.FromSlash(to))
	_, err := os.Lstat(file)
	switch {
	case parentProblem(dir, to) != "":
		link.Action, link.Reason = Release, "its folder was replaced; left in place"
	case errors.Is(err, os.ErrNotExist):
		link.Action, link.Reason = Release, "already gone"
	case trackedState(to, tracked) != untracked:
		link.Action, link.Reason = Release, "now tracked by Git; left in place"
	case !e.matches(file):
		link.Action, link.Reason = Release, "changed since Nexora made it; left in place"
	default:
		link.Action = Remove
	}
	return link
}

func planDeclared(dir string, d Declared, managed map[string]entry, tracked []string) Link {
	link := Link{Path: d.To, Source: d.Source, absolute: d.Absolute}
	conflict := func(reason string) Link {
		link.Action, link.Method, link.Reason = Conflict, "", reason
		return link
	}
	file := filepath.Join(dir, filepath.FromSlash(d.To))
	if reason := parentProblem(dir, d.To); reason != "" {
		return conflict(reason)
	}
	if real, err := filepath.EvalSymlinks(d.Source); err == nil && within(real, file) {
		return conflict("the shared folder contains this path, so the link would contain itself")
	}
	git := trackedState(d.To, tracked)
	if git == trackedBelow {
		return conflict("Git tracks files here; remove them from Git first")
	}
	info, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		if git == trackedSelf {
			return conflict("Git tracks this path; restore it or remove it from Git first")
		}
		link.Action = Create
		return link
	}
	if err != nil {
		return conflict(err.Error())
	}
	known, isManaged := managed[d.To]
	current, err := os.Readlink(file)
	if err != nil { // not a link
		if !isManaged || known.Method != methodCopy || git != untracked {
			if info.IsDir() {
				return conflict("a real folder exists")
			}
			return conflict("a real file exists")
		}
		if !known.matches(file) {
			return conflict("the copy was edited; move your changes to the shared pack and delete it")
		}
		files, err := digests(d.Source)
		if err != nil {
			return conflict(err.Error())
		}
		link.Method, link.made, link.old, link.Action = methodCopy, known, known, Unchanged
		if !maps.Equal(files, known.Files) {
			link.Action = Refresh
		}
		return link
	}
	link.made = entry{Method: linkMethod(info), Dest: current}
	link.Method = link.made.Method
	switch {
	case samePlace(file, d.Source):
		link.Action = Record
		if git == trackedSelf {
			link.Action, link.Reason = Unchanged, "tracked by Git; not managed by Nexora"
		} else if isManaged && known.equal(link.made) {
			link.Action = Unchanged
		}
	case git == trackedSelf:
		return conflict("Git tracks a link to " + current)
	case isManaged && known.equal(link.made):
		link.Action, link.old = Replace, known
	default:
		return conflict("a link to " + current + " exists")
	}
	return link
}

func apply(dir string, link *Link) error {
	file := filepath.Join(dir, filepath.FromSlash(link.Path))
	switch link.Action {
	case Replace, Refresh, Remove:
		if !link.old.matches(file) {
			return fmt.Errorf("changed during the run; left in place")
		}
		if err := link.old.remove(file); err != nil {
			return err
		}
		if link.Action == Remove {
			return nil
		}
	case Create:
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
	default:
		return nil
	}
	made, err := connect(link.Source, file, link.absolute)
	link.made, link.Method = made, made.Method
	return err
}

// next returns the managed links after the given actions.
func next(managed map[string]entry, planned []Link) map[string]entry {
	out := map[string]entry{}
	for _, l := range planned {
		switch l.Action {
		case Create, Replace, Refresh, Record:
			out[l.Path] = l.made
		case Unchanged, Failed:
			// A conflict is forgotten: the path now belongs to the user, and its
			// exclude entry must not hide their files from Git.
			if old, ok := managed[l.Path]; ok && !(l.Action == Unchanged && l.Reason != "") {
				out[l.Path] = old
			}
		}
	}
	return out
}

func (r record) with(folder string, entries map[string]entry) record {
	folders := maps.Clone(r.Folders)
	if len(entries) == 0 {
		delete(folders, folder)
	} else {
		folders[folder] = entries
	}
	return record{Format: 1, Folders: folders}
}

type gitState int

const (
	untracked gitState = iota
	trackedSelf
	trackedBelow
)

func trackedState(to string, tracked []string) gitState {
	state := untracked
	for _, t := range tracked {
		if t == to {
			state = trackedSelf
		} else if strings.HasPrefix(t, to+"/") {
			return trackedBelow
		}
	}
	return state
}

// parentProblem explains why a path's parent folders cannot be written through.
func parentProblem(dir, to string) string {
	parent := path.Dir(to)
	if parent == "." {
		return ""
	}
	at := dir
	for _, part := range strings.Split(parent, "/") {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if errors.Is(err, os.ErrNotExist) {
			return ""
		}
		rel, _ := filepath.Rel(dir, at)
		if err != nil {
			return err.Error()
		}
		if !info.IsDir() {
			return fmt.Sprintf("%s is a link or a file, not a real folder", filepath.ToSlash(rel))
		}
	}
	return ""
}

// samePlace compares file identity, which also sees through Windows junctions.
func samePlace(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
