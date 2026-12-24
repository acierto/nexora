//go:build !windows

package links

func connectNative(source, file string, absolute bool) (entry, error) {
	return symlink(source, file, absolute)
}
