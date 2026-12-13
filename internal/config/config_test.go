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

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"arxila.io/aiplam/internal/fsutil"
)

// TestTemplateTable checks the invariants the rest of aiplam relies on.
func TestTemplateTable(t *testing.T) {
	if TemplateTable[0].Name != "standard" {
		t.Fatalf("the standard template must come first")
	}
	seen := map[string]bool{}
	for _, tmpl := range TemplateTable {
		if seen[tmpl.Name] || tmpl.Name == CustomAgent || strings.Contains(tmpl.Name, ":") {
			t.Errorf("template name %q repeated, reserved or invalid", tmpl.Name)
		}
		seen[tmpl.Name] = true
		if tmpl.Product == "" {
			t.Errorf("%s: no product", tmpl.Name)
		}
		for _, user := range []bool{false, true} {
			for _, goos := range []string{"linux", "darwin", "windows"} {
				for _, spec := range []string{tmpl.Name, tmpl.Name + StandardVariant} {
					targets, ok := TemplateTargets(spec, user, goos)
					if !ok {
						if spec == tmpl.Name || tmpl.Standard {
							t.Errorf("%s: not found", spec)
						}
						continue
					}
					if len(targets) == 0 {
						t.Errorf("%s (user %v, %s): no targets", spec, user, goos)
					}
					if errs := CheckTargets(targets, user); len(errs) > 0 {
						t.Errorf("%s (user %v, %s): %v", spec, user, goos, errs)
					}
				}
			}
		}
	}
}

func TestTemplateTargets(t *testing.T) {
	check := func(spec string, user bool, goos, want string) {
		t.Helper()
		targets, ok := TemplateTargets(spec, user, goos)
		if !ok {
			t.Fatalf("%s: not found", spec)
		}
		var got []string
		for _, tt := range targets {
			got = append(got, tt.Kind+"="+tt.Folder)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s (user %v, %s) = %s, want %s", spec, user, goos, strings.Join(got, " "), want)
		}
	}
	check("claude", false, "linux", "skills=.claude/skills subagents=.claude/agents commands=.claude/commands "+
		"rules=.claude/rules")
	check("copilot", false, "linux", "skills=.github/skills subagents=.github/agents prompts=.github/prompts "+
		"instructions=.github/instructions")
	// In the user managed folder: other folders, and kinds that are only read in projects are left out.
	check("copilot", true, "linux", "skills=.copilot/skills subagents=.copilot/agents "+
		"instructions=.copilot/instructions")
	check("copilot:standard", true, "linux", "skills=.agents/skills subagents=.copilot/agents "+
		"instructions=.copilot/instructions")
	check("junie:standard", false, "darwin", "skills=.agents/skills subagents=.junie/agents "+
		"commands=.junie/commands rules=.junie/rules")
	check("junie", true, "darwin", "skills=.junie/skills subagents=.junie/agents commands=.junie/commands")
	check("codex", false, "linux", "skills=.agents/skills subagents=.codex/agents")
	check("codex:standard", false, "linux", "skills=.agents/skills subagents=.codex/agents")
	check("devin", true, "linux", "skills=.config/devin/skills subagents=.config/devin/agents rules=.devin/rules")
	check("devin", true, "windows", "skills=%APPDATA%/devin/skills subagents=%APPDATA%/devin/agents "+
		"rules=.devin/rules")
	check("devin", false, "windows", "skills=.devin/skills subagents=.devin/agents rules=.devin/rules")
	check("standard", true, "linux", "skills=.agents/skills")

	for _, spec := range []string{"claude:standard", "standard:standard", "unknown", "", ":standard", "custom"} {
		if _, ok := TemplateTargets(spec, false, "linux"); ok {
			t.Errorf("%q should not be a template", spec)
		}
	}
	names := TemplateList()
	if !strings.HasPrefix(names, "standard, claude, copilot, copilot:standard, cursor") ||
		strings.Contains(names, "claude:standard") {
		t.Errorf("TemplateList() = %s", names)
	}
}

