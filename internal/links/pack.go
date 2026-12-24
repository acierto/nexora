package links

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/acierto/nexora/internal/config"
)

// packFolder returns a pack's local folder, or its download folder when the local
// one is not set or missing.
func packFolder(cfg config.Config, pack config.Pack) (dir string, remote bool, err error) {
	if pack.Path != "" {
		dir = pack.Path
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cfg.Dir, dir)
		}
		if _, err := os.Stat(dir); err == nil || pack.Git == "" {
			return dir, false, nil
		}
	}
	base := os.Getenv("NEXORA_PACK_CACHE")
	if base == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", true, err
		}
		base = filepath.Join(cache, "nexora", "packs")
	}
	sum := sha256.Sum256([]byte(pack.Git + "\x00" + pack.Ref))
	return filepath.Join(base, fmt.Sprintf("%x", sum[:10])), true, nil
}

// Download fetches every Git pack that has no local folder. When an update fails
// and an earlier download exists, that one stays in use and the problem is
// returned as a warning.
func Download(ctx context.Context, cfg config.Config) (warnings []string, err error) {
	for _, pack := range cfg.Packs {
		dir, remote, err := packFolder(cfg, pack)
		if err != nil {
			return warnings, fmt.Errorf("pack %s: %w", pack.ID, err)
		}
		if !remote {
			continue
		}
		ref := pack.Ref
		if ref == "" {
			ref = "HEAD"
		}
		have := exists(filepath.Join(dir, ".git"))
		if have {
			err = checkoutPack(ctx, dir, pack.Git, ref)
		} else {
			err = firstDownload(ctx, dir, pack.Git, ref)
		}
		if err != nil && have {
			warnings = append(warnings, fmt.Sprintf("pack %s was not updated, using the earlier download: %v", pack.ID, err))
		} else if err != nil {
			return warnings, fmt.Errorf("pack %s: %w", pack.ID, err)
		}
	}
	return warnings, nil
}

func firstDownload(ctx context.Context, dir, url, ref string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err := git(ctx, tmp, "init", "-q"); err != nil {
		return err
	}
	if err := checkoutPack(ctx, tmp, url, ref); err != nil {
		return err
	}
	if err := os.Rename(tmp, dir); err != nil && !exists(filepath.Join(dir, ".git")) {
		return err // otherwise a parallel run finished first
	}
	return nil
}

// checkoutPack never discards local edits: Git refuses to overwrite them. Files
// keep the line endings of the repository, or hook scripts could break. Hooks are off, and the address is not stored in the download's configuration.
func checkoutPack(ctx context.Context, dir, url, ref string) error {
	noHooks := "core.hooksPath=" + os.DevNull
	if _, err := git(ctx, dir, "-c", noHooks, "fetch", "-q", "--depth", "1", "--no-tags", "--", url, ref); err != nil {
		return err
	}
	_, err := git(ctx, dir, "-c", noHooks, "-c", "core.autocrlf=false", "checkout", "-q", "--detach", "FETCH_HEAD")
	if err != nil {
		return errors.Join(fmt.Errorf("cannot switch the download to %s", ref), err)
	}
	return nil
}
