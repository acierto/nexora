package links

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// connectNative uses the first method that works without elevation: a symlink
// (Developer Mode or an administrator), a junction for a folder, or a copy.
func connectNative(source, file string, absolute bool) (entry, error) {
	e, err := symlink(source, file, absolute)
	if err == nil || errors.Is(err, os.ErrExist) {
		return e, err
	}
	info, err := os.Stat(source)
	if err != nil {
		return entry{}, err
	}
	if info.IsDir() {
		if err := junction(source, file); err == nil {
			if samePlace(file, source) {
				return recorded(methodJunction, file)
			}
			// For example a pack on a network drive.
			if err := os.Remove(file); err != nil {
				return entry{}, err
			}
		} else if errors.Is(err, os.ErrExist) {
			return entry{}, err
		}
	}
	return makeCopy(source, file)
}

const (
	fsctlSetReparsePoint = 0x900A4
	reparseTagMountPoint = 0xA0000003
	fileFlagOpenReparse  = 0x00200000
)

// junction makes a folder link that needs no privilege. The standard library has
// no function for it, and mklink would pass paths through the command shell.
func junction(source, file string) error {
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	if volume := filepath.VolumeName(source); len(volume) != 2 || volume[1] != ':' {
		return fmt.Errorf("junctions need a folder on a local drive")
	}
	if err := os.Mkdir(file, 0o755); err != nil {
		return err
	}
	if err := setMountPoint(source, file); err != nil {
		return errors.Join(err, os.Remove(file))
	}
	return nil
}

func setMountPoint(source, file string) error {
	print := utf16.Encode([]rune(strings.TrimRight(source, `\`)))
	if len(source) == 3 { // a drive root keeps its separator
		print = utf16.Encode([]rune(source))
	}
	substitute := append(utf16.Encode([]rune(`\??\`)), print...)
	// Path buffer: both names, each followed by a zero.
	names := append(append(append([]uint16{}, substitute...), 0), append(append([]uint16{}, print...), 0)...)
	data := binary.LittleEndian.AppendUint32(nil, reparseTagMountPoint)
	for _, v := range []int{8 + 2*len(names), 0, 0, 2 * len(substitute), 2 * (len(substitute) + 1), 2 * len(print)} {
		data = binary.LittleEndian.AppendUint16(data, uint16(v))
	}
	for _, v := range names {
		data = binary.LittleEndian.AppendUint16(data, v)
	}
	if len(data) > 16*1024 {
		return fmt.Errorf("path is too long for a junction")
	}
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|fileFlagOpenReparse, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	var returned uint32
	return syscall.DeviceIoControl(handle, fsctlSetReparsePoint, &data[0], uint32(len(data)), nil, 0, &returned, nil)
}
