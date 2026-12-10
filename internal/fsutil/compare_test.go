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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree writes files (path relative to dir -> content) under dir.
func writeTree(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSameContent(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("0123456789", 10000) // over one read buffer
	skill := map[string]string{"SKILL.md": "# x", "refs/a.md": "a", "refs/deep/b.md": big}
	orig := writeTree(t, filepath.Join(root, "orig"), skill)

	same := func(a, b string) bool {
		t.Helper()
		got, err := SameContent(a, b)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if !same(orig, writeTree(t, filepath.Join(root, "copy"), skill)) {
		t.Fatal("an identical copy differs")
	}
	if !same(filepath.Join(orig, "refs", "deep", "b.md"), filepath.Join(root, "copy", "refs", "deep", "b.md")) {
		t.Fatal("identical files differ")
	}
	// File managers' files are ignored, at any level.
	withMeta := writeTree(t, filepath.Join(root, "meta"), skill)
	writeTree(t, withMeta, map[string]string{".DS_Store": "x", "refs/Thumbs.db": "y", "refs/deep/desktop.ini": "z"})
	if !same(orig, withMeta) {
		t.Fatal("a copy with file managers' files differs")
	}

	for name, change := range map[string]func(dir string){
		"last byte": func(dir string) {
			writeTree(t, dir, map[string]string{"refs/deep/b.md": big[:len(big)-1] + "!"})
		},
		"size":       func(dir string) { writeTree(t, dir, map[string]string{"refs/a.md": "ab"}) },
		"extra file": func(dir string) { writeTree(t, dir, map[string]string{"refs/c.md": "c"}) },
		"missing file": func(dir string) {
			if err := os.Remove(filepath.Join(dir, "refs", "a.md")); err != nil {
				t.Fatal(err)
			}
		},
		"file for folder": func(dir string) {
			if err := os.RemoveAll(filepath.Join(dir, "refs", "deep")); err != nil {
				t.Fatal(err)
			}
			writeTree(t, dir, map[string]string{"refs/deep": "d"})
		},
	} {
		dir := writeTree(t, filepath.Join(root, "changed "+name), skill)
		change(dir)
		if same(orig, dir) {
			t.Errorf("%s: a changed copy is the same", name)
		}
	}

	// Links compare by target (where links can be made).
	la, lb := filepath.Join(root, "la"), filepath.Join(root, "lb")
	if err := os.Symlink("SKILL.md", la); err != nil {
		t.Skipf("cannot make links here: %v", err)
	}
	if err := os.Symlink("SKILL.md", lb); err != nil {
		t.Fatal(err)
	}
	if !same(la, lb) {
		t.Fatal("links with the same target differ")
	}
	if same(la, filepath.Join(orig, "SKILL.md")) {
		t.Fatal("a link is the same as a file")
	}
	if _, err := SameContent(orig, filepath.Join(root, "nothing")); err == nil {
		t.Fatal("want an error for a missing path")
	}
}