func TestCleanTarget(t *testing.T) {
	for _, c := range []struct {
		folder string
		user   bool
		want   string // "" for an error
	}{
		{".claude/skills", false, ".claude/skills"},
		{"./a//b/", false, "a/b"},
		{"a/./b", false, "a/b"},
		{"my folder/x", false, "my folder/x"},
		{"../x", false, ""},
		{"a/../b", false, ""},
		{"/abs", false, ""},
		{"~/x", false, ""},
		{".", false, ""},
		{"", false, ""},
		{".aiplam/x", false, ""},
		{".AIPLAM", false, ""},
		{"%APPDATA%/devin/skills", false, ""},
		{"%APPDATA%/devin/skills", true, "%APPDATA%/devin/skills"},
		{"%APPDATA%/a/../b", true, ""},
		{"%APPDATA%", true, ""},
		{"%APPDATA%/", true, ""},
		{"./%APPDATA%/skills", false, ""},
		{"./%APPDATA%/skills", true, "%APPDATA%/skills"},
		{"a\nb", false, ""},
		{"a\tb", false, ""},
	} {
		got, err := CleanTarget(c.folder, c.user)
		if (err != nil) != (c.want == "") || got != c.want {
			t.Errorf("CleanTarget(%q, %v) = %q, %v; want %q", c.folder, c.user, got, err, c.want)
		}
	}
}

func TestCleanSubfolderAndFormat(t *testing.T) {
	for folder, want := range map[string]string{".": ".", "./": ".", "skills": "skills", "ai//skills/": "ai/skills",
		"..": "", "a/../b": "", "/x": "", "~/x": "", "": ""} {
		got, err := CleanSubfolder(folder)
		if (err != nil) != (want == "") || got != want {
			t.Errorf("CleanSubfolder(%q) = %q, %v; want %q", folder, got, err, want)
		}
	}
	for format, ok := range map[string]bool{"*": true, "x-*": true, "*.agent.md": true, "": false, "a/b": false,
		`a\b`: false, ".x*": false} {
		if err := CheckFormat(format); (err == nil) != ok {
			t.Errorf("CheckFormat(%q) = %v", format, err)
		}
	}
	for _, bad := range []string{"x-\n*", "x\r"} {
		if CheckFormat(bad) == nil {
			t.Errorf("CheckFormat(%q) accepted control characters", bad)
		}
		if _, err := CleanSubfolder(bad); err == nil {
			t.Errorf("CleanSubfolder(%q) accepted control characters", bad)
		}
	}
}

func TestMatchFormat(t *testing.T) {
	for _, c := range []struct {
		format, name string
		want         bool
	}{
		{"*", "anything", true},
		{"*", ".hidden", false},
		{"x-*", ".x-a", false},
		{"x-*", "x-a", true},
		{"x-*", "x-", true},
		{"x-*", "y-a", false},
		{"*.md", "a.md", true},
		{"*.md", "a.md.txt", false},
		{"*.agent.md", "a.agent.md", true},
		{"*.agent.md", "a.md", false},
		{"a*b*c", "abc", true},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "ac", false},
		{"a*b*b", "ab", false},
		{"a*b*b", "abb", true},
		{"ab*ba", "aba", false},
		{"exact", "exact", true},
		{"exact", "exactly", false},
		{"**", "x", true},
	} {
		if got := MatchFormat(c.format, c.name); got != c.want {
			t.Errorf("MatchFormat(%q, %q) = %v, want %v", c.format, c.name, got, c.want)
		}
	}
}

func TestCheckTargets(t *testing.T) {
	errs := CheckTargets(Targets{{"skills", ".claude/skills"}, {"skills", ".x"}, {"a", ".claude/skills"},
		{"b", ".claude"}, {"bad:kind", "y"}, {"c", "../z"}, {"skills", "./.x"}, {"skills", ".x/deeper"}}, false)
	want := []string{"same target folder", "one inside the other", "invalid kind 'bad:kind'", "cannot contain '..'",
		"kind 'skills' has target folder '.x' twice", "the target folders '.x' and '.x/deeper' of kind 'skills' are " +
			"one inside the other"}
	text := fmt.Sprint(errs)
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in %s", w, text)
		}
	}
	// ".claude" and ".claude-x" are not one inside the other; several folders for a kind are fine (in a custom
	// profile: see TestProfileTargetLists).
	if errs := CheckTargets(Targets{{"a", ".claude"}, {"b", ".claude-x"}, {"a", ".agents"}}, false); len(errs) > 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
	for kind, ok := range map[string]bool{"skills": true, "my-prompts": true, "": false, ".x": false, "a b": false,
		"a,b": false, "a/b": false, `a"b`: false} {
		if ValidKind(kind) != ok {
			t.Errorf("ValidKind(%q) != %v", kind, ok)
		}
	}
}

