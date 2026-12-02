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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnNetwork checks which paths are taken for network shares, whose folders junctions cannot lead to.
func TestOnNetwork(t *testing.T) {
	local := filepath.VolumeName(os.TempDir()) + `\x`
	for path, want := range map[string]bool{
		`\\server\share\x`:        true,
		`\\?\UNC\server\share\x`:  true,
		local:                     false,
		`\\?\` + local:            false,
		filepath.Join(local, "y"): false,
	} {
		if got := onNetwork(path); got != want {
			t.Errorf("onNetwork(%q) = %v, want %v", path, got, want)
		}
	}
}

// TestLinksBelowJunctions checks that relative symbolic links reached through a junction are resolved as Windows does,
// and that the links made there work both through it and through the folder it leads to.
func TestLinksBelowJunctions(t *testing.T) {
	root, err := Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	physical := filepath.Join(root, "real", "deep", "er", "place")
	for _, dir := range []string{physical, filepath.Join(root, "t", "dir")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(root, "t", "file.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	junction, second := filepath.Join(root, "j"), filepath.Join(root, "x", "y", "j2")
	if err := os.MkdirAll(filepath.Dir(second), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := createJunction(junction, physical); err != nil {
		t.Fatal(err)
	}
	if err := createJunction(second, junction); err != nil {
		t.Fatal(err)
	}
	// Links made by hand: one relative to each path to the folder, and, through the first one, a folder's link.
	for name, target := range map[string]string{"path": `..\t\file.txt`, "leads": `..\..\..\..\t\file.txt`,
		"dots": `..\..\..\t\file.txt`, "dir": `..\t`} {
		if err := symlink(t, target, filepath.Join(junction, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := symlink(t, junction, filepath.Join(root, "t", "dir", "abs")); err != nil {
		t.Fatal(err)
	}
	// And by aiplam.
	if err := createFileLink(filepath.Join(junction, "made"), file); err != nil {
		t.Fatal(err)
	}
	if err := createDirSymlink(filepath.Join(second, "made-dir"), filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	routes := []string{physical, junction, second, filepath.Join(root, "t", "dir", "abs")}
	works := 0
	for _, route := range routes {
		for _, path := range []string{"path", "leads", "dots", `dir\file.txt`, "made", `made-dir\file.txt`} {
			path = filepath.Join(route, path)
			want, werr := os.Stat(path)
			if werr == nil {
				works++
			}
			resolved, err := Resolve(path)
			if err != nil {
				t.Errorf("%s: %v", path, err)
				continue
			}
			got, gerr := os.Stat(resolved)
			if (werr == nil) != (gerr == nil) || (werr == nil && !os.SameFile(got, want)) {
				t.Errorf("%s: resolved to %s (%v), but Windows gives %v", path, resolved, gerr, werr)
			}
			if filepath.Base(path) == "made" || filepath.Base(filepath.Dir(path)) == "made-dir" {
				if werr != nil {
					t.Errorf("a link made by aiplam does not work: %v", werr)
				}
			}
		}
	}
	if works < 2*len(routes)+2 {
		t.Errorf("only %d paths work: the test does not test what it should", works)
	}
	// Below a junction to a missing folder, nothing exists, but where it would lead is known.
	if err := createJunction(filepath.Join(root, "gone"), filepath.Join(root, "t", "missing")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "t", "missing", "a", "b")
	if got, err := Resolve(filepath.Join(root, "gone", "a", "b")); err != nil || !SamePath(got, want) {
		t.Errorf("Resolve = %s, %v; want %s", got, err, want)
	}
	// And a loop of junctions fails, but as far as it can be.
	for a, b := range map[string]string{"loop1": "loop2", "loop2": "loop1"} {
		if err := createJunction(filepath.Join(root, a), filepath.Join(root, b)); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Resolve(filepath.Join(root, "loop1", "a")); err == nil {
		t.Errorf("a loop resolves to %s", got)
	}
	if got := ResolveAsFar(filepath.Join(root, "loop1", "a")); filepath.Base(got) != "a" || !Within(got, root) {
		t.Errorf("ResolveAsFar = %s", got)
	}
}

// TestSymlinkErrors checks that failures to create a symbolic link are reported as they are: not as a lack of rights.
func TestSymlinkErrors(t *testing.T) {
	if !fileLinksAllowed() {
		t.Skip("symbolic links need developer mode or administrator rights")
	}
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for link, want := range map[string]error{target: os.ErrExist, filepath.Join(root, "no", "l"): os.ErrNotExist} {
		for _, create := range []func(link, target string) error{createFileLink, createDirSymlink} {
			if err := create(link, target); !errors.Is(err, want) || strings.Contains(err.Error(), "developer mode") {
				t.Errorf("%s: %v, want %v", link, err, want)
			}
		}
	}
}
