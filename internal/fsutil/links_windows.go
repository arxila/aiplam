// =========================================================================
//
//   Copyright (c) 2026 Arxila OSS (https://arxila.io)
//
//   Licensed under the Apache License, Version 2.0 (the "License");
//   you may not use this file except in compliance with the License.
//   You may obtain a copy of the License at
//
//       http://www.apache.org/licenses/LICENSE-2.0
//
//   Unless required by applicable law or agreed to in writing, software
//   distributed under the License is distributed on an "AS IS" BASIS,
//   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
//   implied. See the License for the specific language governing
//   permissions and limitations under the License.
//
// =========================================================================

//go:build windows

package fsutil

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const fsctlSetReparsePoint = 0x000900A4

// createLink creates a link to a folder as a directory junction, and a link to a file as a symbolic link: junctions
// cannot point to files, and symbolic links need developer mode (or administrator rights). Junctions cannot lead to
// network folders either: a link to a folder on a network share is a symbolic link too.
func createLink(link, target string) error {
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		return createFileLink(link, target)
	}
	if onNetwork(target) {
		if err := createDirSymlink(link, target); errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
			return fmt.Errorf("%w (links to folders on network shares are symbolic links, as junctions cannot lead "+
				"there, and on Windows they need developer mode or administrator rights)", err)
		} else if err != nil {
			return err
		}
		return nil
	}
	return createJunction(link, target)
}

// onNetwork reports whether path is on a network share: a UNC path (\\server\share\...), or a mapped network drive.
func onNetwork(path string) bool {
	p := strings.ToUpper(path)
	if !strings.HasPrefix(p, `\\`) { // \\server\share, \\?\... and \\.\... are absolute already
		abs, err := filepath.Abs(path)
		if err != nil {
			return false
		}
		p = strings.ToUpper(abs)
	}
	switch {
	case strings.HasPrefix(p, `\\?\UNC\`), strings.HasPrefix(p, `\\.\UNC\`):
		return true
	case strings.HasPrefix(p, `\\?\`), strings.HasPrefix(p, `\\.\`):
		p = p[len(`\\?\`):]
	case strings.HasPrefix(p, `\\`):
		return true
	}
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	root, err := windows.UTF16PtrFromString(p[:2] + `\`)
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_REMOTE
}

// symbolicLinkFlagAllowUnprivilegedCreate lets CreateSymbolicLink work in developer mode, without administrator rights.
const symbolicLinkFlagAllowUnprivilegedCreate = 0x2

func kindOf(path string) LinkKind {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return AnyLink // a junction, or not a link
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok &&
		data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return DirSymlink
	}
	return FileSymlink
}

func restoreLink(link, target string, kind LinkKind) error {
	switch kind {
	case FileSymlink:
		return createFileLink(link, target)
	case DirSymlink:
		return createDirSymlink(link, target)
	}
	return createLink(link, target)
}

// createDirSymlink creates a symbolic link to a folder (see symlinkTarget), even when the target does not exist
// (os.Symlink would then make a link to a file).
func createDirSymlink(link, target string) error {
	return createSymlink(link, symlinkTarget(link, target), windows.SYMBOLIC_LINK_FLAG_DIRECTORY)
}

// symlinkTarget returns what a symbolic link at link holds to lead to target: a path relative to the link's folder when
// possible; but an absolute one when the link's folder is reached through a junction, as Windows would take a relative
// one from the junction's own folder, so that the link would not work when reached by another path (see Resolve).
func symlinkTarget(link, target string) string {
	target = linkTarget(target)
	dir := Canonical(filepath.Dir(link)) // with symbolic links resolved, but not junctions
	if resolved, err := Resolve(dir); err != nil || !SamePath(resolved, dir) {
		return target
	}
	if rel, err := filepath.Rel(dir, target); err == nil {
		return rel
	}
	return target
}

// createSymlink creates a symbolic link that holds target as given. Unlike os.Symlink, which tries again without it
// after any failure, so that a missing privilege hides the error there was, it only does without the flag for developer
// mode when Windows does not know it (before Windows 10 1703).
func createSymlink(link, target string, flags uint32) error {
	from, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	err = windows.CreateSymbolicLink(from, to, flags|symbolicLinkFlagAllowUnprivilegedCreate)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		err = windows.CreateSymbolicLink(from, to, flags)
	}
	if err != nil {
		return &os.LinkError{Op: "symlink", Old: target, New: link, Err: err}
	}
	return nil
}

func fileLinksAllowed() bool {
	dir, err := os.MkdirTemp("", "aiplam-")
	if err != nil {
		return true
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		return true
	}
	err = createSymlink(filepath.Join(dir, "link"), "target", 0)
	return !errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD)
}

// createFileLink creates a symbolic link to a file (see symlinkTarget).
func createFileLink(link, target string) error {
	err := createSymlink(link, symlinkTarget(link, target), 0)
	if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		return fmt.Errorf("%w (links to files, such as subagents or commands, are symbolic links, which on Windows "+
			"need developer mode or administrator rights)", err)
	}
	return err
}

// createJunction creates a directory junction (an NTFS mount point reparse point), which, unlike a symbolic link,
// needs neither administrator rights nor developer mode. It does what "mklink /J" does, without going through cmd.exe.
func createJunction(link, target string) (err error) {
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	if err := os.Mkdir(link, 0o777); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if rerr := os.Remove(link); rerr != nil {
				err = fmt.Errorf("%w; removing the folder made for it, %s, also failed: %v", err, link, rerr)
			}
		}
	}()

	name, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "open", Path: link, Err: err}
	}
	defer windows.CloseHandle(handle)

	buf := mountPointReparseBuffer(target)
	var returned uint32
	if err := windows.DeviceIoControl(handle, fsctlSetReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &returned,
		nil); err != nil {
		return fmt.Errorf("creating junction %s -> %s: %w", link, target, err)
	}
	return nil
}

// mountPointReparseBuffer builds a REPARSE_DATA_BUFFER for IO_REPARSE_TAG_MOUNT_POINT: the header (tag, data length,
// reserved), the MountPointReparseBuffer offsets and lengths, and the path buffer with the NUL-terminated substitute
// name ("\??\C:\target") followed by the NUL-terminated print name ("C:\target").
func mountPointReparseBuffer(target string) []byte {
	substitute := utf16.Encode([]rune(`\??\` + target))
	printName := utf16.Encode([]rune(target))
	path := make([]uint16, 0, len(substitute)+len(printName)+2)
	path = append(path, substitute...)
	path = append(path, 0)
	path = append(path, printName...)
	path = append(path, 0)

	dataLength := 8 + 2*len(path)
	buf := make([]byte, 8+dataLength)
	le := binary.LittleEndian
	le.PutUint32(buf[0:], windows.IO_REPARSE_TAG_MOUNT_POINT)
	le.PutUint16(buf[4:], uint16(dataLength))
	le.PutUint16(buf[6:], 0)
	le.PutUint16(buf[8:], 0)                            // SubstituteNameOffset
	le.PutUint16(buf[10:], uint16(2*len(substitute)))   // SubstituteNameLength
	le.PutUint16(buf[12:], uint16(2*len(substitute)+2)) // PrintNameOffset
	le.PutUint16(buf[14:], uint16(2*len(printName)))    // PrintNameLength
	for i, c := range path {
		le.PutUint16(buf[16+2*i:], c)
	}
	return buf
}
