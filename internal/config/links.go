package config

import (
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"
	"unicode"
)

// Pack is a shared folder whose files are linked into projects.
type Pack struct {
	ID   string `yaml:"id"`
	Path string `yaml:"path"`
	// Git is downloaded when Path is not set or does not exist.
	Git string `yaml:"git"`
	Ref string `yaml:"ref"`
}

// Link connects one project path to one path in a pack.
type Link struct {
	To   string `yaml:"to"`
	Pack string `yaml:"pack"`
	From string `yaml:"from"`
}

// validateLinks checks packs and links without reading them from disk, so a
// missing pack never breaks commands that do not use links.
func (c *Config) validateLinks() error {
	packs := map[string]bool{}
	for _, pack := range c.Packs {
		if strings.TrimSpace(pack.ID) == "" {
			return fmt.Errorf("packs: id must not be empty")
		}
		if packs[pack.ID] {
			return fmt.Errorf("duplicate pack id %q", pack.ID)
		}
		packs[pack.ID] = true
		if strings.TrimSpace(pack.Path) == "" && pack.Git == "" {
			return fmt.Errorf("pack %s: path or git is required", pack.ID)
		}
		if pack.Ref != "" && pack.Git == "" {
			return fmt.Errorf("pack %s: ref is only valid with git", pack.ID)
		}
		if strings.HasPrefix(pack.Git, "-") || strings.HasPrefix(pack.Ref, "-") || strings.ContainsAny(pack.Git+pack.Ref, " \t\r\n\x00") {
			return fmt.Errorf("pack %s: git and ref must not start with - or contain spaces", pack.ID)
		}
		if u, err := url.Parse(pack.Git); err == nil && u.User != nil {
			if _, secret := u.User.Password(); secret || u.Scheme == "https" || u.Scheme == "http" {
				return fmt.Errorf("pack %s: git must not contain credentials; use Git's credential settings", pack.ID)
			}
		}
	}
	if err := normalizeLinks(c.Links, packs); err != nil {
		return err
	}
	if c.Workspace == nil {
		return nil
	}
	return c.Workspace.validate(c.Links, packs)
}

func normalizeLinks(links []Link, packs map[string]bool) error {
	for i := range links {
		link := &links[i]
		to, err := linkTarget(link.To)
		if err != nil {
			return fmt.Errorf("links: to %q %w", link.To, err)
		}
		link.To = to
		if !packs[link.Pack] {
			return fmt.Errorf("link %s: unknown pack %q", link.To, link.Pack)
		}
		from := path.Clean(link.From)
		if link.From == "" || strings.Contains(link.From, `\`) || !fs.ValidPath(from) {
			return fmt.Errorf("link %s: from %q must be a relative path inside the pack, using /", link.To, link.From)
		}
		link.From = from
	}
	return noOverlap(links)
}

func noOverlap(links []Link) error {
	for i, link := range links {
		for _, other := range links[:i] {
			a, b := strings.ToLower(other.To)+"/", strings.ToLower(link.To)+"/"
			if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
				return fmt.Errorf("links: %s and %s are the same path or one contains the other", other.To, link.To)
			}
		}
	}
	return nil
}

// linkTarget returns a clean project-relative path that is safe on every
// supported system and cannot reach Git's or Nexora's own files.
func linkTarget(to string) (string, error) {
	clean := path.Clean(to)
	if to == "" || clean == "." || !fs.ValidPath(clean) || strings.ContainsAny(to, `\:`) {
		return "", fmt.Errorf("must be a relative path inside the project, using /")
	}
	for _, r := range clean {
		if !unicode.IsPrint(r) {
			return "", fmt.Errorf("must not contain control or invisible characters")
		}
	}
	for _, part := range strings.Split(clean, "/") {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, ".nexora") {
			return "", fmt.Errorf("must not be in %s", strings.ToLower(part))
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", fmt.Errorf("must not have a name ending in a dot or a space")
		}
	}
	return clean, nil
}