func TestProfileFiles(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	if _, err := LoadProfile(managed, "default"); !errors.Is(err, ErrNoProfile) {
		t.Fatalf("missing profile: %v", err)
	}
	prof := &Profile{Name: "default", Agent: "claude",
		Targets: Targets{{"skills", ".claude/skills"}, {"zeta", "z"}, {"alpha", "a"}},
		Playbooks: []Playbook{{Name: "x", Folder: "../pb", Mappings: map[string]Mapping{
			"skills": {Folder: ".", Format: "*"}, "alpha": {Folder: "a"}}}}}
	if err := SaveProfile(managed, prof); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ProfileFile(managed, "default"))
	if err != nil {
		t.Fatal(err)
	}
	// The targets keep their order.
	if !strings.Contains(string(data), "targets:\n  skills: .claude/skills\n  zeta: z\n  alpha: a\n") {
		t.Fatalf("unexpected file:\n%s", data)
	}
	got, err := LoadProfile(managed, "default")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "default" || got.Agent != "claude" || len(got.Targets) != 3 || got.Targets[1].Kind != "zeta" ||
		got.Playbooks[0].Mappings["skills"].Format != "*" || got.Playbooks[0].Mappings["alpha"].Folder != "a" {
		t.Fatalf("round trip: %+v", got)
	}
	if errs := got.Validate(managed, "default", false); len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	folder, format := got.Playbooks[0].Source("skills")
	if folder != "." || format != "*" {
		t.Errorf("Source(skills) = %s, %s", folder, format)
	}
	if folder, format := got.Playbooks[0].Source("alpha"); folder != "a" || format != "x-*" {
		t.Errorf("Source(alpha) = %s, %s", folder, format)
	}
	if folder, format := got.Playbooks[0].Source("zeta"); folder != "zeta" || format != "x-*" {
		t.Errorf("Source(zeta) = %s, %s", folder, format)
	}

	// Unknown fields and targets that are not a mapping are rejected.
	for _, content := range []string{"name: default\nfoo: 1\n", "name: default\ntargets: [a, b]\n",
		"name: default\ntargets:\n  skills: [[a]]\n", "name: default\ntargets:\n  skills: {a: b}\n",
		"name: default\ntargets:\n  skills: []\n", "name: default\ntargets:\n  skills: [a, ~]\n",
		"name: default\ntargets:\n  skills: a\n  rules: r\n  skills: b\n"} {
		if err := os.WriteFile(ProfileFile(managed, "default"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadProfile(managed, "default"); err == nil {
			t.Errorf("%q: want an error", content)
		}
	}
	// An empty file is an empty profile, which is not valid.
	if err := os.WriteFile(ProfileFile(managed, "default"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	empty, err := LoadProfile(managed, "default")
	if err != nil || len(empty.Validate(managed, "default", false)) != 2 {
		t.Fatalf("empty profile: %v, %v", err, empty.Validate(managed, "default", false))
	}
}

func TestProfileValidate(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	prof := &Profile{Name: "other", Agent: "nope", Targets: Targets{{"skills", "%APPDATA%/x"}},
		Playbooks: []Playbook{
			{Name: "", Folder: ""},
			{Name: "x", Folder: "/abs", Mappings: map[string]Mapping{"rules": {Folder: "r"},
				"skills": {Folder: "../out", Format: ".x"}}},
			{Name: "y", Folder: "pb"},
			{Name: "y", Folder: "pb"},
			{Name: "y", Folder: "other/pb"},
		}}
	text := fmt.Sprint(prof.Validate(managed, "default", false))
	for _, want := range []string{"name 'other' does not match", "unknown agent 'nope'", "can only be used in the user",
		"playbooks[0] has no name", "playbooks[0] has no folder", "must be a path relative", "'rules' is not a kind",
		"cannot contain '..'", "only match hidden", "registered more than once", "ids collide"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	// The name must be the file's, exactly (even on file systems that ignore case, so that the profile is saved back
	// to the same file everywhere); custom is a valid agent.
	ok := &Profile{Name: "default", Agent: CustomAgent, Targets: Targets{{"skills", "%APPDATA%/x"}}}
	if errs := ok.Validate(managed, "default", true); len(errs) > 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
	ok.Name = "Default"
	if errs := ok.Validate(managed, "default", true); len(errs) != 1 ||
		!strings.Contains(errs[0].Error(), "it must be 'default'") {
		t.Errorf("case mismatch: %v", errs)
	}
	// ProfileName finds the file's name.
	if err := SaveProfile(managed, &Profile{Name: "work"}); err != nil {
		t.Fatal(err)
	}
	if got := ProfileName(managed, "work"); got != "work" {
		t.Errorf("ProfileName(work) = %s", got)
	}
	want := "Work" // a file system that distinguishes case has no file for Work
	if ProfileExists(managed, "Work") {
		want = "work"
	}
	if got := ProfileName(managed, "Work"); got != want {
		t.Errorf("ProfileName(Work) = %s, want %s", got, want)
	}
}

func TestConfigFiles(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	if _, err := LoadConfig(managed, false); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("missing configuration: %v", err)
	}
	if err := SaveConfig(managed, &Config{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(ConfigFile(managed))
	if !strings.Contains(string(data), "profiles: []") {
		t.Fatalf("unexpected file:\n%s", data)
	}
	if err := SaveConfig(managed, &Config{Enabled: []*Profile{{Name: "a"}, {Name: "b"}}}); err != nil {
		t.Fatal(err)
	}
	conf, err := LoadConfig(managed, false)
	if err != nil || strings.Join(conf.Names(), ",") != "a,b" || !conf.IsEnabled(managed, "a") ||
		conf.IsEnabled(managed, "c") {
		t.Fatalf("round trip: %+v, %v", conf, err)
	}
	valid := func(name string) *Profile {
		return &Profile{Name: name, Agent: CustomAgent, Targets: Targets{{Kind: "skills", Folder: "s"}}}
	}
	bad := &Config{Enabled: []*Profile{valid("a"), valid("A"), valid("../x")}}
	if errs := bad.Validate(managed, false); len(errs) != 2 {
		t.Fatalf("errors: %v", errs)
	}
	if err := SaveProfile(managed, &Profile{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(managed), "x.yml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if profiles, err := Profiles(managed); err != nil || strings.Join(profiles, ",") != "b" {
		t.Fatalf("Profiles = %v, %v", profiles, err)
	}
}

// TestFileContents checks what configuration files may hold: one YAML document (a final '---' is harmless), and a
// folder for every target kind.
func TestFileContents(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	write := func(file, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for content, ok := range map[string]bool{
		"profiles: []\n":                    true,
		"profiles: []\n---\n":               true,
		"profiles: []\n---\nprofiles: []\n": false,
		"enabled: [a]\n":                    false,
	} {
		write(ConfigFile(managed), content)
		if _, err := LoadConfig(managed, false); (err == nil) != ok {
			t.Errorf("LoadConfig(%q): %v", content, err)
		}
	}
	for _, folder := range []string{"", "null", "~"} {
		write(ProfileFile(managed, "p"), "name: p\ntargets:\n  skills: "+folder+"\n")
		if _, err := LoadProfile(managed, "p"); err == nil || !strings.Contains(err.Error(), "has no target folder") {
			t.Errorf("target folder %q: %v", folder, err)
		}
	}
	write(ProfileFile(managed, "p"), "name: p\ntargets:\n  skills: 'null'\n")
	if prof, err := LoadProfile(managed, "p"); err != nil || prof.Targets[0].Folder != "null" {
		t.Errorf("a folder named null, quoted: %+v, %v", prof, err)
	}
}

// TestSaveKeepsPermissions checks that saving a file keeps the permissions it had.
func TestSaveKeepsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permissions")
	}
	managed := fsutil.Canonical(t.TempDir())
	if err := SaveProfile(managed, &Profile{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	file := ProfileFile(managed, "p")
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveProfile(managed, &Profile{Name: "p", Agent: CustomAgent}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions after saving: %v, %v", info.Mode(), err)
	}
}

func TestNames(t *testing.T) {
	for name, want := range map[string]bool{"x": true, "x.y_z-1": true, "-x": false, "x@y": false, "x/y": false,
		"": false} {
		if ValidName(name) != want {
			t.Errorf("ValidName(%q) != %v", name, want)
		}
	}
	for name, want := range map[string]bool{"work": true, "a_b-1": true, "a.b": false, LegacyName: false,
		"AIPLAM-CONFIG": false} {
		if ValidProfileName(name) != want {
			t.Errorf("ValidProfileName(%q) != %v", name, want)
		}
	}
	for folder, want := range map[string]bool{"pb": true, "../pb": true, "/pb": false, "~/pb": false, "": false} {
		if ValidFolder(folder) != want {
			t.Errorf("ValidFolder(%q) != %v", folder, want)
		}
	}
}

func TestFindManaged(t *testing.T) {
	root := fsutil.Canonical(t.TempDir())
	home := filepath.Join(root, "home")
	project := filepath.Join(home, "w", "project")
	outside := filepath.Join(root, "outside", "deep")
	for _, dir := range []string{filepath.Join(project, "a", "b"), outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mkManaged := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(start, want string) {
		t.Helper()
		got, ok := FindManaged(start, home)
		if (want == "") == ok || (ok && got != want) {
			t.Errorf("FindManaged(%s) = %s, %v; want %q", start, got, ok, want)
		}
	}
	// Nothing managed.
	check(filepath.Join(project, "a"), "")
	check(outside, "")
	// Above home is never considered from inside it: the walk stops at home.
	mkManaged(root)
	check(filepath.Join(project, "a"), "")
	// Outside home, the walk goes up to the root of the file system.
	check(outside, root)
	// A managed home applies from inside it, and from outside when nothing else is managed.
	mkManaged(home)
	check(filepath.Join(project, "a"), home)
	check(home, home)
	if err := os.Remove(Dir(root)); err != nil {
		t.Fatal(err)
	}
	check(outside, home)
	// The nearest managed folder wins.
	mkManaged(project)
	check(filepath.Join(project, "a", "b"), project)
	check(project, project)
	mkManaged(filepath.Join(project, "a"))
	check(filepath.Join(project, "a", "b"), filepath.Join(project, "a"))
}

func TestTargetDir(t *testing.T) {
	dir, stop, err := TargetDir("/m", ".claude/skills", "")
	if err != nil || dir != filepath.Join("/m", ".claude", "skills") || stop != "/m" {
		t.Errorf("TargetDir = %s, %s, %v", dir, stop, err)
	}
	dir, stop, err = TargetDir("/m", "%APPDATA%/devin/skills", "/appdata")
	if err != nil || dir != filepath.Join("/appdata", "devin", "skills") || stop != "/appdata" {
		t.Errorf("TargetDir = %s, %s, %v", dir, stop, err)
	}
	if _, _, err := TargetDir("/m", "%APPDATA%/devin/skills", ""); err == nil {
		t.Errorf("want an error without APPDATA")
	}
	dir, stop, err = TargetDir("/m", "./%APPDATA%/devin/skills", "/appdata") // written by hand
	if err != nil || dir != filepath.Join("/appdata", "devin", "skills") || stop != "/appdata" {
		t.Errorf("TargetDir with './' = %s, %s, %v", dir, stop, err)
	}
	if runtime.GOOS == "windows" { // written with backslashes, as CleanTarget accepts them there
		dir, stop, err = TargetDir(`C:\m`, `%APPDATA%\devin\skills`, `C:\appdata`)
		if err != nil || dir != `C:\appdata\devin\skills` || stop != `C:\appdata` {
			t.Errorf("TargetDir with backslashes = %s, %s, %v", dir, stop, err)
		}
	}
}

// TestDocsTemplates checks that the documentation's table of agent templates (docs/agents-in-detail.md) lists every template, in
// the order of TemplateTable.
func TestDocsTemplates(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "agents-in-detail.md"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, line := range strings.Split(string(data), "\n") {
		if name, ok := strings.CutPrefix(line, "| `"); ok {
			if name, _, ok := strings.Cut(name, "`"); ok {
				if _, _, known := LookupTemplate(name); known && !strings.Contains(name, ":") {
					listed = append(listed, name)
				}
			}
		}
	}
	var want []string
	for _, tmpl := range TemplateTable {
		want = append(want, tmpl.Name)
	}
	if got := strings.Join(listed, ","); got != strings.Join(want, ",") {
		t.Fatalf("docs/agents-in-detail.md lists the templates as %s, want %s", got, strings.Join(want, ","))
	}
}

// TestCheckWritableLinks checks which links to configuration files saving accepts.
func TestCheckWritableLinks(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	if err := SaveConfig(managed, &Config{}); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(managed, "dotfiles", "p.yaml")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for target, ok := range map[string]bool{
		inside: true,
		filepath.Join(managed, "dotfiles", "missing.yaml"):   false, // a link that leads nowhere for now
		filepath.Join(filepath.Dir(managed), "outside.yaml"): false,
	} {
		link := ProfileFile(managed, "p")
		_ = os.Remove(link)
		if err := os.Symlink(target, link); err != nil {
			if runtime.GOOS == "windows" {
				t.Skip("symbolic links need developer mode or administrator rights on Windows")
			}
			t.Fatal(err)
		}
		if err := CheckWritable(managed, link); (err == nil) != ok {
			t.Errorf("link to %s: %v", target, err)
		}
	}
}

// TestSaveThroughLinkNeedsConfigurationFolder checks that saving through a link writes its temporary file in the
// .aiplam folder, and fails (rather than writing it next to the file the link leads to) when it cannot.
func TestSaveThroughLinkNeedsConfigurationFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot write to")
	}
	managed := fsutil.Canonical(t.TempDir())
	if err := SaveConfig(managed, &Config{}); err != nil {
		t.Fatal(err)
	}
	if err := SaveProfile(managed, &Profile{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	backing := filepath.Join(managed, "dotfiles", "p.yaml")
	if err := os.MkdirAll(filepath.Dir(backing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(ProfileFile(managed, "p"), backing); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "dotfiles", "p.yaml"), ProfileFile(managed, "p")); err != nil {
		t.Fatal(err)
	}
	if err := SaveProfile(managed, &Profile{Name: "p", Agent: CustomAgent}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(Dir(managed), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(Dir(managed), 0o755) })
	if err := SaveProfile(managed, &Profile{Name: "p"}); err == nil {
		t.Error("saved without the .aiplam folder for the temporary file")
	}
	if items, _ := os.ReadDir(filepath.Dir(backing)); len(items) != 1 {
		t.Errorf("files next to the backing file: %d", len(items))
	}
}

// TestCheckWritableBesideFolderNamedLikeConfiguration checks that a folder named like the configuration file, next to
// the file a configuration link leads to, is not taken for another managed folder's configuration file.
func TestCheckWritableBesideFolderNamedLikeConfiguration(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	if err := SaveConfig(managed, &Config{}); err != nil {
		t.Fatal(err)
	}
	backing := filepath.Join(managed, "dotfiles", "p.yaml")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(backing), LocalDirName, EnabledName+FileExt), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backing, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(backing, ProfileFile(managed, "p")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links need developer mode or administrator rights on Windows")
		}
		t.Fatal(err)
	}
	if err := CheckWritable(managed, ProfileFile(managed, "p")); err != nil {
		t.Errorf("refused: %v", err)
	}
}

// TestProfileTargetLists checks target folders given as lists: written and read back in order, each kind once, and
// only allowed in custom profiles.
func TestProfileTargetLists(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	prof := &Profile{Name: "default", Agent: CustomAgent, Targets: Targets{{"skills", ".claude/skills"},
		{"rules", ".claude/rules"}, {"skills", ".agents/skills"}}}
	if err := SaveProfile(managed, prof); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ProfileFile(managed, "default"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "targets:\n  skills: [.claude/skills, .agents/skills]\n  rules: .claude/rules\n") {
		t.Fatalf("unexpected file:\n%s", data)
	}
	got, err := LoadProfile(managed, "default")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Targets.Same(prof.Targets) || strings.Join(got.Targets.Kinds(), ",") != "skills,rules" ||
		strings.Join(got.Targets.Folders("skills"), ",") != ".claude/skills,.agents/skills" {
		t.Fatalf("read back: %+v", got.Targets)
	}
	if errs := got.Validate(managed, "default", false); len(errs) > 0 {
		t.Fatalf("custom profile: %v", errs)
	}
	got.Agent = "claude"
	if errs := got.Validate(managed, "default", false); len(errs) != 1 ||
		!strings.Contains(errs[0].Error(), "kind 'skills' has several target folders, which only a custom profile can "+
			"have") {
		t.Fatalf("template profile: %v", errs)
	}
	if prof.Targets.Same(Targets{{"skills", ".claude/skills"}, {"rules", ".claude/rules"}, {"skills", ".x"}}) ||
		prof.Targets.Same(Targets{{"skills", ".claude/skills"}, {"rules", ".claude/rules"}}) {
		t.Fatal("Same: different targets taken for the same")
	}
}

// TestProfileTargetsAsStrings checks that target folders that YAML would read as something else (null, a number, a
// boolean) are written so that they are read back as the same folders, alone or in a list.
func TestProfileTargetsAsStrings(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	for _, targets := range []Targets{
		{{"skills", "null"}}, {{"skills", "~"}}, {{"skills", "true"}}, {{"skills", "1.5"}},
		{{"skills", ".a"}, {"skills", "null"}, {"rules", "yes"}},
	} {
		prof := &Profile{Name: "default", Agent: CustomAgent, Targets: targets}
		if err := SaveProfile(managed, prof); err != nil {
			t.Fatal(err)
		}
		got, err := LoadProfile(managed, "default")
		if err != nil {
			t.Fatalf("%v: %v", targets, err)
		}
		if !got.Targets.Same(targets) || len(got.Targets) != len(targets) {
			t.Errorf("%v read back as %v", targets, got.Targets)
		}
	}
}

// TestSame checks when two profiles say the same, however they are written.
func TestSame(t *testing.T) {
	base := func() *Profile {
		return &Profile{Name: "p", Agent: CustomAgent,
			Targets: Targets{{Kind: "skills", Folder: ".agents/skills"}, {Kind: "rules", Folder: "rules"}},
			Playbooks: []Playbook{{Name: "x", Folder: "../x"}, {Name: "y", Folder: "../y",
				Mappings: map[string]Mapping{"rules": {Folder: "a", Format: "*"}}}}}
	}
	for what, c := range map[string]struct {
		change func(p *Profile)
		same   bool
	}{
		"nothing": {func(*Profile) {}, true},
		"order of the target folders": {func(p *Profile) {
			p.Targets[0], p.Targets[1] = p.Targets[1], p.Targets[0]
		}, true},
		"order of the playbooks": {func(p *Profile) {
			p.Playbooks[0], p.Playbooks[1] = p.Playbooks[1], p.Playbooks[0]
		}, true},
		"the folder of a playbook, written differently": {func(p *Profile) { p.Playbooks[0].Folder = "./../x/" }, true},
		"default mapping, written": {func(p *Profile) {
			p.Playbooks[0].Mappings = map[string]Mapping{"skills": {Folder: "skills", Format: "x-*"}}
		}, true},
		"name":              {func(p *Profile) { p.Name = "q" }, false},
		"agent":             {func(p *Profile) { p.Agent = "claude" }, false},
		"target folder":     {func(p *Profile) { p.Targets[1].Folder = "other" }, false},
		"one target fewer":  {func(p *Profile) { p.Targets = p.Targets[:1] }, false},
		"one playbook less": {func(p *Profile) { p.Playbooks = p.Playbooks[:1] }, false},
		"playbook name":     {func(p *Profile) { p.Playbooks[0].Name = "z" }, false},
		"playbook folder":   {func(p *Profile) { p.Playbooks[0].Folder = "../z" }, false},
		"mapping":           {func(p *Profile) { p.Playbooks[1].Mappings["rules"] = Mapping{Folder: "b", Format: "*"} }, false},
		"format":            {func(p *Profile) { p.Playbooks[1].Mappings["rules"] = Mapping{Folder: "a", Format: "y-*"} }, false},
	} {
		changed := base()
		c.change(changed)
		if base().Same(changed) != c.same || changed.Same(base()) != c.same {
			t.Errorf("%s changed: Same is not %v", what, c.same)
		}
	}
}

// TestLocalFolder checks that the enabled profiles are kept in a folder that git ignores, and that they are the same once
// read again.
func TestLocalFolder(t *testing.T) {
	managed := fsutil.Canonical(t.TempDir())
	prof := &Profile{Name: "p", Agent: CustomAgent, Targets: Targets{{Kind: "skills", Folder: "s"}},
		Playbooks: []Playbook{{Name: "x", Folder: "../x", Mappings: map[string]Mapping{"skills": {Folder: "a", Format: "*"}}}}}
	if err := SaveConfig(managed, &Config{Enabled: []*Profile{prof}}); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(LocalDir(managed), ".gitignore")
	if data, err := os.ReadFile(ignore); err != nil || !strings.HasSuffix(string(data), "\n*\n") {
		t.Errorf(".gitignore: %q, %v", data, err)
	}
	conf, err := LoadConfig(managed, false)
	if err != nil || conf.Migrate || len(conf.Enabled) != 1 || !conf.Enabled[0].Same(prof) {
		t.Fatalf("%+v, %v", conf, err)
	}
	// What is in the .gitignore is left as it is.
	if err := os.WriteFile(ignore, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(managed, conf); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(ignore); string(data) != "mine\n" {
		t.Errorf(".gitignore replaced: %q", data)
	}
}

// TestCheckWritableOtherConfiguration checks that the profiles of another managed folder are not written through a link,
// but those of a dotfiles folder are, also when it keeps files of version 1.1, or holds managed's own enabled profiles.
func TestCheckWritableOtherConfiguration(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		own   bool // whether the enabled profiles there are managed's own
		ok    bool
	}{
		"profiles only":         {nil, false, true},
		"enabled profiles":      {[]string{LocalDirName + "/" + EnabledName + FileExt}, false, false},
		"own enabled profiles":  {[]string{LocalDirName + "/" + EnabledName + FileExt}, true, true},
		"dotfiles, version 1.1": {[]string{LegacyName + FileExt, ".lock"}, false, true},
	} {
		managed := fsutil.Canonical(t.TempDir())
		other := filepath.Join(managed, "dotfiles")
		for _, file := range append(c.files, "p.yaml") {
			path := filepath.Join(other, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := SaveConfig(managed, &Config{}); err != nil {
			t.Fatal(err)
		}
		links := map[string]string{ProfileFile(managed, "p"): "p.yaml"}
		if c.own {
			if err := os.Remove(EnabledFile(managed)); err != nil {
				t.Fatal(err)
			}
			links[EnabledFile(managed)] = filepath.Join(LocalDirName, EnabledName+FileExt)
		}
		for link, target := range links {
			if err := os.Symlink(filepath.Join(other, target), link); err != nil {
				if runtime.GOOS == "windows" {
					t.Skip("symbolic links need developer mode or administrator rights on Windows")
				}
				t.Fatal(err)
			}
		}
		err := CheckWritable(managed, ProfileFile(managed, "p"))
		if (err == nil) != c.ok || (err != nil && !strings.Contains(err.Error(), EnabledName+FileExt)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
