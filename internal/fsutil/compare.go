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

package fsutil

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// metadataNames are the files that file managers create in folders they show, ignored when comparing folders.
var metadataNames = []string{".DS_Store", "Thumbs.db", "desktop.ini"}

// SameContent reports whether a and b hold the same content: two files with the same bytes, two links with the same
// target, or two folders with the same entries, each with the same content (the files in metadataNames apart). It
// stops at the first difference.
func SameContent(a, b string) (bool, error) {
	ia, err := os.Lstat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Lstat(b)
	if err != nil {
		return false, err
	}
	switch {
	case isLinkMode(ia.Mode()) || isLinkMode(ib.Mode()):
		if !isLinkMode(ia.Mode()) || !isLinkMode(ib.Mode()) {
			return false, nil
		}
		ta, err := os.Readlink(a)
		if err != nil {
			return false, err
		}
		tb, err := os.Readlink(b)
		if err != nil {
			return false, err
		}
		return ta == tb, nil
	case ia.IsDir() || ib.IsDir():
		if !ia.IsDir() || !ib.IsDir() {
			return false, nil
		}
		return sameFolders(a, b)
	case ia.Mode().IsRegular() && ib.Mode().IsRegular():
		if ia.Size() != ib.Size() {
			return false, nil
		}
		return sameFiles(a, b)
	}
	return false, errors.New("'" + a + "' or '" + b + "' is neither a file, a folder nor a link")
}

// sameFolders compares two folders' entries (see SameContent).
func sameFolders(a, b string) (bool, error) {
	na, err := entryNames(a)
	if err != nil {
		return false, err
	}
	nb, err := entryNames(b)
	if err != nil {
		return false, err
	}
	if !slices.Equal(na, nb) {
		return false, nil
	}
	for _, name := range na {
		if same, err := SameContent(filepath.Join(a, name), filepath.Join(b, name)); err != nil || !same {
			return false, err
		}
	}
	return true, nil
}

// entryNames returns the sorted names of a folder's entries, without those in metadataNames.
func entryNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !slices.Contains(metadataNames, e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil // ReadDir sorts them
}

// sameFiles compares two files of the same size, byte by byte.
func sameFiles(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	const size = 32 * 1024
	ba, bb := make([]byte, size), make([]byte, size)
	for {
		n, errA := io.ReadFull(fa, ba)
		m, errB := io.ReadFull(fb, bb)
		if n != m || !bytes.Equal(ba[:n], bb[:m]) {
			return false, nil
		}
		eofA := errA == io.EOF || errA == io.ErrUnexpectedEOF
		eofB := errB == io.EOF || errB == io.ErrUnexpectedEOF
		if errA != nil && !eofA {
			return false, errA
		}
		if errB != nil && !eofB {
			return false, errB
		}
		if eofA || eofB {
			return eofA && eofB, nil
		}
	}
}
