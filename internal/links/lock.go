package links

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// lock serializes runs in one repository, because its worktrees share the exclude
// file. A lock left by a crashed run expires.
func (c checkout) lock(ctx context.Context) (func(), error) {
	if c.gitDir == "" {
		return func() {}, nil
	}
	const expires = 30 * time.Second
	file := filepath.Join(c.commonDir, "nexora", "lock")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { os.Remove(file) }, nil
		}
		info, statErr := os.Stat(file)
		if statErr == nil && time.Since(info.ModTime()) > expires {
			os.Remove(file)
			continue
		}
		if !errors.Is(err, os.ErrExist) && statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another nexora run holds %s", file)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
