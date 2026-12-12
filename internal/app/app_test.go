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

package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"testing"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
	"arxila.io/aiplam/internal/gitinfo"
	"arxila.io/aiplam/internal/playbook"
	"arxila.io/aiplam/internal/term"
)

type env struct {
	t    *testing.T
	root string
	home string
	app  *App
	// noYes stops run from giving --yes to the commands that ask before changing links (see App.confirm), which the
	// tests run without a terminal.
	noYes bool
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := fsutil.Canonical(t.TempDir())
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	return &env{t: t, root: root, home: home,
		app: &App{Home: home, Cwd: root, Git: gitinfo.NewReader(), GOOS: "linux"}}
}

// run runs aiplam with args and returns the exit code, stdout and stderr.
func (e *env) run(args ...string) (int, string, string) {
	e.t.Helper()
	var out, errOut bytes.Buffer
	e.app.Stdout, e.app.Stderr = &out, &errOut
	e.app.gitWarned = false
	e.app.fileLinks = nil
	if !e.noYes && len(args) > 0 {
		for _, c := range commands {
			if c.name == args[0] && c.confirms {
				args = append([]string{"--yes"}, args...)
			}
		}
	}
	code := e.app.Run(args)
	return code, out.String(), errOut.String()
}

// mustRun runs aiplam and fails the test unless it exits with want.
func (e *env) mustRun(want int, args ...string) (string, string) {
	e.t.Helper()
	code, out, errOut := e.run(args...)
	if code != want {
		e.t.Fatalf("aiplam %s: exit %d, want %d\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), code, want, out,
			errOut)
	}
	return out, errOut
}

// slashed returns s with its backslashes turned into slashes on Windows, where aiplam prints paths with backslashes,
// so that tests can expect paths written with slashes on every system.
func slashed(s string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(s, `\`, "/")
	}
	return s
}

// contains reports whether out contains want, taking slashes and backslashes as the same on Windows (see slashed).
func contains(out, want string) bool {
	return strings.Contains(slashed(out), slashed(want))
}

// mustFail runs aiplam, expects exit code want and a message containing each of msgs (in stdout or stderr).
func (e *env) mustFail(want int, msgs []string, args ...string) {
	e.t.Helper()
	out, errOut := e.mustRun(want, args...)
	for _, msg := range msgs {
		if !contains(out+errOut, msg) {
			e.t.Fatalf("aiplam %s: missing %q in:\n%s%s", strings.Join(args, " "), msg, out, errOut)
		}
	}
}

// file creates a file (and its folders) at a path relative to the root.
func (e *env) file(rel string) string {
	e.t.Helper()
	path := filepath.Join(e.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return path
}

// skill creates a skill folder (with a SKILL.md) under dir.
func (e *env) skill(dir, name string) string {
	e.t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("---\nname: "+name+"\n---\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return path
}

// playbook creates a playbook folder under root with the given skills in its skills/ subfolder.
func (e *env) playbook(rel string, skills ...string) string {
	e.t.Helper()
	dir := filepath.Join(e.root, rel)
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o755); err != nil {
		e.t.Fatal(err)
	}
	for _, s := range skills {
		e.skill(filepath.Join(dir, "skills"), s)
	}
	return dir
}

func (e *env) mkdir(dir string) string {
	e.t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	return dir
}

func (e *env) homeSkills() string { return filepath.Join(e.home, ".agents", "skills") }

// assertLink checks that path is a link to target.
func (e *env) assertLink(path, target string) {
	e.t.Helper()
	state, current, err := fsutil.Inspect(path)
	if err != nil || state != fsutil.Link || !fsutil.SamePath(current, target) {
		e.t.Fatalf("%s: want a link to %s, got state %v -> %q (err %v)", path, target, state, current, err)
	}
}

func (e *env) assertMissing(path string) {
	e.t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		e.t.Fatalf("%s should not exist", path)
	}
}

// profile loads a profile of a managed folder.
func (e *env) profile(managed, name string) *config.Profile {
	e.t.Helper()
	prof, err := config.LoadProfile(managed, name)
	if err != nil {
		e.t.Fatal(err)
	}
	return prof
}

func (e *env) enabled(managed string) string {
	e.t.Helper()
	conf, err := config.LoadConfig(managed, managed == e.home)
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.Join(conf.Names(), ",")
}

// enableByHand writes the file of the enabled profiles with the profiles named, as their files define them.
func (e *env) enableByHand(managed string, names ...string) {
	e.t.Helper()
	conf := &config.Config{}
	for _, name := range names {
		conf.Enabled = append(conf.Enabled, e.profile(managed, name))
	}
	if err := config.SaveConfig(managed, conf); err != nil {
		e.t.Fatal(err)
	}
}

// writeProfile replaces the content of a profile's file.
func (e *env) writeProfile(managed, profile, content string) {
	e.t.Helper()
	if err := os.WriteFile(config.ProfileFile(managed, profile), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func TestCommandsNeedManagedFolder(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{{"status"}, {"list"}, {"update", "x"}, {"add", "x", "."}, {"remove", "x"},
		{"profile", "list"}, {"list", "--user"}} {
		e.mustFail(ExitFailure, []string{"aiplam init"}, args...)
	}
	// A .aiplam folder without configuration.
	e.mkdir(filepath.Join(e.home, ".aiplam"))
	e.mustFail(ExitFailure, []string{"has a .aiplam folder but no profiles", "aiplam init --user"},
		"status", "--user")
}

func TestOneCommandAtATime(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	dir := config.Dir(e.home)
	if ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore")); err != nil ||
		!strings.Contains(string(ignore), "/.lock\n") {
		t.Fatalf(".aiplam/.gitignore: %q, %v", ignore, err)
	}
	// While another command holds the lock, commands that change the managed folder fail; status and list still run.
	unlock, err := fsutil.Lock(filepath.Join(dir, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	pb := e.playbook("p", "x-a")
	for _, args := range [][]string{{"add", "x", pb}, {"update", "x"}, {"profile", "add", "o", "-a", "standard"}} {
		e.mustFail(ExitFailure, []string{"another aiplam command"}, args...)
	}
	e.mustRun(ExitOK, "list", "-u")
	e.mustRun(ExitOK, "status", "-u")
	unlock()
	e.mustRun(ExitOK, "add", "x", pb, "-u")
}

func TestInitUsage(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"init"}, "init needs a folder"},
		{[]string{"init", project}, "init needs the target folders: an agent template with --agent (standard, claude"},
		{[]string{"init", project, "-u", "-a", "claude"}, "give either a folder or --user"},
		{[]string{"init", project, "x", "-a", "claude"}, "unexpected argument: x"},
		{[]string{"init", project, "-a", "claude", "-f", "skills:x"}, "give either --agent or --folder"},
		{[]string{"init", project, "-a", "claude", "-a", "junie"}, "--agent can be given only once"},
		{[]string{"init", project, "-a", "nope"}, "unknown agent template 'nope'"},
		{[]string{"init", project, "-a", "claude:standard"}, "unknown agent template 'claude:standard'"},
		{[]string{"init", project, "-f", "skills"}, "must be <kind>:<targetfolder>"},
		{[]string{"init", project, "-f", "skills:../x"}, "cannot contain '..'"},
		{[]string{"init", project, "-f", "skills:%APPDATA%/x"}, "only exists on Windows"},
		{[]string{"init", "-u", "-f", "skills:%APPDATA%/x"}, "only exists on Windows"},
		{[]string{"init", "-u", "-f", "skills:./%APPDATA%/x"}, "only exists on Windows"},
		{[]string{"init", project, "-f", "skills:a,rules:a"}, "the same target folder"},
		{[]string{"init", project, "-f", "skills:\"a"}, "unterminated quote"},
		{[]string{"init", project, "-a", "claude", "-p", "aiplam-config"}, "invalid profile name"},
		{[]string{"init", project, "--base", "x"}, "unknown option: --base"},
		{[]string{"init", project, "-g"}, "unknown option: -g"},
	} {
		code, _, errOut := e.run(c.args...)
		if code != ExitUsage || !contains(errOut, c.msg) {
			t.Errorf("%v: exit %d, %q; want a usage error with %q", c.args, code, errOut, c.msg)
		}
		// Usage errors show the synopsis only.
		if code == ExitUsage && (!contains(errOut, "--help' for") || contains(errOut, "Examples:")) {
			t.Errorf("%v: unexpected usage text: %s", c.args, errOut)
		}
	}
	e.assertMissing(filepath.Join(project, ".aiplam"))
	e.mustFail(ExitFailure, []string{"does not exist"}, "init", filepath.Join(e.root, "nope"), "-a", "claude")
}

func TestInit(t *testing.T) {
	e := newEnv(t)
	out, _ := e.mustRun(ExitOK, "init", "--user", "--agent", "copilot")
	for _, want := range []string{"Managed folder: ~ (user managed folder)", "Created profile 'default'",
		"skills: .copilot/skills", "instructions: .copilot/instructions"} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	prof := e.profile(e.home, "default")
	if prof.Name != "default" || prof.Agent != "copilot" || len(prof.Targets) != 3 || e.enabled(e.home) != "default" {
		t.Fatalf("profile: %+v", prof)
	}
	e.mustFail(ExitFailure, []string{"is already a managed folder"}, "init", "-u", "-a", "claude")
	// The home folder given as a folder is the user managed folder: its targets are the user ones.
	e2 := newEnv(t)
	e2.mustRun(ExitOK, "init", e2.home, "-a", "opencode")
	if f, _ := e2.profile(e2.home, "default").Targets.Folder("skills"); f != ".config/opencode/skills" {
		t.Fatalf("home given as a folder: %s", f)
	}

	// Several profiles, all enabled, with targets given by hand (quoted, with commas and spaces).
	project := e.mkdir(filepath.Join(e.home, "w", "project"))
	out, _ = e.mustRun(ExitOK, "init", project, "-f", `skills:.agents/skills,rules:"my rules, all"`, "-f",
		"notes:docs/notes", "-p", "a,b", "-p", "c")
	if e.enabled(project) != "a,b,c" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	prof = e.profile(project, "b")
	if prof.Agent != config.CustomAgent || len(prof.Targets) != 3 || prof.Targets[1].Folder != "my rules, all" ||
		prof.Targets[2].Kind != "notes" {
		t.Fatalf("profile b: %+v", prof)
	}
	if !contains(out, "is inside managed folder '~'") || contains(out, "git repository") {
		t.Fatalf("unexpected notes:\n%s", out)
	}
	// A leftover profile file without configuration is not overwritten.
	leftover := e.mkdir(filepath.Join(e.root, "leftover"))
	e.mustRun(ExitOK, "init", leftover, "-a", "claude")
	if err := os.RemoveAll(config.LocalDir(leftover)); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"already a managed folder: it has profiles ('default')"}, "init", leftover, "-a", "claude")

	// In a git repository, init says that the links must be ignored.
	repo := e.mkdir(filepath.Join(e.root, "repo"))
	e.mkdir(filepath.Join(repo, ".git"))
	out, _ = e.mustRun(ExitOK, "init", repo, "-a", "junie:standard")
	if !contains(out, "links aiplam makes belong to each machine and must be ignored by git") {
		t.Fatalf("unexpected git note:\n%s", out)
	}
}

func TestAddAndMappings(t *testing.T) {
	needFileLinks(t)
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a", "x-b", "y-c")
	e.file("pb/skills/.x-hidden/SKILL.md")
	e.file("pb/agents/x-r.md")
	e.file("pb/subagents/x-s.md")
	e.file("pb/rules/x-style.md")
	claude := filepath.Join(e.home, ".claude")

	// Defaults: the subfolder named like the kind, and the format '<name>-*'.
	out, _ := e.mustRun(ExitOK, "add", "x", pb)
	for _, want := range []string{"skills: " + filepath.Join(pb, "skills") + ", format 'x-*': 2 artifact(s)",
		"commands: " + filepath.Join(pb, "commands") + ", format 'x-*': not found", "Added x (profile 'default')."} {
		if !contains(out, strings.ReplaceAll(want, e.home, "~")) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	e.assertLink(filepath.Join(claude, "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.assertLink(filepath.Join(claude, "agents", "x-s.md"), filepath.Join(pb, "subagents", "x-s.md"))
	e.assertLink(filepath.Join(claude, "rules", "x-style.md"), filepath.Join(pb, "rules", "x-style.md"))
	e.assertMissing(filepath.Join(claude, "skills", ".x-hidden"))
	e.assertMissing(filepath.Join(claude, "commands"))
	e.mustFail(ExitFailure, []string{"already registered", "aiplam update x"}, "add", "x", pb)
	e.mustRun(ExitOK, "remove", "x")
	e.assertMissing(claude)

	// Mappings: another subfolder, a format, the playbook root; stored in the profile.
	e.mustRun(ExitOK, "add", "team", pb, "-f", "subagents:agents:*.md", "--folder", "skills:skills:*")
	e.assertLink(filepath.Join(claude, "agents", "x-r.md"), filepath.Join(pb, "agents", "x-r.md"))
	e.assertLink(filepath.Join(claude, "skills", "y-c"), filepath.Join(pb, "skills", "y-c"))
	e.assertMissing(filepath.Join(claude, "skills", ".x-hidden")) // never, whatever the format
	m := e.profile(e.home, "default").Playbooks[0].Mappings
	if m["subagents"].Folder != "agents" || m["subagents"].Format != "*.md" || m["skills"].Format != "*" ||
		len(m) != 2 {
		t.Fatalf("mappings: %+v", m)
	}
	e.mustRun(ExitOK, "remove", "team")

	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"-f", "prompts:p"}, "'prompts' is not a kind of profile 'default' (its kinds: skills, subagents"},
		{[]string{"-f", "skills:../x"}, "cannot contain '..'"},
		{[]string{"-f", "skills:" + pb}, "must be a relative path"},
		{[]string{"-f", "skills"}, "must be <kind>:<subfolder>[:<format>]"},
		{[]string{"-f", "skills::*"}, "the playbook subfolder is empty"},
		{[]string{"-f", "skills:.:a/b"}, "cannot contain path separators"},
		{[]string{"-f", "skills:.:.x*"}, "would only match hidden files and folders"},
		{[]string{"-f", "skills:a,skills:b"}, "kind 'skills' is given more than once"},
		{[]string{"-f", "skills:a:b:c"}, "must be <kind>:<subfolder>[:<format>]"},
	} {
		code, _, errOut := e.run(append([]string{"add", "x", pb}, c.args...)...)
		if code != ExitUsage || !contains(errOut, c.msg) {
			t.Errorf("%v: exit %d, %q; want %q", c.args, code, errOut, c.msg)
		}
	}
	if n := len(e.profile(e.home, "default").Playbooks); n != 0 {
		t.Fatalf("%d playbooks registered", n)
	}
	// Subfolders that do not exist yet are fine: what appears is linked by update.
	empty := e.mkdir(filepath.Join(e.root, "empty"))
	_, errOut := e.mustRun(ExitOK, "add", "z", empty)
	if !contains(errOut, "no artifacts were found") {
		t.Fatalf("want a warning: %s", errOut)
	}
	e.skill(filepath.Join(empty, "skills"), "z-new")
	e.mustRun(ExitOK, "update", "z")
	e.assertLink(filepath.Join(claude, "skills", "z-new"), filepath.Join(empty, "skills", "z-new"))
}

func TestProfilesToActOn(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "a,b")
	e.mustRun(ExitOK, "profile", "add", "off", "-f", "skills:off/skills")
	pb := e.playbook("pb", "x-a", "y-b")

	// With two enabled profiles, --profile is needed.
	e.mustFail(ExitFailure, []string{"2 profiles are enabled ('a', 'b'): choose the profile to register the playbook in"},
		"add", "x", pb)
	e.mustRun(ExitOK, "add", "x", pb, "-p", "a")
	// Several profiles at once, enabled or not: registered in each, linked in the enabled ones.
	out, _ := e.mustRun(ExitOK, "add", "y", pb, "-p", "b,off")
	if !contains(out, "Nothing was linked in profile 'off'") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.assertLink(filepath.Join(e.homeSkills(), "y-b"), filepath.Join(pb, "skills", "y-b"))
	e.assertMissing(filepath.Join(e.home, "off"))
	if len(e.profile(e.home, "off").Playbooks) != 1 || len(e.profile(e.home, "b").Playbooks) != 1 {
		t.Fatal("not registered in both profiles")
	}
	e.mustFail(ExitFailure, []string{"profile 'nope' does not exist"}, "add", "z", pb, "-p", "nope")
	e.mustFail(ExitFailure, []string{"choose the profile to update the playbook in"}, "update", "x")
	e.mustFail(ExitFailure, []string{"no playbook of profile 'b' is registered with name, id or playbook folder 'x'"},
		"update", "x", "-p", "a,b")
	out, _ = e.mustRun(ExitOK, "update", "y", "-p", "b,off")
	if !contains(out, "Nothing to update for playbook y (profile 'off')") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.mustRun(ExitOK, "remove", "y", "-p", "b,off")
	e.assertMissing(filepath.Join(e.homeSkills(), "y-b"))
	if len(e.profile(e.home, "off").Playbooks) != 0 {
		t.Fatal("not removed from profile off")
	}
	e.mustFail(ExitUsage, []string{"'aiplam profile' does not take --profile"}, "profile", "list", "-p", "a")
	e.mustFail(ExitUsage, []string{"'aiplam status' does not take --profile"}, "status", "-p", "a")
}

func TestCollisions(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a", "x-data-b")
	other := e.playbook("other", "x-a")
	e.mustRun(ExitOK, "add", "x", pb)

	// Another playbook of the same profile linking the same name: from another folder, or from the same folder with
	// an overlapping format.
	e.mustFail(ExitFailure, []string{"x-a (skills) of playbook x@other (profile 'default')",
		"would also be linked by x@pb", "was not added"}, "add", "x", other)
	e.mustFail(ExitFailure, []string{"x-data-b (skills) of playbook x-data (profile 'default')",
		"would also be linked by x"}, "add", "x-data", pb)
	if n := len(e.profile(e.home, "default").Playbooks); n != 1 {
		t.Fatalf("%d playbooks registered", n)
	}
	// A format that does not overlap is fine.
	e.mustRun(ExitOK, "add", "y", other, "-f", "skills:skills:nothing-*")

	// Something already where a link must go, even a link to the same artifact made by hand.
	third := e.playbook("third", "t-a", "t-b")
	if err := symlink(t, filepath.Join(third, "skills", "t-a"), filepath.Join(e.homeSkills(), "t-a")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"'~/.agents/skills/t-a' already exists, linking to the same artifact, but it " +
		"does not belong to this playbook"}, "add", "t", third)
	e.assertMissing(filepath.Join(e.homeSkills(), "t-b"))

	// Copies in the way (as when moving from copied skills): identical or not, they are refused, and told apart.
	copies := e.playbook("copies", "c-same", "c-meta", "c-diff")
	// An artifact that is a link, in the playbook, to its real folder: compared by what it leads to.
	real := e.skill(filepath.Join(copies, "real"), "c-link")
	if err := symlink(t, real, filepath.Join(copies, "skills", "c-link")); err != nil {
		t.Fatal(err)
	}
	for name, extra := range map[string]string{"c-same": "", "c-meta": ".DS_Store", "c-diff": "notes.md", "c-link": ""} {
		copied := e.skill(e.homeSkills(), name)
		if extra != "" {
			if err := os.WriteFile(filepath.Join(copied, extra), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	identical := "already exists and is not a link (an identical copy of the artifact: it can be removed)"
	e.mustFail(ExitFailure, []string{"'~/.agents/skills/c-same' " + identical, "'~/.agents/skills/c-meta' " + identical,
		"'~/.agents/skills/c-link' " + identical,
		"'~/.agents/skills/c-diff' already exists and is not a link (it differs from the artifact)"}, "add", "c", copies)
	for _, name := range []string{"c-same", "c-meta", "c-diff", "c-link"} {
		if err := os.RemoveAll(filepath.Join(e.homeSkills(), name)); err != nil {
			t.Fatal(err)
		}
	}

	// The same playbook in a second profile: it cannot be enabled besides the first one, but it can replace it.
	e.mustRun(ExitOK, "profile", "add", "second", "-a", "standard")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "second")
	e.mustFail(ExitFailure, []string{"the same playbook (name 'x', playbook folder '" + strings.ReplaceAll(pb, e.home,
		"~") + "') is registered in x (profile 'default')", "nothing was changed"}, "profile", "enable", "second")
	if e.enabled(e.home) != "default" {
		t.Fatal("the enabled profiles changed")
	}
	out, _ := e.mustRun(ExitOK, "profile", "switch", "second")
	if contains(out, "x-a") { // kept, moved from default to second
		t.Fatalf("unexpected changes:\n%s", out)
	}
	e.assertLink(filepath.Join(e.homeSkills(), "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "status", "-u")

	// Enabling several profiles at once is all-or-nothing.
	e.mustRun(ExitOK, "profile", "add", "third", "-a", "standard")
	e.mustRun(ExitOK, "add", "z", e.playbook("zpb", "z-a"), "-p", "third")
	e.mustFail(ExitFailure, []string{"nothing was changed"}, "profile", "enable", "third,default")
	e.assertMissing(filepath.Join(e.homeSkills(), "z-a"))
	if e.enabled(e.home) != "second" {
		t.Fatal("the enabled profiles changed")
	}
	e.mustRun(ExitOK, "profile", "enable", "third")
	e.assertLink(filepath.Join(e.homeSkills(), "z-a"), filepath.Join(e.root, "zpb", "skills", "z-a"))
}

func TestUpdateAndRemove(t *testing.T) {
	needFileLinks(t)
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.home, "project"))
	e.mustRun(ExitOK, "init", project, "-f", "skills:ai/agents/skills,notes:ai/notes")
	e.app.Cwd = project
	pb := e.playbook("home/project/pb", "x-a", "x-b") // inside the project: its managed folder applies there
	e.file("home/project/pb/notes/x-n.txt")
	e.mustRun(ExitOK, "add", "x", pb)
	skills := filepath.Join(project, "ai", "agents", "skills")

	e.skill(filepath.Join(pb, "skills"), "x-c")
	if err := os.RemoveAll(filepath.Join(pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	e.file("home/project/ai/agents/skills/mine.txt") // added by hand
	e.app.Cwd = pb                                   // the playbook registered for the current folder
	out, _ := e.mustRun(ExitOK, "update")
	for _, want := range []string{"Updating playbook x of profile 'default'", "+ ~/project/ai/agents/skills/x-c",
		"- ~/project/ai/agents/skills/x-b (broken link: its artifact no longer exists)", "Managed folder: ~/project",
		"Updated x (profile 'default').\n"} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	e.app.Cwd = project
	out, _ = e.mustRun(ExitOK, "update", "x")
	if !contains(out, "up to date") || contains(out, "Updated") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	// Removing unlinks, and removes the folders left empty up to the managed folder; hand-added files stay.
	out, _ = e.mustRun(ExitOK, "remove", pb)
	if !contains(out, "~/project/ai/notes (empty folder removed)") || !contains(out, "Removed x (profile 'default').") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.assertMissing(filepath.Join(project, "ai", "notes"))
	if _, err := os.Stat(filepath.Join(skills, "mine.txt")); err != nil {
		t.Fatal("hand-added file removed")
	}
	e.mustFail(ExitUsage, []string{"remove needs a name"}, "remove")
	e.mustFail(ExitFailure, []string{"no playbook of profile 'default' is registered with name, id or playbook folder"},
		"remove", "x")
}

func TestUpdateAll(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.mustRun(ExitOK, "profile", "disable", "default")
	e.mustFail(ExitFailure, []string{"no profile is enabled, so there is nothing to update"}, "update", "--all")
	e.mustRun(ExitOK, "profile", "enable", "default")
	out, _ := e.mustRun(ExitOK, "update", "--all")
	if !contains(out, "No playbooks are registered in profile(s) 'default': nothing to update.") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	a, b := e.playbook("a", "a-1"), e.playbook("b", "b-1")
	e.mustRun(ExitOK, "add", "a", a)
	e.mustRun(ExitOK, "add", "b", b)
	e.mustRun(ExitOK, "profile", "add", "other", "-a", "claude")
	c := e.playbook("c", "c-1")
	e.mustRun(ExitOK, "add", "c", c, "-p", "other")
	e.mustRun(ExitOK, "profile", "enable", "other")

	// New artifacts in every playbook: status suggests --all, which updates them all, in every enabled profile.
	for _, pb := range []string{a, b, c} {
		e.skill(filepath.Join(pb, "skills"), filepath.Base(pb)+"-2")
	}
	e.mustFail(ExitFailure, []string{"'aiplam update --all' updates the 3 playbooks at once."}, "status")
	out, _ = e.mustRun(ExitOK, "update", "-A")
	for _, want := range []string{"Updating playbook a of profile 'default'", "Updating playbook b of profile 'default'",
		"Updating playbook c of profile 'other'", "Updated a (profile 'default'), b (profile 'default'), c (profile " +
			"'other')."} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	e.assertLink(filepath.Join(e.homeSkills(), "a-2"), filepath.Join(a, "skills", "a-2"))
	e.assertLink(filepath.Join(e.homeSkills(), "b-2"), filepath.Join(b, "skills", "b-2"))
	e.assertLink(filepath.Join(e.home, ".claude", "skills", "c-2"), filepath.Join(c, "skills", "c-2"))
	e.mustRun(ExitOK, "status")

	// A link that would be refused stops update --all altogether, so status does not suggest it then.
	e.skill(filepath.Join(a, "skills"), "a-9")
	e.skill(filepath.Join(b, "skills"), "b-9")
	e.skill(filepath.Join(c, "skills"), "c-9")
	e.skill(e.homeSkills(), "a-9") // a copy in the way
	code, sOut, sErr := e.run("status")
	if code != ExitFailure || !contains(sOut+sErr, "would be refused") || contains(sOut+sErr, "update --all") {
		t.Fatalf("exit %d:\n%s%s", code, sOut, sErr)
	}
	for _, path := range []string{filepath.Join(e.homeSkills(), "a-9"), filepath.Join(a, "skills", "a-9"),
		filepath.Join(b, "skills", "b-9"), filepath.Join(c, "skills", "c-9")} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}

	// Only the profiles given; a profile not enabled has nothing to update.
	e.skill(filepath.Join(a, "skills"), "a-3")
	e.skill(filepath.Join(c, "skills"), "c-3")
	e.mustRun(ExitOK, "update", "--all", "-p", "other")
	e.assertLink(filepath.Join(e.home, ".claude", "skills", "c-3"), filepath.Join(c, "skills", "c-3"))
	e.assertMissing(filepath.Join(e.homeSkills(), "a-3"))
	e.mustRun(ExitOK, "profile", "disable", "other")
	out, _ = e.mustRun(ExitOK, "update", "--all", "--profile", "other")
	if !contains(out, "Nothing to update for playbook c (profile 'other')") {
		t.Fatalf("unexpected output:\n%s", out)
	}

	// Usage, and a changed profile.
	e.mustFail(ExitUsage, []string{"--all takes no playbook"}, "update", "--all", "a")
	e.mustFail(ExitUsage, []string{"option -A takes no value"}, "update", "-A=x")
	prof := e.profile(e.home, "default")
	prof.Targets = append(prof.Targets, config.Target{Kind: "extra", Folder: "extra"})
	if err := config.SaveProfile(e.home, prof); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"profile 'default' has changed"}, "update", "--all")
	e.assertMissing(filepath.Join(e.homeSkills(), "a-3"))
}

func TestConfirmation(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.noYes = true
	pb := e.playbook("pb", "x-a", "x-b")
	link := filepath.Join(e.homeSkills(), "x-a")

	// Without a terminal: refused, unless --yes (or -y, anywhere before '--').
	e.app.Interactive = false
	e.mustFail(ExitFailure, []string{"+ ~/.agents/skills/x-a", "nothing was changed: the changes above need " +
		"confirming, and there is no terminal to ask in (the input or the output is not one); run the command again " +
		"with --yes (-y)"}, "add", "x", pb)
	e.assertMissing(link)
	if n := len(e.profile(e.home, "default").Playbooks); n != 0 {
		t.Fatalf("%d playbooks registered", n)
	}

	// With a terminal: only y or yes, in any case, goes ahead.
	e.app.Interactive = true
	for _, answer := range []string{"n\n", "\n", "", "maybe\n", "yess\n"} {
		e.app.Stdin = strings.NewReader(answer)
		_, errOut := e.mustRun(ExitFailure, "add", "x", pb)
		if !contains(errOut, "Proceed? [y/N] ") || !contains(errOut, "cancelled: nothing was changed.") {
			t.Fatalf("answer %q:\n%s", answer, errOut)
		}
		e.assertMissing(link)
	}
	e.app.Stdin = strings.NewReader(" Y \n")
	out, _ := e.mustRun(ExitOK, "add", "x", pb)
	if strings.Count(slashed(out), "+ ~/.agents/skills/") != 2 { // the changes are printed once
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.assertLink(link, filepath.Join(pb, "skills", "x-a"))

	// Nothing to change: no question, even without a terminal.
	e.app.Interactive = false
	out, errOut := e.mustRun(ExitOK, "update", "x")
	if !contains(out, "up to date") || contains(errOut, "Proceed?") {
		t.Fatalf("unexpected output:\n%s%s", out, errOut)
	}
	e.mustRun(ExitOK, "profile", "add", "other", "-a", "claude") // changes no links

	// Every command that changes links asks: update, remove, profile enable, disable, switch and remove.
	e.skill(filepath.Join(pb, "skills"), "x-c")
	e.mustFail(ExitFailure, []string{"nothing was changed"}, "update", "x")
	e.mustRun(ExitOK, "update", "x", "-y")
	e.assertLink(filepath.Join(e.homeSkills(), "x-c"), filepath.Join(pb, "skills", "x-c"))
	e.mustRun(ExitOK, "add", "x", pb, "-p", "other", "--yes")
	for _, args := range [][]string{{"remove", "x"}, {"profile", "disable", "default"}, {"profile", "enable", "other"},
		{"profile", "switch", "other"}, {"profile", "remove", "default"}} {
		e.mustFail(ExitFailure, []string{"nothing was changed"}, args...)
	}
	e.assertLink(link, filepath.Join(pb, "skills", "x-a"))
	e.mustFail(ExitFailure, []string{"the profile was not removed"}, "profile", "remove", "default")
	if e.enabled(e.home) != "default" {
		t.Fatal("the enabled profiles changed")
	}
	e.mustRun(ExitOK, "-y", "profile", "switch", "other")
	e.assertLink(filepath.Join(e.home, ".claude", "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))

	// --yes only goes with the commands that ask.
	e.mustFail(ExitUsage, []string{"'aiplam status' does not take --yes"}, "status", "--yes")
	e.mustFail(ExitUsage, []string{"'aiplam init' does not take --yes"}, "init", "-y", "-u", "-a", "claude")
}

// TestConfirmationKeys checks the question in a terminal, where a single key answers (the terminal itself is replaced:
// see term.KeyMode).
func TestConfirmationKeys(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.noYes = true
	pb := e.playbook("pb", "x-a")
	link := filepath.Join(e.homeSkills(), "x-a")
	set, restored := 0, 0
	keyMode = func(*os.File) (func(), error) {
		set++
		return func() { restored++ }, nil
	}
	defer func() { keyMode = term.KeyMode }()

	e.app.Interactive = true
	ask := func(key string, code int) string {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if _, err := w.WriteString(key); err != nil {
			t.Fatal(err)
		}
		w.Close()
		e.app.Stdin = r
		var errOut bytes.Buffer
		e.app.Stdout, e.app.Stderr = io.Discard, &errOut
		if got := e.app.Run([]string{"add", "x", pb}); got != code {
			t.Fatalf("key %q: exit %d\n%s", key, got, &errOut)
		}
		return errOut.String()
	}
	for key, echo := range map[string]string{"n": "n\n", "\r": "\n", "\n": "\n", "\x1b[A": "\n", "": "\n"} {
		if errOut := ask(key, ExitFailure); !contains(errOut, "Proceed? [y/N] "+echo) ||
			!contains(errOut, "cancelled: nothing was changed.") {
			t.Fatalf("key %q:\n%s", key, errOut)
		}
		e.assertMissing(link)
	}
	if errOut := ask("Y", ExitOK); !contains(errOut, "Proceed? [y/N] Y\n") {
		t.Fatalf("unexpected output:\n%s", errOut)
	}
	e.assertLink(link, filepath.Join(pb, "skills", "x-a"))
	if set != 6 || restored != 6 {
		t.Fatalf("terminal mode set %d times, restored %d times", set, restored)
	}
}

// TestNoProfileHintWithProblems checks that status tells how to enable a profile when none is, also when something
// else needs attention.
func TestNoProfileHintWithProblems(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.mustRun(ExitOK, "profile", "disable", "default")
	if err := os.MkdirAll(e.homeSkills(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(e.root, "gone"), filepath.Join(e.homeSkills(), "x-gone")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"need attention", "No profile is enabled: enable one with 'aiplam profile " +
		"enable <profile>'"}, "status")
}

func TestStatus(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb)
	out, _ := e.mustRun(ExitOK, "status")
	for _, want := range []string{"Managed folder: ~\n", "user managed folder (the home folder): yes",
		"git repository: none", "default: agent claude (~/.aiplam/default.yaml)", "Everything is up to date."} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// Pending changes, broken links that belong to no playbook, and template mismatches (warned, not counted).
	e.skill(filepath.Join(pb, "skills"), "x-new")
	if err := symlink(t, filepath.Join(e.root, "gone"), filepath.Join(e.home, ".claude", "skills", "stray")); err != nil {
		t.Fatal(err)
	}
	prof := e.profile(e.home, "default")
	prof.Targets = append(prof.Targets, config.Target{Kind: "extra", Folder: "extra"})
	if err := config.SaveProfile(e.home, prof); err != nil {
		t.Fatal(err)
	}
	e.enableByHand(e.home, "default")
	e.mustFail(ExitFailure, []string{"'aiplam update x' would link ~/.claude/skills/x-new",
		"broken link ~/.claude/skills/stray", "its target folders no longer match those of its agent template 'claude'",
		"2 item(s) need attention"}, "status")
	// A missing playbook folder.
	if err := os.Rename(pb, pb+".moved"); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"playbook folder '" + strings.ReplaceAll(pb, e.home, "~") + "' does not exist"},
		"status")
	// Invalid and missing profiles.
	e.writeProfile(e.home, "default", "name: other\nagent: claude\ntargets: {}\nplaybooks: []\n")
	e.mustFail(ExitFailure, []string{"name 'other' does not match"}, "status")
	e.mustFail(ExitOK, []string{"name 'other' does not match"}, "list")
	if err := os.Remove(config.ProfileFile(e.home, "default")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"the enabled profile 'default' does not exist"}, "status")
	_, errOut := e.mustRun(ExitOK, "list")
	if !contains(errOut, "the enabled profile 'default' does not exist") {
		t.Fatalf("want a warning: %s", errOut)
	}
}

func TestList(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a", "x-b")
	if err := os.WriteFile(filepath.Join(pb, "skills", "x-a", "SKILL.md"),
		[]byte("---\nname: x-a\nmetadata:\n  version: \"2.0\"\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ := e.mustRun(ExitOK, "list")
	if !contains(out, "no playbooks are registered") {
		t.Fatalf("unexpected list:\n%s", out)
	}
	e.mustRun(ExitOK, "add", "x", pb)
	e.file("home/.agents/skills/mine")                                                 // not a link: not listed
	if err := symlink(t, e.root, filepath.Join(e.homeSkills(), "other")); err != nil { // not a playbook's
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	out, _ = e.mustRun(ExitOK, "list")
	for _, want := range []string{"Profile default (agent standard)", "skills (~/.agents/skills):",
		"x-a  playbook x (unknown), skill version 2.0", "x-b  playbook x (unknown)  BROKEN LINK"} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if contains(out, "mine") || contains(out, "other") {
		t.Fatalf("unexpected entries:\n%s", out)
	}

	// From a folder given as an argument, and with --user from another managed folder.
	project := e.mkdir(filepath.Join(e.root, "project", "sub"))
	e.mustRun(ExitOK, "init", filepath.Dir(project), "-f", "skills:s")
	e.app.Cwd = e.root
	out, _ = e.mustRun(ExitOK, "list", project)
	if !contains(out, "Managed folder: "+filepath.Dir(project)) || !contains(out, "nothing is linked") &&
		!contains(out, "no playbooks are registered") {
		t.Fatalf("unexpected list:\n%s", out)
	}
	e.app.Cwd = project
	out, _ = e.mustRun(ExitOK, "list", "--user")
	if !contains(out, "Managed folder: ~\n") {
		t.Fatalf("unexpected list:\n%s", out)
	}
	e.mustFail(ExitUsage, []string{"give either a folder or --user"}, "list", project, "--user")
	e.mustFail(ExitFailure, []string{"folder 'nope' does not exist"}, "status", "nope")
	e.mustRun(ExitOK, "profile", "disable", "default", "-u")
	out, _ = e.mustRun(ExitOK, "list", "-u")
	if !contains(out, "No profile is enabled") {
		t.Fatalf("unexpected list:\n%s", out)
	}
}

func TestManagedFolderDiscovery(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.home, "w", "project"))
	deep := e.mkdir(filepath.Join(project, "a", "b"))
	outside := e.mkdir(filepath.Join(e.root, "outside", "x"))
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.mustRun(ExitOK, "init", project, "-a", "claude")

	e.app.Cwd = deep
	out, _ := e.mustRun(ExitOK, "status")
	if !contains(out, "Managed folder: ~/w/project\n") {
		t.Fatalf("unexpected status:\n%s", out)
	}
	// Outside home, with nothing managed up to the root: the home folder.
	e.app.Cwd = outside
	out, _ = e.mustRun(ExitOK, "status")
	if !contains(out, "Managed folder: ~\n") {
		t.Fatalf("unexpected status:\n%s", out)
	}
	// A managed folder above the home folder is never used from inside it.
	e.mustRun(ExitOK, "init", e.root, "-a", "claude")
	e.app.Cwd = filepath.Join(e.home, "w")
	out, _ = e.mustRun(ExitOK, "status")
	if !contains(out, "Managed folder: ~\n") {
		t.Fatalf("unexpected status:\n%s", out)
	}
	e.app.Cwd = outside
	out, _ = e.mustRun(ExitOK, "status")
	if !contains(out, "Managed folder: "+e.root+"\n") {
		t.Fatalf("unexpected status:\n%s", out)
	}
	// A git repository whose root is above the managed folder.
	e.mkdir(filepath.Join(e.home, "w", ".git"))
	e.app.Cwd = deep
	out, _ = e.mustRun(ExitOK, "status")
	if !contains(out, "git repository: yes, with its root at ~/w") {
		t.Fatalf("unexpected status:\n%s", out)
	}
}

func TestProfileCommands(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a", "y-b")
	e.mustRun(ExitOK, "add", "x", pb)

	e.mustFail(ExitUsage, []string{"profile add needs one profile name"}, "profile", "add")
	e.mustFail(ExitUsage, []string{"profile add needs the target folders"}, "profile", "add", "p")
	e.mustFail(ExitUsage, []string{"only 'profile add' takes --agent and --folder"}, "profile", "enable", "x", "-a",
		"claude")
	e.mustFail(ExitUsage, []string{"unknown profile subcommand: agent"}, "profile", "agent", "default", "claude")
	out, _ := e.mustRun(ExitOK, "profile", "add", "work", "-a", "devin")
	if !contains(out, "skills: .config/devin/skills") || !contains(out, "not enabled") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.mustFail(ExitFailure, []string{"profile 'work' already exists"}, "profile", "add", "work", "-a", "devin")
	e.mustRun(ExitOK, "add", "y", pb, "-p", "work")
	out, _ = e.mustRun(ExitOK, "profile", "list")
	if !contains(out, "* default") || !contains(out, "  work                 devin") {
		t.Fatalf("unexpected list:\n%s", out)
	}
	e.mustRun(ExitOK, "profile", "enable", "work")
	e.assertLink(filepath.Join(e.home, ".config", "devin", "skills", "y-b"), filepath.Join(pb, "skills", "y-b"))
	out, _ = e.mustRun(ExitOK, "profile", "switch", "default,work")
	if !contains(out, "unchanged") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.mustFail(ExitFailure, []string{"not enabled: 'nope'"}, "profile", "disable", "nope")
	e.mustFail(ExitFailure, []string{"profile 'nope' does not exist"}, "profile", "enable", "nope")

	// Removing an enabled profile removes its links first, and the folders left empty, up to the home folder.
	out, _ = e.mustRun(ExitOK, "profile", "remove", "work")
	if !contains(out, "Removed profile 'work' and its 1 playbook registration(s)") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.mustRun(ExitOK, "profile", "add", "empty", "-a", "standard")
	if out, _ := e.mustRun(ExitOK, "profile", "remove", "empty"); !contains(out,
		"Removed profile 'empty' (it registered no playbooks).") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.assertMissing(filepath.Join(e.home, ".config"))
	if e.enabled(e.home) != "default" || config.ProfileExists(e.home, "work") {
		t.Fatal("the profile was not removed")
	}
	e.mustRun(ExitOK, "profile", "disable", "default")
	e.assertMissing(filepath.Join(e.home, ".agents"))
	out, _ = e.mustRun(ExitOK, "profile", "list")
	if !contains(out, "No profile is enabled") {
		t.Fatalf("unexpected list:\n%s", out)
	}
}

func TestUserDuplicates(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.home, "project"))
	pb, clone := e.playbook("pb", "my-x"), e.playbook("clone/pb", "my-x", "my-y")
	other := e.playbook("other", "my-x") // another playbook, with an artifact of the same name
	e.app.Cwd = project
	e.mustRun(ExitOK, "init", ".", "-a", "claude")

	// The home folder not managed: nothing to check.
	e.mustRun(ExitOK, "add", "my", clone)
	e.mustRun(ExitOK, "remove", "my")

	// The home folder managed, with no enabled profile, or with nothing of the same name: nothing to check.
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	e.mustRun(ExitOK, "profile", "disable", "default", "-u")
	e.mustRun(ExitOK, "add", "my", clone)
	e.mustRun(ExitOK, "remove", "my")
	e.mustRun(ExitOK, "profile", "enable", "default", "-u")
	e.mustRun(ExitOK, "add", "my", clone)
	e.mustRun(ExitOK, "remove", "my")

	// The home folder links my-x: another clone of the playbook, or another playbook with an artifact of the same name,
	// cannot link it in the project too.
	e.mustRun(ExitOK, "add", "my", pb, "-u")
	userLink := filepath.Join(e.home, ".claude", "skills", "my-x")
	for _, folder := range []string{clone, other} {
		e.mustFail(ExitFailure, []string{"'~/project/.claude/skills/my-x' would duplicate '~/.claude/skills/my-x', " +
			"linked by playbook my (profile 'default') of the user managed folder: agents would read it twice",
			"playbook 'my' was not added"}, "add", "my", folder)
		e.assertMissing(filepath.Join(project, ".claude", "skills", "my-y"))
		if n := len(e.profile(project, "default").Playbooks); n != 0 {
			t.Fatalf("%d playbooks registered", n)
		}
	}
	// A format that leaves it out is fine.
	e.mustRun(ExitOK, "add", "my", clone, "-f", "skills:skills:my-y")
	e.mustRun(ExitOK, "remove", "my")

	// Folders that agents do not read together are not compared: Codex (.agents/skills) and Claude Code.
	e.mustRun(ExitOK, "profile", "add", "codex", "-a", "codex")
	e.mustRun(ExitOK, "profile", "switch", "codex")
	e.mustRun(ExitOK, "add", "my", clone)
	e.assertLink(filepath.Join(project, ".agents", "skills", "my-x"), filepath.Join(clone, "skills", "my-x"))
	e.mustRun(ExitOK, "status")

	// Counterparts of other agents: .github/skills in projects and ~/.copilot/skills for Copilot.
	e.mustRun(ExitOK, "profile", "add", "copilot", "-a", "copilot", "-u")
	e.mustRun(ExitOK, "add", "cp", e.playbook("cp", "cp-x"), "-u", "-p", "copilot")
	e.mustRun(ExitOK, "profile", "enable", "copilot", "-u")
	e.mustRun(ExitOK, "profile", "add", "copilot", "-a", "copilot")
	e.mustRun(ExitOK, "profile", "switch", "copilot")
	e.mustFail(ExitFailure, []string{"'~/project/.github/skills/cp-x' would duplicate '~/.copilot/skills/cp-x'"},
		"add", "cp", e.playbook("cp2/cp", "cp-x"))

	// The project first, then the home folder: update and profile enable or switch warn, and go ahead; status reports
	// it.
	e.mustRun(ExitOK, "profile", "switch", "codex")
	e.mustRun(ExitOK, "add", "late", e.playbook("late1/late", "late-x"))
	e.mustRun(ExitOK, "profile", "switch", "default", "-u")
	e.mustRun(ExitOK, "profile", "add", "lateclaude", "-a", "codex", "-u")
	e.mustRun(ExitOK, "add", "late", e.playbook("late2/late", "late-x", "late-y"), "-u", "-p", "lateclaude")
	e.mustRun(ExitOK, "profile", "enable", "lateclaude", "-u")
	e.mustFail(ExitFailure, []string{"'~/project/.agents/skills/late-x' would duplicate '~/.agents/skills/late-x'"},
		"status")
	e.skill(filepath.Join(e.root, "late1", "late", "skills"), "late-y")
	e.mustFail(ExitOK, []string{"'~/project/.agents/skills/late-y' would duplicate '~/.agents/skills/late-y'",
		"Updated late"}, "update", "late")
	e.mustRun(ExitOK, "profile", "switch", "default")
	e.mustFail(ExitOK, []string{"would duplicate '~/.agents/skills/late-x'"}, "profile", "switch", "codex")
	e.mustRun(ExitOK, "profile", "disable", "codex")
	e.mustFail(ExitOK, []string{"would duplicate '~/.agents/skills/late-x'"}, "profile", "enable", "codex")
	e.assertLink(userLink, filepath.Join(pb, "skills", "my-x"))

	// The user managed folder itself is not checked against itself; an unreadable configuration only warns.
	e.mustRun(ExitOK, "status", "-u")
	e.mustRun(ExitOK, "profile", "switch", "default")
	if err := os.WriteFile(config.EnabledFile(e.home), []byte("not: [valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitOK, []string{"the configuration of the user managed folder cannot be read"}, "add", "my", clone)
}

// TestUserDuplicatesThroughLinks checks that a user-level folder is recognized however the user managed folder's
// profile reaches it: here through a folder link, as with dotfiles kept elsewhere.
// TestUnfollowableLink checks that a link of a playbook that cannot be followed, although its artifact is there (here,
// a link to a file written with a final '/'), is reported by status and made again by update.
func TestUnfollowableLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a final separator after a file is read differently on Windows")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	source := e.file("pb/subagents/x-s.md")
	e.mustRun(ExitOK, "add", "x", filepath.Join(e.root, "pb"))
	link := filepath.Join(e.home, ".claude", "agents", "x-s.md")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source+"/", link); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"'aiplam update x' would remove ~/.claude/agents/x-s.md (broken link: it cannot " +
		"be followed as it is written)", "'aiplam update x' would link ~/.claude/agents/x-s.md"}, "status")
	e.mustRun(ExitOK, "update", "x")
	if _, err := os.Stat(link); err != nil {
		t.Fatalf("not made again: %v", err)
	}
	e.mustRun(ExitOK, "status")
}

func TestUserDuplicatesThroughLinks(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.home, "project"))
	dots := e.mkdir(filepath.Join(e.home, "dots", "skills"))
	e.mkdir(filepath.Join(e.home, ".claude"))
	if err := fsutil.CreateLink(filepath.Join(e.home, ".claude", "skills"), dots); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", "-u", "-f", "skills:dots/skills")
	e.mustRun(ExitOK, "add", "my", e.playbook("pb", "my-x"), "-u")
	e.app.Cwd = project
	e.mustRun(ExitOK, "init", ".", "-a", "claude")
	e.mustFail(ExitFailure, []string{"'~/project/.claude/skills/my-x' would duplicate '~/dots/skills/my-x'",
		"playbook 'my' was not added"}, "add", "my", e.playbook("clone/pb", "my-x"))
}

func TestCounterparts(t *testing.T) {
	e := newEnv(t)
	e.app.AppData = filepath.Join(e.root, "appdata")
	for _, c := range []struct {
		goos, folder string
		want         []string
	}{
		{"linux", ".claude/skills", []string{".claude/skills"}},
		{"linux", ".agents/skills", []string{".agents/skills"}},
		{"linux", ".github/skills", []string{".github/skills", ".copilot/skills"}},
		{"linux", "./.opencode/agents", []string{".opencode/agents", ".config/opencode/agents"}},
		{"linux", ".devin/skills", []string{".devin/skills", ".config/devin/skills"}},
		{"windows", ".devin/skills", []string{".devin/skills", "%APPDATA%/devin/skills"}},
		{"linux", "custom/skills", []string{"custom/skills"}},
	} {
		e.app.GOOS = c.goos
		var want []string
		for _, f := range c.want {
			if rest, ok := strings.CutPrefix(f, "%APPDATA%/"); ok {
				want = append(want, filepath.Join(e.app.AppData, filepath.FromSlash(rest)))
			} else {
				want = append(want, filepath.Join(e.home, filepath.FromSlash(f)))
			}
		}
		if got := e.app.counterparts(c.folder); !slices.Equal(got, want) {
			t.Errorf("%s %s: %v, want %v", c.goos, c.folder, got, want)
		}
	}
}

func TestAppData(t *testing.T) {
	e := newEnv(t)
	e.app.GOOS = "windows"
	appData := e.mkdir(filepath.Join(e.root, "appdata"))
	e.mustRun(ExitOK, "init", "-u", "-a", "devin")
	if f, _ := e.profile(e.home, "default").Targets.Folder("skills"); f != "%APPDATA%/devin/skills" {
		t.Fatalf("skills target: %s", f)
	}
	pb := e.playbook("pb", "x-a")
	e.mustFail(ExitFailure, []string{"needs the APPDATA environment variable"}, "add", "x", pb)
	e.app.AppData = appData
	e.mustRun(ExitOK, "add", "x", pb)
	e.assertLink(filepath.Join(appData, "devin", "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "remove", "x")
	e.assertMissing(filepath.Join(appData, "devin"))
	if !fsutil.IsDir(appData) {
		t.Fatal("%APPDATA% itself must never be removed")
	}
	// Only in the user managed folder.
	project := e.mkdir(filepath.Join(e.home, "project"))
	e.mustFail(ExitUsage, []string{"can only be used in the user managed folder"}, "init", project, "-f",
		"skills:%APPDATA%/x")

	// %APPDATA% holding the managed folder: a target folder under it cannot be the managed folder, nor lie in .aiplam.
	e.app.AppData = e.root
	for folder, msg := range map[string]string{
		"%APPDATA%/home":           "is the managed folder",
		"%APPDATA%/home/.aiplam/x": "lies inside .aiplam",
	} {
		e.writeProfile(e.home, "default", "name: default\nagent: custom\ntargets:\n  skills: '"+folder+"'\n")
		e.mustFail(ExitFailure, []string{msg}, "profile", "enable", "default")
		e.enableByHand(e.home, "default")
		e.mustFail(ExitFailure, []string{msg}, "status")
	}
}

// TestUnignoredLinksThroughFolderLink checks that links in a target folder reached through a link to a folder are
// checked with git where they are (git refuses to check a path through a link), and that the lines name that place.
func TestUnignoredLinksThroughFolderLink(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.git(project, "init", "-q")
	e.mkdir(filepath.Join(project, "real-claude"))
	if err := symlink(t, "real-claude", filepath.Join(project, ".claude")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", project, "-f", "skills:.claude/skills")
	e.app.Cwd = project
	_, errOut := e.mustRun(ExitOK, "add", "x", e.playbook("pb", "x-a"))
	line := "/real-claude/skills/x-*"
	if !contains(errOut, "\n  "+line) {
		t.Fatalf("unexpected warning:\n%s", errOut)
	}
	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check := exec.Command("git", "-C", project, "check-ignore", "-q", filepath.Join("real-claude", "skills", "x-a"))
	if err := check.Run(); err != nil {
		t.Fatalf("the suggested line does not make git ignore the link: %v", err)
	}
	if _, errOut := e.mustRun(ExitOK, "status"); contains(errOut, "cannot check") || contains(errOut, "not ignored") {
		t.Fatalf("status still warns:\n%s", errOut)
	}
}

// TestUnignoredLinksOutsideManagedFolder checks that links outside the managed folder, but inside its git repository
// (under %APPDATA%, when the repository holds it), are reported, with lines for the repository's .gitignore.
func TestUnignoredLinksOutsideManagedFolder(t *testing.T) {
	needFileLinks(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e := newEnv(t)
	e.app.GOOS = "windows"
	e.git(e.root, "init", "-q")
	e.app.AppData = e.mkdir(filepath.Join(e.root, "appdata"))
	e.mustRun(ExitOK, "init", "-u", "-f", "skills:.agents/skills,rules:%APPDATA%/tool/rules")
	pb := e.playbook("pb", "x-a")
	e.file("pb/rules/x-r.md")
	_, errOut := e.mustRun(ExitOK, "add", "x", pb)
	want := "these lines to '~/.gitignore':\n  /.agents/skills/x-*\nand these lines to '" +
		filepath.Join(e.root, ".gitignore") + "' (aiplam never changes them):\n  /appdata/tool/rules/x-*"
	if !contains(errOut, want) {
		t.Fatalf("unexpected warning, want:\n%s\ngot:\n%s", want, errOut)
	}
}

func TestArtifactsStayInsidePlaybook(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("p", "x-a")
	other := e.playbook("other", "x-b")
	// A subfolder that leads outside the playbook through a link is refused; an artifact that does is not linked.
	if err := symlink(t, filepath.Join(other, "skills"), filepath.Join(pb, "linked")); err != nil {
		t.Skipf("cannot create symbolic links: %v", err)
	}
	e.mustFail(ExitFailure, []string{"outside the playbook folder"}, "add", "x", pb, "-f", "skills:linked")
	if err := symlink(t, filepath.Join(other, "skills", "x-b"), filepath.Join(pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "add", "x", pb)
	e.assertLink(filepath.Join(e.homeSkills(), "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.assertMissing(filepath.Join(e.homeSkills(), "x-b"))
}

func TestPlaybookBehindSymlink(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("p", "x-a")
	e.mustRun(ExitOK, "add", "x", pb)
	// Move the playbook and leave a link at its old path: its links still lead to its skills.
	moved := filepath.Join(e.root, "moved")
	if err := os.Rename(pb, moved); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, moved, pb); err != nil {
		t.Skipf("cannot create symbolic links: %v", err)
	}
	out, _ := e.mustRun(ExitOK, "update", "x")
	if !contains(out, "up to date") {
		t.Fatalf("unexpected output: %s", out)
	}
	e.mustRun(ExitOK, "status")
	e.app.Cwd = moved // the real folder selects the playbook registered through the link
	e.mustRun(ExitOK, "update")
	e.mustRun(ExitOK, "remove", "x")
	e.assertMissing(filepath.Join(e.homeSkills(), "x-a"))
}

// TestUnreadablePlaybookFolder checks that a playbook's links are neither left behind nor called unrelated when its
// folder cannot be read for now: their targets cannot be resolved, so whose they are cannot be told.
func TestUnreadablePlaybookFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot search")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-u")
	link := filepath.Join(e.homeSkills(), "x-a")
	if err := os.Chmod(pb, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(pb, 0o755) })
	e.mustFail(ExitFailure, []string{"may be a link of playbook x"}, "status", "-u")
	e.mustFail(ExitFailure, []string{"cannot tell whether", "is a link of playbook x"}, "profile", "disable", "default",
		"-u")
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("the link was removed: %v", err)
	}
	if got := e.enabled(e.home); got != "default" {
		t.Fatalf("enabled profiles: %q", got)
	}
}

// TestUnreadableMovedPlaybookFolder checks the same as TestUnreadablePlaybookFolder for a playbook moved after its
// links were made, its former folder now a link to the new one: its links still lead through the former one.
func TestUnreadableMovedPlaybookFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot search")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-u")
	moved := filepath.Join(e.root, "moved")
	if err := os.Rename(pb, moved); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, moved, pb); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(moved, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(moved, 0o755) })
	e.mustFail(ExitFailure, []string{"cannot tell whether", "is a link of playbook x"}, "profile", "disable", "default",
		"-u")
	if _, err := os.Lstat(filepath.Join(e.homeSkills(), "x-a")); err != nil {
		t.Fatalf("the link was removed: %v", err)
	}
}

// TestNewTargetFoldersCheckedOnDisk checks that a profile is not created with a target folder that, once links are
// resolved, leads where target folders must not: later commands would refuse it.
func TestNewTargetFoldersCheckedOnDisk(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	if err := symlink(t, config.DirName, filepath.Join(project, "target")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"lies inside " + config.DirName}, "init", project, "-f", "skills:target")
	e.assertMissing(config.ConfigFile(project))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	e.app.Cwd = project
	e.mustFail(ExitFailure, []string{"lies inside " + config.DirName}, "profile", "add", "other", "-f",
		"skills:target")
	if config.ProfileExists(project, "other") {
		t.Fatal("the profile was created")
	}
}

// TestLinkMadeRedirectsAnotherTarget checks that a link made by a command cannot lead a later link of the same command
// outside the managed folder: here, the rules target folder is a link into the skills one, where a skill's link (to
// a folder of the playbook) is made first. In one profile, such target folders are refused when the profile is made,
// as one lies inside the other once links are resolved; in two profiles enabled together (which can share target
// folders), the links made are checked again.
func TestLinkMadeRedirectsAnotherTarget(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	if err := symlink(t, filepath.Join("a", "x-dir", "sub"), filepath.Join(project, "b")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"target folders 'a' (skills) and 'b' (rules) are the same folder, or one is " +
		"inside the other, once links are resolved"}, "init", project, "-f", "skills:a,rules:b")
	if config.ProfileExists(project, "default") {
		t.Fatal("the profile was created")
	}

	e.mustRun(ExitOK, "init", project, "-f", "skills:a", "-p", "one")
	e.app.Cwd = project
	e.mustRun(ExitOK, "profile", "add", "two", "-f", "rules:b")
	e.mustRun(ExitOK, "profile", "disable", "one")
	pb := e.playbook("pb", "x-dir")
	e.mkdir(filepath.Join(pb, "skills", "x-dir", "sub"))
	e.file("pb/rules/y-r.md")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "one")
	e.mustRun(ExitOK, "add", "y", pb, "-p", "two")
	e.mustFail(ExitFailure, []string{"now leads outside", "undone"}, "profile", "enable", "one,two")
	e.assertMissing(filepath.Join(pb, "skills", "x-dir", "sub", "y-r.md"))
	e.assertMissing(filepath.Join(project, "a", "x-dir"))
}

// TestLinkMadeRedirectsLaterSource checks that a link made by a command cannot lead a later artifact of the same
// command outside its playbook folder: here, the managed folder lies inside the playbook folder, and an artifact is a
// link through the place where an earlier artifact's link is made.
func TestLinkMadeRedirectsLaterSource(t *testing.T) {
	e := newEnv(t)
	pb := e.mkdir(filepath.Join(e.root, "pb"))
	managed := e.mkdir(filepath.Join(pb, "m"))
	outside := e.file("outside.md")
	e.mkdir(filepath.Join(pb, "skills", "x-a"))
	if err := symlink(t, outside, filepath.Join(pb, "skills", "x-a", "inner")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "m", ".agents", "skills", "x-a", "inner"),
		filepath.Join(pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", managed, "-a", "standard")
	e.app.Cwd = managed
	e.mustFail(ExitFailure, []string{"now leads outside", "undone"}, "add", "x", pb)
	e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-a"))
	e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-b"))
}

// TestLinkMadeRedirectsEarlierSource checks the same as TestLinkMadeRedirectsLaterSource when it is a later link that
// leads an earlier one's source outside the playbook folder, or into a loop of links (once made, the link is on its
// own source's way).
func TestLinkMadeRedirectsEarlierSource(t *testing.T) {
	for _, c := range []struct{ name, through string }{
		{"outside", filepath.Join("..", "m", ".agents", "skills", "x-b", "inner")},
		{"loop", filepath.Join("..", "m", ".agents", "skills", "x-a")},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			pb := e.mkdir(filepath.Join(e.root, "pb"))
			managed := e.mkdir(filepath.Join(pb, "m"))
			e.mkdir(filepath.Join(pb, "skills", "x-b"))
			if err := symlink(t, e.file("outside.md"), filepath.Join(pb, "skills", "x-b", "inner")); err != nil {
				t.Fatal(err)
			}
			if err := symlink(t, c.through, filepath.Join(pb, "skills", "x-a")); err != nil {
				t.Fatal(err)
			}
			e.mustRun(ExitOK, "init", managed, "-a", "standard")
			e.app.Cwd = managed
			e.mustFail(ExitFailure, []string{"undone"}, "add", "x", pb)
			e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-a"))
			e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-b"))
		})
	}
}

// TestLinkMadeRedirectsKeptSource checks the same as TestLinkMadeRedirectsEarlierSource for a link that the command
// keeps: made by an earlier command, to an artifact that a link made now leads outside the playbook folder.
func TestLinkMadeRedirectsKeptSource(t *testing.T) {
	e := newEnv(t)
	pb := e.mkdir(filepath.Join(e.root, "pb"))
	managed := e.mkdir(filepath.Join(pb, "m"))
	if err := symlink(t, filepath.Join("..", "m", ".agents", "skills", "x-b", "inner"),
		filepath.Join(e.mkdir(filepath.Join(pb, "skills")), "x-a")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", managed, "-a", "standard")
	e.app.Cwd = managed
	e.mustRun(ExitOK, "add", "x", pb)
	kept := filepath.Join(managed, ".agents", "skills", "x-a")
	e.mkdir(filepath.Join(pb, "skills", "x-b"))
	if err := symlink(t, e.file("outside.md"), filepath.Join(pb, "skills", "x-b", "inner")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"now leads outside", "undone"}, "update", "x")
	e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-b"))
	if _, err := os.Lstat(kept); err != nil {
		t.Fatalf("the kept link is gone: %v", err)
	}
}

// TestUnreadableMovedPlaybookFolderPlainLink checks the same as TestUnreadableMovedPlaybookFolder for a link whose
// target holds no '..' (as one made by hand, or for a playbook that was inside its target folder).
func TestUnreadableMovedPlaybookFolderPlainLink(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot search")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-u")
	link := filepath.Join(e.homeSkills(), "x-a")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(pb, "skills", "x-a"), link); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "status", "-u")
	moved := filepath.Join(e.root, "moved")
	if err := os.Rename(pb, moved); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, moved, pb); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(moved, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(moved, 0o755) })
	e.mustFail(ExitFailure, []string{"cannot tell whether", "is a link of playbook x"}, "profile", "disable", "default",
		"-u")
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("the link was removed: %v", err)
	}
}

// TestProfileLinkIntoNestedManagedFolder checks that a profile file cannot be a link to another managed folder's
// profile: that folder's commands use it as theirs.
func TestProfileLinkIntoNestedManagedFolder(t *testing.T) {
	e := newEnv(t)
	parent := e.mkdir(filepath.Join(e.root, "parent"))
	nested := e.mkdir(filepath.Join(parent, "nested"))
	e.mustRun(ExitOK, "init", parent, "-a", "standard")
	e.mustRun(ExitOK, "init", nested, "-a", "standard")
	file := config.ProfileFile(parent, "default")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "nested", config.DirName, "default.yaml"), file); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config.ProfileFile(nested, "default"))
	if err != nil {
		t.Fatal(err)
	}
	e.app.Cwd = parent
	e.mustFail(ExitFailure, []string{"holds the configuration of another managed folder"}, "add", "x",
		e.playbook("pb", "x-a"))
	if after, err := os.ReadFile(config.ProfileFile(nested, "default")); err != nil || string(after) != string(before) {
		t.Fatalf("the nested managed folder's profile changed: %v", err)
	}
}

// TestProfileLinkThroughNestedProfile checks the same as TestProfileLinkIntoNestedManagedFolder when the nested
// managed folder's profile is itself a link: the link goes through it.
func TestProfileLinkThroughNestedProfile(t *testing.T) {
	e := newEnv(t)
	parent := e.mkdir(filepath.Join(e.root, "parent"))
	nested := e.mkdir(filepath.Join(parent, "nested"))
	e.mustRun(ExitOK, "init", parent, "-a", "standard")
	e.mustRun(ExitOK, "init", nested, "-a", "standard")
	nestedFile := config.ProfileFile(nested, "default")
	backing := filepath.Join(e.mkdir(filepath.Join(nested, "shared")), "default.yaml")
	if err := os.Rename(nestedFile, backing); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "shared", "default.yaml"), nestedFile); err != nil {
		t.Fatal(err)
	}
	file := config.ProfileFile(parent, "default")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "nested", config.DirName, "default.yaml"), file); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(backing)
	if err != nil {
		t.Fatal(err)
	}
	e.app.Cwd = parent
	e.mustFail(ExitFailure, []string{"holds the configuration of another managed folder"}, "add", "x",
		e.playbook("pb", "x-a"))
	if after, err := os.ReadFile(backing); err != nil || string(after) != string(before) {
		t.Fatalf("the nested managed folder's profile changed: %v", err)
	}
}

// TestProfileLinkIntoLinkedConfigurationFolder checks the same as TestProfileLinkIntoNestedManagedFolder when the
// nested managed folder's .aiplam folder is itself a link to a folder of another name, and when the parent's link
// reaches the nested profile with a '..' after a link to a folder (which the system applies to where that link leads).
func TestProfileLinkIntoLinkedConfigurationFolder(t *testing.T) {
	e := newEnv(t)
	parent := e.mkdir(filepath.Join(e.root, "parent"))
	nested := e.mkdir(filepath.Join(parent, "nested"))
	e.mustRun(ExitOK, "init", parent, "-a", "standard")
	e.mustRun(ExitOK, "init", nested, "-a", "standard")
	if err := os.Rename(config.Dir(nested), filepath.Join(nested, "cfg")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, "cfg", config.Dir(nested)); err != nil {
		t.Fatal(err)
	}
	backing := filepath.Join(nested, "cfg", "default.yaml")
	before, err := os.ReadFile(backing)
	if err != nil {
		t.Fatal(err)
	}
	file := config.ProfileFile(parent, "default")
	e.app.Cwd = parent
	pb := e.playbook("pb", "x-a")
	for _, target := range []string{
		filepath.Join("..", "nested", config.DirName, "default.yaml"),
		"../via/../default.yaml", // via leads into nested/.aiplam/deeper: '..' leads back to it
	} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, target, file); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(target, "via") {
			if runtime.GOOS == "windows" {
				continue // Windows applies '..' as text: the link leads to parent/default.yaml, which does not exist
			}
			e.mkdir(filepath.Join(nested, "cfg", "deeper"))
			if err := symlink(t, filepath.Join("nested", config.DirName, "deeper"), filepath.Join(parent, "via")); err != nil {
				t.Fatal(err)
			}
		}
		e.mustFail(ExitFailure, []string{"holds the configuration of another managed folder"}, "add", "x", pb)
		if after, err := os.ReadFile(backing); err != nil || string(after) != string(before) {
			t.Fatalf("link %s: the nested managed folder's profile changed: %v", target, err)
		}
	}
}

// TestListReportsUnreadableTargets checks that list reports a target folder it cannot read, instead of showing
// nothing linked.
func TestListReportsUnreadableTargets(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot read")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-u")
	unreadable := func(dir string, mode os.FileMode, msgs ...string) {
		t.Helper()
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o755)
		e.mustFail(ExitFailure, append(msgs, "links that cannot be checked are not listed"), "list", "-u")
		if _, out, _ := e.run("list", "-u"); contains(out, "nothing is linked") {
			t.Fatalf("list says nothing is linked:\n%s", out)
		}
	}
	unreadable(e.homeSkills(), 0, "cannot read target folder '~/.agents/skills'")
	unreadable(pb, 0o644) // the playbook folder: its links cannot be checked
}

// TestListLeavesUnrelatedLinks checks that list says nothing of a link it cannot check when that link cannot be any
// playbook's (status reports it), nor that some links cannot be checked.
func TestListLeavesUnrelatedLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reads link targets as text: they always resolve")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	loop := filepath.Join(e.mkdir(e.homeSkills()), "loop")
	if err := symlink(t, "loop", loop); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, loop+"/../y", filepath.Join(e.homeSkills(), "notes")); err != nil {
		t.Fatal(err)
	}
	out, errOut := e.mustRun(ExitOK, "list", "-u")
	if contains(out+errOut, "cannot be checked") || contains(errOut, "WARNING") {
		t.Fatalf("unexpected output:\n%s%s", out, errOut)
	}
}

// TestNewTargetFoldersBelowFiles checks that a profile is not created with a target folder below a file.
func TestNewTargetFoldersBelowFiles(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.file("project/t")
	e.mustFail(ExitFailure, []string{"'" + filepath.Join(project, "t") + "' exists and is not a folder"}, "init",
		project, "-f", "skills:t/skills")
	e.assertMissing(config.ConfigFile(project))
}

// TestRemoveBrokenProfileInAnotherCase checks that removing a profile whose file is a broken link, named in another
// case on a disk that ignores case, disables it too.
func TestRemoveBrokenProfileInAnotherCase(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "Work")
	if !config.ProfileExists(e.home, "work") {
		t.Skip("the file system distinguishes case")
	}
	file := config.ProfileFile(e.home, "Work")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(e.root, "gone.yaml"), file); err != nil {
		t.Fatal(err)
	}
	e.run("profile", "remove", "work", "-u")
	if got := e.enabled(e.home); got != "" {
		t.Fatalf("still enabled: %q", got)
	}
}

func TestProfileNameCase(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "work")
	// Never a second profile whose name differs only in case, even where the disk tells them apart.
	e.mustFail(ExitFailure, []string{"already exists"}, "profile", "add", "Work", "-a", "standard", "-u")
	if !config.ProfileExists(e.home, "Work") {
		t.Skip("the file system distinguishes case: Work and work are different profiles")
	}
	pb := e.playbook("p", "x-a")
	out, _ := e.mustRun(ExitOK, "add", "x", pb, "-p", "Work")
	if contains(out, "not enabled") {
		t.Fatalf("Work is the enabled profile work: %s", out)
	}
	e.assertLink(filepath.Join(e.homeSkills(), "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "status")
}

func TestFailedAddIsUndone(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot write to")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("p", "x-a")
	e.file("p/subagents/x-r.md")
	locked := e.mkdir(filepath.Join(e.home, ".claude", "agents"))
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	e.mustFail(ExitFailure, []string{"undone", "not registered"}, "add", "x", pb)
	e.assertMissing(filepath.Join(e.home, ".claude", "skills", "x-a"))
	if n := len(e.profile(e.home, "default").Playbooks); n != 0 {
		t.Fatalf("%d playbooks registered", n)
	}
}

// TestRestoreProfilesReportsFailures checks that profiles that cannot be put back, after a failed change, are
// reported instead of the change being said undone.
func TestRestoreProfilesReportsFailures(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "a,b")
	e.app.Managed = e.home
	a, b := e.profile(e.home, "a"), e.profile(e.home, "b")
	if got := e.app.restoreProfiles([]*config.Profile{a, b}, "nothing changed"); got != "nothing changed" {
		t.Errorf("all put back: %q", got)
	}
	// A folder where the temporary file of b's save must go makes saving b fail.
	e.mkdir(filepath.Join(fmt.Sprintf("%s.%d.tmp", config.ProfileFile(e.home, "b"), os.Getpid()), "x"))
	got := e.app.restoreProfiles([]*config.Profile{a, b}, "nothing changed")
	if !strings.Contains(got, "putting back profile 'b'") || !strings.Contains(got, "so it keeps the change") ||
		!strings.Contains(got, "see it with 'aiplam profile show b") ||
		strings.Contains(got, "'a'") || strings.Contains(got, "nothing changed") {
		t.Errorf("b not put back: %q", got)
	}
	e.mkdir(filepath.Join(fmt.Sprintf("%s.%d.tmp", config.ProfileFile(e.home, "a"), os.Getpid()), "x"))
	if got := e.app.restoreProfiles([]*config.Profile{a, b}, "nothing changed"); !strings.Contains(got,
		"putting back profiles 'a'") || !strings.Contains(got, "so they keep the change") {
		t.Errorf("a and b not put back: %q", got)
	}
}

// TestUndoReportsEverything checks that, when undoing the link changes fails too, the message still says what
// happened to the profiles, and how to see what is left (once).
func TestUndoReportsEverything(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot read")
	}
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.app.Managed = e.home
	locked := e.mkdir(filepath.Join(e.root, "locked"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	plan := playbook.Plan{Actions: []playbook.Action{{Kind: playbook.Create, Link: filepath.Join(locked, "x")}}}
	for _, state := range []string{"the playbook was not registered",
		"putting back profile 'b' (failed), so it keeps the change: " + e.app.leftAdvice()} {
		err := e.app.undo(plan, errors.New("saving failed"), state)
		msg := err.Error()
		if !strings.Contains(msg, "undoing the link changes also failed") || !strings.Contains(msg, state) ||
			strings.Count(msg, e.app.leftAdvice()) != 1 {
			t.Errorf("undo: %s", msg)
		}
	}
}

// TestConfigurationFileLinks checks configuration files that are links, as dotfiles managers (GNU Stow, dotbot, rcm...)
// make them: saved through the link, which stays, when what it leads to is inside the managed folder; refused, before
// changing any link, when it leads outside it. A broken one is never taken for a missing file.
func TestConfigurationFileLinks(t *testing.T) {
	e := newEnv(t)
	isLink := func(path string) bool {
		info, err := os.Lstat(path)
		return err == nil && info.Mode()&os.ModeSymlink != 0
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// moveAndLink moves file to target and puts a link to it (with a relative target, as dotfiles managers make them)
	// in its place.
	moveAndLink := func(file, target string) {
		t.Helper()
		e.mkdir(filepath.Dir(target))
		if err := os.Rename(file, target); err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(filepath.Dir(file), target)
		if err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, rel, file); err != nil {
			t.Fatal(err)
		}
	}

	// A broken link where a profile's file goes: init takes it for an existing profile.
	project := e.mkdir(filepath.Join(e.root, "project"))
	broken := filepath.Join(e.mkdir(filepath.Join(project, config.DirName)), "default.yaml")
	if err := symlink(t, filepath.Join(e.root, "gone.yaml"), broken); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"it has profiles ('default')"}, "init", project, "-a", "standard")
	if !isLink(broken) {
		t.Fatal("the broken link was replaced")
	}

	// The profile and configuration files linked from a dotfiles folder inside the managed folder: saved through the
	// links, which stay.
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.mustRun(ExitOK, "init", other, "-a", "standard")
	e.app.Cwd = other
	kept := e.playbook("kept", "k-a")
	e.mustRun(ExitOK, "add", "k", kept)
	keptLink := filepath.Join(other, ".agents", "skills", "k-a")
	file, conf := config.ProfileFile(other, "default"), config.ConfigFile(other)
	sharedFile := filepath.Join(other, "dotfiles", "aiplam", "default.yaml")
	sharedConf := filepath.Join(other, "dotfiles", "aiplam", "enabled-profiles.yaml")
	moveAndLink(file, sharedFile)
	moveAndLink(conf, sharedConf)
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb)
	if !isLink(file) || !strings.Contains(read(sharedFile), "name: x") {
		t.Fatalf("the profile was not saved through its link (still a link: %v):\n%s", isLink(file), read(sharedFile))
	}
	e.assertLink(filepath.Join(other, ".agents", "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "profile", "disable", "default")
	if !isLink(conf) || strings.Contains(read(sharedConf), "name: default") {
		t.Fatalf("the configuration was not saved through its link (still a link: %v):\n%s", isLink(conf),
			read(sharedConf))
	}
	e.mustRun(ExitOK, "profile", "enable", "default")
	e.mustRun(ExitOK, "remove", "x")
	e.mustRun(ExitOK, "status")

	// Links leading outside the managed folder: refused before changing any link (nothing is undone), and the files
	// they lead to are left as they are.
	outsideFile := filepath.Join(e.mkdir(filepath.Join(e.root, "dotfiles")), "default.yaml")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(sharedFile, outsideFile); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, outsideFile, file); err != nil {
		t.Fatal(err)
	}
	before := read(outsideFile)
	refused := func(args ...string) {
		t.Helper()
		code, out, errOut := e.run(args...)
		if code != ExitFailure || !contains(errOut, "leading outside the managed folder") ||
			contains(out+errOut, "undone") {
			t.Fatalf("aiplam %s: exit %d\n%s%s", strings.Join(args, " "), code, out, errOut)
		}
	}
	e.mustRun(ExitOK, "status")
	refused("add", "x", pb)
	refused("remove", "k")
	if !isLink(file) || read(outsideFile) != before {
		t.Fatalf("the profile file or its link changed: link %v", isLink(file))
	}
	e.assertMissing(filepath.Join(other, ".agents", "skills", "x-a"))
	e.assertLink(keptLink, filepath.Join(kept, "skills", "k-a"))
	outsideConf := filepath.Join(e.root, "dotfiles", "enabled-profiles.yaml")
	if err := os.Remove(conf); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(sharedConf, outsideConf); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, outsideConf, conf); err != nil {
		t.Fatal(err)
	}
	refused("profile", "disable", "default")
	e.assertLink(keptLink, filepath.Join(kept, "skills", "k-a"))
}

func TestSandbox(t *testing.T) {
	e := newEnv(t)
	outside := e.mkdir(filepath.Join(e.root, "outside"))
	e.mustRun(ExitOK, "init", outside, "-a", "claude") // the real configuration, set up before the sandbox
	e.app.Sandbox = e.home
	for _, args := range [][]string{
		{"init", e.root, "-a", "claude"}, // init outside the sandbox
		{"status"},                       // the managed folder found from a current folder outside the sandbox
		{"list", outside},                // a folder given outside the sandbox
		{"profile", "list"},
	} {
		e.app.Cwd = outside
		e.mustFail(ExitFailure, []string{"is outside the aiplam sandbox ('" + e.home + "')"}, args...)
	}
	if fsutil.IsDir(filepath.Join(e.root, ".aiplam")) {
		t.Fatal("init outside the sandbox should create nothing")
	}
	e.app.Cwd = e.home
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	e.mustRun(ExitOK, "list")
}

// Colors are written only to the streams that show them (see App.ColorOut), around the prefixes and marks that
// say the same without them.
func TestColors(t *testing.T) {
	for _, on := range []bool{false, true} {
		e := newEnv(t)
		e.app.Cwd = e.home
		e.app.ColorOut, e.app.ColorErr = on, on
		color := func(style, text string) string {
			if !on {
				return text
			}
			return "\x1b[" + style + "m" + text + "\x1b[0m"
		}
		out, _ := e.mustRun(ExitOK, "init", "-u", "-a", "claude")
		if !contains(out, color("33", "Next: register a playbook with 'aiplam add <name> <playbookfolder> --user'.")+"\n") {
			t.Errorf("colors %v: init: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "add", "x", e.playbook("p", "x-a"))
		if !contains(out, color("32", "+")+" ") {
			t.Errorf("colors %v: add: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "status")
		if !strings.HasPrefix(out, color("1", "Managed folder: ~")+"\n") ||
			!contains(out, color("32", "Everything is up to date.")) {
			t.Errorf("colors %v: status: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "list")
		if !contains(out, "\n"+color("1", "Profile default (agent claude)")+"\n") {
			t.Errorf("colors %v: list: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "profile", "list")
		if !contains(out, "\n"+color("32", "*")+" default ") {
			t.Errorf("colors %v: profile list: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "profile", "show", "default")
		if !contains(out, color("1", "Target folders:")+"\n") || !contains(out, color("1", "Playbooks:")+"\n") {
			t.Errorf("colors %v: profile show: %q", on, out)
		}
		out, _ = e.mustRun(ExitOK, "remove", "x")
		if !contains(out, color("31", "-")+" ") {
			t.Errorf("colors %v: remove: %q", on, out)
		}
		_, _, errOut := e.run("remove", "nope")
		if !strings.HasPrefix(errOut, color("1;31", "ERROR:")+" ") {
			t.Errorf("colors %v: error: %q", on, errOut)
		}
		var buf bytes.Buffer
		e.app.Stderr = &buf
		e.app.warnf("50%% of %s", "it")
		if buf.String() != color("1;33", "WARNING:")+" 50% of it\n" {
			t.Errorf("colors %v: warning: %q", on, buf.String())
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	e := newEnv(t)
	for _, arg := range []string{"-v", "--version", "version"} {
		out, _ := e.mustRun(ExitOK, arg)
		if out != "aiplam "+Version+"\n" {
			t.Fatalf("%s: unexpected output %q", arg, out)
		}
	}
	// Without arguments, aiplam shows the same help as --help.
	bare, errOut := e.mustRun(ExitOK)
	if !contains(bare, "aiplam "+Version+" - AI Playbook Manager\n"+Copyright) || errOut != "" {
		t.Fatalf("unexpected help: %s (stderr: %s)", bare, errOut)
	}
	if help, _ := e.mustRun(ExitOK, "--help"); help != bare {
		t.Fatalf("aiplam without arguments and aiplam --help differ:\n%s\n---\n%s", bare, help)
	}
	// Global options without a command are a usage error; and so are unknown commands and options.
	for args, msg := range map[string]string{"--user": "ERROR: no command given", "-p x": "ERROR: no command given",
		"nope": "ERROR: unknown command: nope", "--bogus": "ERROR: unknown option: --bogus",
		"--user=x": "ERROR: unknown option: --user=x"} {
		if _, errOut := e.mustRun(ExitUsage, strings.Fields(args)...); !strings.HasPrefix(errOut, msg) ||
			!contains(errOut, "Run 'aiplam --help' for the commands.") || contains(errOut, "AI Playbook Manager") {
			t.Errorf("aiplam %s: %s", args, errOut)
		}
	}
	for _, c := range commands {
		out, _ := e.mustRun(ExitOK, c.name, "--help")
		if !strings.HasPrefix(out, "Usage: aiplam "+c.name) {
			t.Errorf("%s --help: %s", c.name, out)
		}
		for _, line := range strings.Split(out, "\n") {
			if len([]rune(line)) > 120 {
				t.Errorf("%s --help: line over 120 characters: %s", c.name, line)
			}
		}
	}
	out, _ := e.mustRun(ExitOK, "--help")
	if !contains(out, "list, show, add, remove, enable, disable, switch") {
		t.Fatalf("unexpected main help:\n%s", out)
	}
	out, _ = e.mustRun(ExitOK, "profile", "--help")
	if !contains(out, "devin (and devin:standard): Devin") ||
		!contains(out, "~/.config/devin/skills (Windows: %APPDATA%/devin/skills)") {
		t.Fatalf("unexpected profile help:\n%s", out)
	}
	e.mustFail(ExitUsage, []string{"unknown command: check"}, "check")
}

func TestResolveVersion(t *testing.T) {
	info := func(version string, ok bool) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			if !ok {
				return nil, false
			}
			return &debug.BuildInfo{Main: debug.Module{Version: version}}, true
		}
	}
	for _, c := range []struct {
		set  string
		info func() (*debug.BuildInfo, bool)
		want string
	}{
		{"9.9.9", info("v1.2.3", true), "9.9.9"}, // set with -ldflags -X
		{"", info("v1.2.3", true), "1.2.3"},      // go install ...@v1.2.3
		{"", info("v1.2.3-rc.1", true), "1.2.3-rc.1"},
		{"", info("v1.0.1-0.20261201235544-a5fb568ef6d6", true), sourceVersion}, // go build or go install ...@main
		{"", info("v1.2.0-rc.1.0.20261201235544-a5fb568ef6d6", true), sourceVersion},
		{"", info("v0.0.0-20261201235544-a5fb568ef6d6", true), sourceVersion},
		{"", info("v1.2.3+dirty", true), sourceVersion}, // go build with uncommitted changes
		{"", info("v1.0.1-0.20261201235544-a5fb568ef6d6+dirty", true), sourceVersion},
		{"", info("(devel)", true), sourceVersion}, // go build without version control information
		{"", info("", true), sourceVersion},        // go test
		{"", info("", false), sourceVersion},       // no build information
	} {
		if got := resolveVersion(c.set, c.info); got != c.want {
			t.Errorf("resolveVersion(%q, ...) = %q, want %q", c.set, got, c.want)
		}
	}
}

func TestSplitQuoted(t *testing.T) {
	items, err := folderItems([]string{`skills:.agents/skills,rules:"a, b:c"`, `x:'y'`})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || strings.Join(items[1], "|") != "rules|a, b:c" || strings.Join(items[2], "|") != "x|y" {
		t.Fatalf("items: %q", items)
	}
	if _, err := folderItems([]string{"a,,b"}); err == nil {
		t.Fatal("want an error for an empty item")
	}
}

func TestStatusReportsLeftoverLinks(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb)
	e.mustRun(ExitOK, "status")

	// A profile removed from the enabled ones by hand: its links stay, and status reports them.
	if err := config.SaveConfig(e.home, &config.Config{}); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"~/.agents/skills/x-a -> " + filepath.Join(pb, "skills", "x-a") + " leads into " +
		"a registered playbook folder, but it belongs to no playbook of the enabled profiles", "1 item(s)"}, "status")

	// A playbook's mapping changed by hand (here, its name, so its format): the old links are reported too.
	prof := e.profile(e.home, "default")
	prof.Playbooks[0].Name = "z"
	if err := config.SaveProfile(e.home, prof); err != nil {
		t.Fatal(err)
	}
	e.enableByHand(e.home, "default")
	e.mustFail(ExitFailure, []string{"leads into a registered playbook folder"}, "status")
	prof.Playbooks[0].Name = "x"
	if err := config.SaveProfile(e.home, prof); err != nil {
		t.Fatal(err)
	}
	e.enableByHand(e.home, "default")
	e.mustRun(ExitOK, "status")

	// Links to elsewhere are not aiplam's: not reported. A profile that is not enabled and not valid is warned about,
	// without counting.
	if err := symlink(t, e.root, filepath.Join(e.homeSkills(), "mine")); err != nil {
		t.Fatal(err)
	}
	e.writeProfile(e.home, "broken", "name: other\n")
	_, errOut := e.mustRun(ExitOK, "status")
	if !contains(errOut, "the profile cannot be enabled until it is fixed") || contains(errOut, "mine") {
		t.Fatalf("unexpected warnings: %s", errOut)
	}
	out, _ := e.mustRun(ExitOK, "profile", "list")
	if !contains(out, "broken") || !contains(out, "problem(s) to fix by hand") {
		t.Fatalf("unexpected list:\n%s", out)
	}

	// A link whose target cannot be resolved (Windows reads targets as text: they always resolve) is reported.
	if runtime.GOOS != "windows" {
		if err := os.Remove(config.ProfileFile(e.home, "broken")); err != nil {
			t.Fatal(err)
		}
		loop := filepath.Join(e.homeSkills(), "loop")
		if err := symlink(t, "loop", loop); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, loop+"/../y", filepath.Join(e.homeSkills(), "notes")); err != nil {
			t.Fatal(err)
		}
		e.mustFail(ExitFailure, []string{"~/.agents/skills/notes -> ", "cannot be resolved"}, "status")
	}
}

func TestStatusReportsEachConflictOnce(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "a")
	e.mustRun(ExitOK, "profile", "add", "b", "-a", "standard")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "a,b")
	// Both enabled by hand: the same playbook in two enabled profiles is one problem.
	e.enableByHand(e.home, "a", "b")
	_, errOut := e.mustRun(ExitFailure, "status")
	const same = "the same playbook can only be in two enabled profiles whose target folders do not overlap"
	if n := strings.Count(errOut, same); n != 1 {
		t.Fatalf("reported %d times:\n%s", n, errOut)
	}
}

func TestHintsNameTheManagedFolder(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	project := e.mkdir(filepath.Join(e.home, "project"))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	// Listing another managed folder: suggested commands are run from inside it.
	e.app.Cwd = e.home
	out, _ := e.mustRun(ExitOK, "list", project)
	want := "'cd ~/project && aiplam add <name> <playbookfolder>'"
	if runtime.GOOS == "windows" { // cmd does not expand "~": the absolute path; and pushd changes the drive too
		want = "'pushd " + project + " && aiplam add <name> <playbookfolder>'"
	}
	if !contains(out, want) {
		t.Fatalf("unexpected hint:\n%s", out)
	}
	// Listing the user managed folder from elsewhere: with --user.
	e.app.Cwd = project
	out, _ = e.mustRun(ExitOK, "list", e.home)
	if !contains(out, "'aiplam add <name> <playbookfolder> --user'") {
		t.Fatalf("unexpected hint:\n%s", out)
	}
	// The managed folder the current folder leads to: plain commands.
	out, _ = e.mustRun(ExitOK, "list", ".")
	if !contains(out, "'aiplam add <name> <playbookfolder>'") {
		t.Fatalf("unexpected hint:\n%s", out)
	}
}

func TestInitNotesManagedFolderAbove(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	outside := e.mkdir(filepath.Join(e.root, "outside"))
	out, _ := e.mustRun(ExitOK, "init", outside, "-a", "standard")
	if contains(out, "is inside managed folder") { // the home folder applies outside it, but does not hold it
		t.Fatalf("unexpected note:\n%s", out)
	}
	inside := e.mkdir(filepath.Join(e.home, "w", "inside"))
	out, _ = e.mustRun(ExitOK, "init", inside, "-a", "standard")
	if !contains(out, "'~/w/inside' is inside managed folder '~'") {
		t.Fatalf("missing note:\n%s", out)
	}
}

func TestBrokenProfileCanBeDisabled(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard", "-p", "a,b")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "a")
	e.writeProfile(e.home, "b", "name: B\nagent: standard\ntargets:\n  skills: .agents/skills\n")
	e.mustFail(ExitFailure, []string{"it must be 'b'"}, "status")
	// What is linked for it is known, so the others can be changed, and it can be disabled and removed.
	e.mustRun(ExitOK, "profile", "add", "c", "-a", "standard")
	e.mustFail(ExitOK, []string{"it must be 'b'"}, "profile", "enable", "c")
	e.mustRun(ExitOK, "profile", "disable", "c")
	e.mustFail(ExitFailure, []string{"it must be 'b'"}, "profile", "enable", "b")
	e.mustRun(ExitOK, "profile", "disable", "b")
	e.assertLink(filepath.Join(e.homeSkills(), "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "profile", "remove", "b")
	if config.ProfileExists(e.home, "b") || e.enabled(e.home) != "a" {
		t.Fatal("the broken profile was not removed")
	}
	e.mustRun(ExitOK, "profile", "enable", "c")
}

func TestProfileShow(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a")
	e.file("pb/agents/r.md")
	e.mustRun(ExitOK, "add", "x", pb, "-f", "subagents:agents:*.md")
	out, _ := e.mustRun(ExitOK, "profile", "show", "default")
	for _, want := range []string{"Profile default (~/.aiplam/default.yaml): enabled, agent claude",
		"  skills: .claude/skills\n", "  x: " + pb + " (unknown)\n",
		"    skills: " + filepath.Join(pb, "skills") + ", format 'x-*': 1 artifact(s)",
		"    subagents: " + filepath.Join(pb, "agents") + ", format '*.md': 1 artifact(s)",
		"    rules: " + filepath.Join(pb, "rules") + ", format 'x-*': not found"} {
		if !contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	e.mustRun(ExitOK, "profile", "add", "empty", "-a", "standard")
	out, _ = e.mustRun(ExitOK, "profile", "show", "empty")
	if !contains(out, "not enabled, agent standard") || !contains(out, "No playbooks are registered") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	e.mustFail(ExitFailure, []string{"profile 'nope' does not exist"}, "profile", "show", "nope")
	e.mustFail(ExitUsage, []string{"profile show needs one profile name"}, "profile", "show")
}

func TestFailedInitIsUndone(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	// A folder where the second profile's file must go makes saving it fail.
	e.mkdir(filepath.Join(project, ".aiplam", "b.yaml"))
	e.mustRun(ExitFailure, "init", project, "-a", "standard", "-p", "a,b")
	e.assertMissing(config.ProfileFile(project, "a"))
	e.assertMissing(config.ConfigFile(project))
	if err := os.Remove(filepath.Join(project, ".aiplam", "b.yaml")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", project, "-a", "standard", "-p", "a,b")

	// Cleaning up in a folder whose name has characters special in patterns: only its own temporary files go.
	own, kept := e.file("proj[1]/.aiplam/a.yaml.1.tmp"), e.file("proj1/.aiplam/keep.tmp")
	removeNewConfigDir(filepath.Dir(own))
	if fsutil.IsFile(own) || !fsutil.IsFile(kept) {
		t.Fatalf("cleanup: own file left %v, other folder's file kept %v", fsutil.IsFile(own), fsutil.IsFile(kept))
	}

	// A profile file left by an earlier setup, named in another case: init does not make a second one.
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.file("other/.aiplam/Work.yaml")
	e.mustFail(ExitFailure, []string{"it has profiles ('Work')"}, "init", other, "-a", "standard", "-p",
		"work")
}

func TestFilesWhereFoldersMustBe(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-f", "skills:t/skills")
	pb := e.playbook("pb", "x-a")
	// A target folder's parent that is a file: refused with a clear message, and reported by status.
	e.file("home/t")
	e.mustFail(ExitFailure, []string{"target folder 't/skills' cannot be used: '~/t' exists and is not a folder"},
		"add", "x", pb)
	if err := os.Remove(filepath.Join(e.home, "t")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "add", "x", pb)
	if err := os.RemoveAll(filepath.Join(e.home, "t")); err != nil {
		t.Fatal(err)
	}
	e.file("home/t/skills")
	e.mustFail(ExitFailure, []string{"'~/t/skills' exists and is not a folder", "1 item(s)"}, "status")
	e.mustFail(ExitFailure, []string{"'~/t/skills' exists and is not a folder"}, "update", "x")
	if err := os.Remove(filepath.Join(e.home, "t", "skills")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "update", "x")

	// A playbook subfolder that is a file: refused with a clear message, and reported by status, without stopping it.
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.file("other/skills")
	e.mustFail(ExitFailure,
		[]string{"its subfolder for skills, '" + filepath.Join(other, "skills") + "', is not a folder"}, "add", "y", other)
	prof := e.profile(e.home, "default")
	prof.Playbooks = append(prof.Playbooks, config.Playbook{Name: "y", Folder: "../other"})
	if err := config.SaveProfile(e.home, prof); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"is not a folder"}, "profile", "enable", "default")
	e.enableByHand(e.home, "default")
	e.mustFail(ExitFailure, []string{"is not a folder", "1 item(s)"}, "status")
	out, _ := e.mustRun(ExitOK, "profile", "show", "default")
	if !contains(out, "format 'y-*': not a folder") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

// TestLinkedFoldersLeadingOutside checks that target folders and the .aiplam folder are refused when a link on their
// way leads outside the managed folder (nothing is written there), and accepted when it leads inside it.
func TestLinkedFoldersLeadingOutside(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	outside := e.mkdir(filepath.Join(e.root, "outside"))
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "init", project, "-a", "claude")
	e.app.Cwd = project
	link := func(link, target string) {
		t.Helper()
		if err := fsutil.CreateLink(link, target); err != nil {
			t.Fatal(err)
		}
	}
	empty := func(dir string) {
		t.Helper()
		if items, err := os.ReadDir(dir); err != nil || len(items) > 0 {
			t.Fatalf("%s: %v, %d item(s)", dir, err, len(items))
		}
	}

	// A target folder's parent linked outside: refused by every command that uses it, with nothing written there.
	link(filepath.Join(project, ".claude"), outside)
	msg := "target folder '.claude/skills' ('" + filepath.Join(project, ".claude", "skills") +
		"') leads outside managed folder"
	e.mustFail(ExitFailure, []string{msg, "through a link: aiplam only writes links inside it"}, "add", "x", pb)
	e.mustFail(ExitFailure, []string{msg}, "status")
	empty(outside)
	if n := len(e.profile(project, "default").Playbooks); n != 0 {
		t.Fatalf("%d playbooks registered", n)
	}

	// The same link leading inside the managed folder: accepted.
	if err := fsutil.RemoveLink(filepath.Join(project, ".claude")); err != nil {
		t.Fatal(err)
	}
	inside := e.mkdir(filepath.Join(project, "agent-folders"))
	link(filepath.Join(project, ".claude"), inside)
	e.mustRun(ExitOK, "add", "x", pb)
	e.assertLink(filepath.Join(inside, "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))

	// The .aiplam folder linked outside: refused before anything is written in it.
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.mustRun(ExitOK, "init", other, "-a", "claude")
	moved := filepath.Join(outside, "config")
	if err := os.Rename(filepath.Join(other, config.DirName), moved); err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(other, config.DirName), moved)
	before, err := os.ReadFile(filepath.Join(moved, "default.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	e.app.Cwd = other
	e.mustFail(ExitFailure, []string{config.DirName + " ('" + filepath.Join(other, config.DirName) +
		"') leads outside managed folder", "aiplam only writes its configuration inside it"}, "add", "x", pb)
	if after, err := os.ReadFile(filepath.Join(moved, "default.yaml")); err != nil || string(after) != string(before) {
		t.Fatalf("the profile was changed: %v\n%s", err, after)
	}
	if fsutil.IsDir(filepath.Join(other, ".claude")) {
		t.Fatal("links were made")
	}

	// The .aiplam folder linked inside the managed folder: accepted.
	if err := fsutil.RemoveLink(filepath.Join(other, config.DirName)); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(other, "kept-config")
	if err := os.Rename(moved, kept); err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(other, config.DirName), kept)
	e.mustRun(ExitOK, "add", "x", pb)

	// Links in the .aiplam folder are never written through, even broken ones: a .gitignore that is a link is left
	// as it is, and a lock file that is a link makes commands fail.
	brokenLink := func(path, target string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, target, path); err != nil {
			t.Fatal(err)
		}
	}
	brokenLink(filepath.Join(kept, ".gitignore"), filepath.Join(outside, "ignore"))
	e.mustRun(ExitOK, "update", "x")
	e.assertMissing(filepath.Join(outside, "ignore"))
	brokenLink(filepath.Join(kept, ".lock"), filepath.Join(outside, "lock"))
	e.mustFail(ExitFailure, []string{"cannot lock managed folder", "not a regular file"}, "update", "x")
	e.assertMissing(filepath.Join(outside, "lock"))
}

func TestSwitchStoresFileNames(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.mustRun(ExitOK, "profile", "add", "other", "-a", "standard")
	if !config.ProfileExists(e.home, "Other") {
		t.Skip("the file system distinguishes case: Other is not other")
	}
	e.mustRun(ExitOK, "profile", "switch", "Other")
	if e.enabled(e.home) != "other" {
		t.Fatalf("enabled: %s", e.enabled(e.home))
	}
	e.mustRun(ExitOK, "profile", "enable", "DEFAULT")
	if e.enabled(e.home) != "other,default" {
		t.Fatalf("enabled: %s", e.enabled(e.home))
	}
}

func TestQuotedHintsAndGitNote(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	project := e.mkdir(filepath.Join(e.home, "My Projects", "p"))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	out, _ := e.mustRun(ExitOK, "list", project)
	cd := "cd "
	if runtime.GOOS == "windows" {
		cd = "pushd "
	}
	if !contains(out, `'`+cd+`"`+project+`" && aiplam add`) {
		t.Fatalf("unexpected hint:\n%s", out)
	}
	for _, c := range []struct{ goos, pretty, abs, want string }{
		{"linux", "~/p", "/h/p", "~/p"},
		{"linux", "~/a$b", `/h/a$b"c`, `"/h/a\$b\"c"`},
		{"windows", `~\p`, `C:\h\p`, `C:\h\p`}, // backslashes are not escapes, and cmd does not expand "~"
		{"windows", `~\My P`, `C:\h\My P`, `"C:\h\My P"`},
		{"windows", `~\a&b`, `C:\h\a&b`, `"C:\h\a&b"`},
		{"windows", `~\a$b`, `C:\h\a$b`, `'C:\h\a$b'`}, // PowerShell would expand $b inside double quotes
		{"windows", "~\\a`'b", "C:\\h\\a`'b", "'C:\\h\\a`''b'"},
	} {
		if got := shellPath(c.goos, c.pretty, c.abs); got != c.want {
			t.Errorf("shellPath(%s, %q) = %s, want %s", c.goos, c.abs, got, c.want)
		}
	}

	for _, c := range []struct{ goos, arg, want string }{
		{"linux", "x@pb", "x@pb"},
		{"linux", "x@my pb", `"x@my pb"`},
		{"linux", "x@a$b", `"x@a\$b"`},
		{"windows", "x@pb", "x@pb"},
		{"windows", "x@my pb", `"x@my pb"`},
		{"windows", "x@a$b", "'x@a$b'"},
	} {
		if got := shellArg(c.goos, c.arg); got != c.want {
			t.Errorf("shellArg(%s, %q) = %s, want %s", c.goos, c.arg, got, c.want)
		}
	}

	e.mustFail(ExitUsage, []string{"unknown command: nope", "Run 'aiplam --help' for the commands."}, "help", "nope")
	_, errOut := e.mustRun(ExitUsage, "help", "nope")
	if contains(errOut, "Getting started") {
		t.Fatalf("the whole help was printed: %s", errOut)
	}
}

// TestFileLinksNotAllowed checks that, where links to files cannot be created (Windows without developer mode or
// administrator rights), the artifacts that are files are skipped with a warning, and linked once they can be.
func TestFileLinksNotAllowed(t *testing.T) {
	e := newEnv(t)
	allowed := false
	e.app.FileLinks = func() bool { return allowed }
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a")
	e.file("pb/subagents/x-rev.md")
	e.file("pb/rules/x-style.md")
	agent := filepath.Join(e.home, ".claude", "agents", "x-rev.md")
	rule := filepath.Join(e.home, ".claude", "rules", "x-style.md")

	// add: the skill is linked, the files are skipped with a warning, and the playbook is registered.
	e.mustFail(ExitOK, []string{"2 artifact(s) were not linked, as they are files",
		"x-rev.md (subagents) of playbook x (profile 'default') -> " + filepath.Join(pb, "subagents", "x-rev.md"),
		"x-style.md (rules) of playbook x (profile 'default')", "Added x (profile 'default')."}, "add", "x", pb)
	e.assertLink(filepath.Join(e.home, ".claude", "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.assertMissing(agent)
	e.assertMissing(rule)
	if len(e.profile(e.home, "default").Playbooks) != 1 {
		t.Fatal("the playbook was not registered")
	}

	// status: reported, not counted; list: mentioned.
	e.mustFail(ExitOK, []string{"2 artifact(s) cannot be linked", "Everything else is up to date."}, "status")
	e.mustFail(ExitOK, []string{"2 artifact(s) are not linked, as they are files"}, "list")

	// update: something in the way of a skipped link is no conflict, as nothing is created there.
	e.file("home/.claude/agents/x-rev.md")
	e.mustFail(ExitOK, []string{"up to date, except the files that cannot be linked", "2 artifact(s) were not linked"},
		"update", "x")
	if info, err := os.Lstat(agent); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the file in the way was touched: %v", err)
	}
	if err := os.Remove(agent); err != nil {
		t.Fatal(err)
	}

	// A conflict between playbooks over a skipped link is still refused: it is in the configuration.
	pb2 := e.mkdir(filepath.Join(e.root, "pb2"))
	e.file("pb2/subagents/x-rev.md")
	e.mustFail(ExitFailure, []string{"would also be linked by x (profile 'default')"}, "add", "y", pb2,
		"-f", "subagents:subagents:x-*")

	// profile enable: the same.
	e.mustRun(ExitOK, "profile", "add", "other", "-a", "claude")
	e.file("pb3/rules/z-rule.md")
	e.mustRun(ExitOK, "add", "z", filepath.Join(e.root, "pb3"), "-p", "other")
	e.mustFail(ExitOK, []string{"1 artifact(s) were not linked", "z-rule.md (rules) of playbook z (profile 'other')"},
		"profile", "enable", "other")
	// list: a profile whose only artifacts are skipped files says so, not that 'update' would link them.
	e.mustFail(ExitOK, []string{"Profile other (agent claude)\n  nothing is linked: its playbooks' artifacts are files"},
		"list")
	// ...but with something 'update' would link, too, it points to it.
	e.skill(filepath.Join(e.root, "pb3", "skills"), "z-new")
	e.mustFail(ExitOK, []string{"Profile other (agent claude)\n  nothing is linked ('aiplam status' shows what"}, "list")
	e.mustRun(ExitOK, "profile", "disable", "other")

	// Once links to files can be created: status shows what to update, and update links them.
	needFileLinks(t)
	allowed = true
	e.mustFail(ExitFailure, []string{"'aiplam update x' would link ~/.claude/agents/x-rev.md", "2 item(s)"}, "status")
	out, errOut := e.mustRun(ExitOK, "update", "x")
	if contains(out+errOut, "not linked") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}
	e.assertLink(agent, filepath.Join(pb, "subagents", "x-rev.md"))
	e.assertLink(rule, filepath.Join(pb, "rules", "x-style.md"))
	e.mustFail(ExitOK, []string{"Everything is up to date."}, "status")
	if out, _ := e.mustRun(ExitOK, "list"); contains(out, "are not linked") {
		t.Fatalf("list mentions skipped artifacts:\n%s", out)
	}

	// Existing links to files are still removed when they cannot be created (removing one needs no rights).
	allowed = false
	e.mustRun(ExitOK, "remove", "x")
	e.assertMissing(agent)
	e.assertMissing(rule)
}

// TestFileLinksCheckedOnlyWhenWanted checks that whether links to files can be created (which creates a test link, on
// Windows) is only found out when a plan wants one.
func TestFileLinksCheckedOnlyWhenWanted(t *testing.T) {
	e := newEnv(t)
	checks := 0
	e.app.FileLinks = func() bool { checks++; return false }
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a")
	for _, args := range [][]string{{"add", "x", pb}, {"status"}, {"list"}, {"update", "x"}} {
		e.mustRun(ExitOK, args...)
	}
	if checks != 0 {
		t.Fatalf("checked %d time(s) without any link to a file to make", checks)
	}
	e.file("pb/rules/x-style.md")
	e.mustRun(ExitOK, "update", "x")
	if checks != 1 {
		t.Fatalf("checked %d time(s) for one update with a link to a file to make, want 1", checks)
	}
}

// git runs git in dir for a test, failing it on error.
func (e *env) git(dir string, args ...string) {
	e.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		e.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// TestUnignoredLinks checks that, in a git repository, the links that git does not ignore are reported (as warnings,
// with the lines to add to .gitignore, and those already committed), and that .gitignore is never written.
func TestUnignoredLinks(t *testing.T) {
	needFileLinks(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.git(project, "init", "-q")
	pb := e.playbook("pb", "x-a")
	e.file("pb/subagents/x-rev.md")
	e.mustRun(ExitOK, "init", project, "-a", "claude")
	e.app.Cwd = project
	gitignore := filepath.Join(project, ".gitignore")

	// add: warns, with the lines for this playbook's kinds.
	e.mustFail(ExitOK, []string{"2 links that aiplam made are not ignored by git",
		"(aiplam never changes it):\n  /.claude/skills/x-*\n  /.claude/agents/x-*", "Added x (profile 'default')."},
		"add", "x", pb)
	e.assertMissing(gitignore)

	// status: the same, without counting it.
	e.mustFail(ExitOK, []string{"2 links that aiplam made are not ignored by git", "Everything else is up to date."},
		"status")

	// update: warns about the links it creates.
	e.skill(filepath.Join(pb, "skills"), "x-c")
	e.mustFail(ExitOK, []string{"1 link that aiplam made is not ignored by git", "\n  /.claude/skills/x-*"},
		"update", "x")

	// Only the lines still missing.
	if err := os.WriteFile(gitignore, []byte("/.claude/skills/x-*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut := e.mustRun(ExitOK, "status")
	if !contains(errOut, "1 link that aiplam made is not ignored by git") ||
		!contains(errOut, "\n  /.claude/agents/x-*") || contains(errOut, "/.claude/skills/x-*") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}

	// All ignored: nothing to say, and new links (update) stay quiet.
	if err := os.WriteFile(gitignore, []byte("/.claude/skills/x-*\n/.claude/agents/x-*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitOK, []string{"Everything is up to date."}, "status")
	e.skill(filepath.Join(pb, "skills"), "x-b")
	if out, errOut := e.mustRun(ExitOK, "update", "x"); contains(out+errOut, "not ignored") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}

	// A link committed anyway: git never ignores tracked files, so it is reported, as committed.
	e.git(project, "add", "-f", ".claude/skills/x-a")
	e.mustFail(ExitOK, []string{"1 link that aiplam made is not ignored by git",
		"1 link is already committed: stop tracking it with 'git rm -r --cached'",
		"\n  " + filepath.Join(project, ".claude", "skills", "x-a")}, "status")
	e.git(project, "rm", "-q", "-r", "--cached", ".claude/skills/x-a") // -r: on Windows, git takes junctions for folders

	// profile enable: warns about the links it creates, of another playbook.
	e.mustRun(ExitOK, "profile", "add", "other", "-a", "claude")
	e.mustRun(ExitOK, "add", "y", e.playbook("pb2", "y-a"), "-p", "other")
	e.mustFail(ExitOK, []string{"1 link that aiplam made is not ignored by git", "\n  /.claude/skills/y-*"},
		"profile", "enable", "other")
	data, err := os.ReadFile(gitignore)
	if err != nil || string(data) != "/.claude/skills/x-*\n/.claude/agents/x-*\n" {
		t.Fatalf(".gitignore was changed: %q", data)
	}

	// When git cannot check them: status says so (once, not counted); add and update stay quiet about it.
	e.app.Git = &gitinfo.Reader{}
	e.mustFail(ExitOK, []string{"cannot check whether the links that aiplam made are ignored by git (git was not " +
		"found in the PATH)", "Everything else is up to date."}, "status")
	e.skill(filepath.Join(pb, "skills"), "x-d")
	if out, errOut := e.mustRun(ExitOK, "update", "x", "-p", "default"); contains(out+errOut, "cannot check") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}
	e.app.Git = gitinfo.NewReader()
	broken := e.mkdir(filepath.Join(e.root, "broken"))
	e.mkdir(filepath.Join(broken, ".git")) // not a repository git can use
	e.mustRun(ExitOK, "init", broken, "-a", "claude")
	e.app.Cwd = broken
	e.mustRun(ExitOK, "add", "x", pb)
	e.mustFail(ExitOK, []string{"cannot check whether the links that aiplam made are ignored by git (fatal: "},
		"status")

	// A home folder in a git repository (dotfiles) on Windows: links under %APPDATA% are outside it, so not reported.
	w := newEnv(t)
	w.app.GOOS, w.app.AppData = "windows", w.mkdir(filepath.Join(w.root, "appdata"))
	w.git(w.home, "init", "-q")
	w.mustRun(ExitOK, "init", "-u", "-a", "devin")
	wpb := w.playbook("pb", "x-a")
	w.file("pb/rules/x-style.md")
	out, errOut = w.mustRun(ExitOK, "add", "x", wpb)
	if !contains(errOut, "1 link that aiplam made is not ignored by git") ||
		!contains(errOut, "\n  /.devin/rules/x-*") || contains(errOut, "APPDATA") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}
}

func TestGitignorePattern(t *testing.T) {
	for format, want := range map[string]string{"x-*": "x-*", "*.agent.md": "*.agent.md", `a?[b]\c*`: `a\?\[b\]\\c*`,
		"x-* ": `x-*\ `} {
		if got := gitignorePattern(format); got != want {
			t.Errorf("gitignorePattern(%q) = %q, want %q", format, got, want)
		}
	}
}

// TestUnignoredLinksOwnNames checks that the lines to add to .gitignore name each link when the pattern of its format
// would also make git ignore other things in its target folder: a format of only wildcards (such as the skills of the
// modules of a monorepo, linked with their own names), or one matching something there that is not a playbook's link.
func TestUnignoredLinksOwnNames(t *testing.T) {
	needFileLinks(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.git(project, "init", "-q")
	e.mustRun(ExitOK, "init", project, "-a", "claude")
	e.app.Cwd = project

	// Only wildcards: one line per link, even with nothing else in the folder.
	billing := e.playbook("project/billing-backend", "invoice", "refund")
	e.mustFail(ExitOK, []string{"2 links that aiplam made are not ignored by git",
		"(aiplam never changes it):\n  /.claude/skills/invoice\n  /.claude/skills/refund\n"},
		"add", "billing", billing, "--folder", "skills:skills:*")

	// A format matching something of the project's own there: one line per link too.
	e.skill(filepath.Join(project, ".claude", "skills"), "x-own")
	x := e.playbook("pb", "x-a")
	e.file("pb/subagents/x-rev.md")
	out, errOut := e.mustRun(ExitOK, "add", "x", x)
	if !contains(errOut, "\n  /.claude/skills/x-a") || !contains(errOut, "\n  /.claude/agents/x-*") ||
		contains(errOut, "/.claude/skills/x-*") {
		t.Fatalf("unexpected warning:\n%s%s", out, errOut)
	}

	// Links of other playbooks do not count as something else: the pattern is enough.
	e.mustRun(ExitOK, "remove", "x")
	if err := os.RemoveAll(filepath.Join(project, ".claude", "skills", "x-own")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitOK, []string{"\n  /.claude/skills/x-*\n  /.claude/agents/x-*"}, "add", "x", x)
}

// TestUnignoredLinksSpecialFolders checks that the suggested line for a target folder whose name has characters that
// are special in gitignore patterns does make git ignore the link.
func TestUnignoredLinksSpecialFolders(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.git(project, "init", "-q")
	e.mustRun(ExitOK, "init", project, "-f", "skills:[ai]/skills")
	e.app.Cwd = project
	line := `/\[ai\]/skills/x-*`
	e.mustFail(ExitOK, []string{"\n  " + line + "\n"}, "add", "x", e.playbook("pb", "x-a"))
	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check := exec.Command("git", "-C", project, "check-ignore", "-q", filepath.Join("[ai]", "skills", "x-a"))
	if err := check.Run(); err != nil {
		t.Fatalf("the suggested line does not make git ignore the link: %v", err)
	}

	// A target folder written by hand in another way: the line names where the links are.
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.git(other, "init", "-q")
	e.mustRun(ExitOK, "init", other, "-f", "skills:.agents/skills")
	prof := e.profile(other, "default")
	prof.Targets[0].Folder = "./.agents/skills"
	if err := config.SaveProfile(other, prof); err != nil {
		t.Fatal(err)
	}
	e.app.Cwd = other
	e.mustRun(ExitOK, "profile", "enable", "default")
	_, errOut := e.mustRun(ExitOK, "add", "x", e.playbook("pb2", "x-a"))
	if !contains(errOut, "\n  /.agents/skills/x-*\n") || contains(errOut, "/./") {
		t.Fatalf("unexpected lines:\n%s", errOut)
	}
}

func TestGitignoreName(t *testing.T) {
	for name, want := range map[string]string{"invoice": "invoice", `a*?[b]\c`: `a\*\?\[b\]\\c`, "a b  ": `a b\ \ `} {
		if got := gitignoreName(name); got != want {
			t.Errorf("gitignoreName(%q) = %q, want %q", name, got, want)
		}
	}
	for folder, want := range map[string]string{".claude/skills": ".claude/skills", "[ai]/x*": `\[ai\]/x\*`} {
		if got := gitignoreFolder(folder); got != want {
			t.Errorf("gitignoreFolder(%q) = %q, want %q", folder, got, want)
		}
	}
	for _, c := range []struct {
		pattern string
		names   []string
		want    bool
	}{{"x-*", nil, false}, {"x-*", []string{"y-a", ".x-b"}, false}, {"x-*", []string{"y-a", "X-Own"}, true},
		{`a\[b`, []string{"a[b"}, true}, {"[", []string{"z"}, true}} {
		if got := matchesAny(c.pattern, c.names); got != c.want {
			t.Errorf("matchesAny(%q, %q) = %v, want %v", c.pattern, c.names, got, c.want)
		}
	}
}

// TestDrivePathsInFolder checks that an absolute Windows path in --folder, split at its drive letter's colon, is
// reported as not relative.
func TestDrivePathsInFolder(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "claude")
	pb := e.playbook("pb", "x-a")
	e.mustFail(ExitUsage, []string{`--folder skills: playbook subfolder 'C:\x' must be a relative path`},
		"add", "x", pb, "-f", `skills:C:\x`)
	e.mustFail(ExitUsage, []string{`--folder skills: target folder 'D:/x' must be a relative path`},
		"profile", "add", "p", "-f", "skills:D:/x")
	// A one-letter subfolder followed by a format is not a drive.
	e.mustRun(ExitOK, "add", "x", pb, "-f", "skills:s:x-*")
}

// symlink creates a symbolic link as os.Symlink does, skipping the test when Windows refuses it for lack of developer
// mode or administrator rights (ERROR_PRIVILEGE_NOT_HELD), which aiplam itself does not need for links to folders.
func symlink(t *testing.T, oldname, newname string) error {
	t.Helper()
	err := os.Symlink(oldname, newname)
	if err != nil && runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(1314)) {
		t.Skip("symbolic links need developer mode or administrator rights on Windows")
	}
	return err
}

// TestSamePlaybookForSeveralAgents checks the same playbook in two enabled profiles whose target folders are apart, one
// per agent: it is linked for both, status and list find nothing wrong, and each profile's links come and go with it.
func TestSamePlaybookForSeveralAgents(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.app.Cwd = project
	e.mustRun(ExitOK, "init", ".", "-a", "claude", "-p", "claude")
	e.mustRun(ExitOK, "profile", "add", "junie", "-a", "junie:standard")
	e.mustRun(ExitOK, "profile", "enable", "junie")
	pb := e.playbook("pb", "x-a")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "claude,junie")
	claude, junie := filepath.Join(project, ".claude", "skills", "x-a"), filepath.Join(project, ".agents", "skills", "x-a")
	e.assertLink(claude, filepath.Join(pb, "skills", "x-a"))
	e.assertLink(junie, filepath.Join(pb, "skills", "x-a"))
	if out, errOut := e.mustRun(ExitOK, "status"); !contains(out, "Everything is up to date") || errOut != "" {
		t.Fatalf("status:\n%s%s", out, errOut)
	}
	if out, _ := e.mustRun(ExitOK, "list"); strings.Count(out, "x-a  playbook x") != 2 {
		t.Fatalf("list:\n%s", out)
	}
	e.mustRun(ExitOK, "update", "x", "-p", "claude,junie")

	e.mustRun(ExitOK, "profile", "disable", "junie")
	e.assertMissing(junie)
	e.assertLink(claude, filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "profile", "enable", "junie")
	e.assertLink(junie, filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "remove", "x", "-p", "claude")
	e.assertMissing(claude)
	e.assertLink(junie, filepath.Join(pb, "skills", "x-a"))

	// A third profile whose target folders overlap junie's cannot hold it enabled with junie.
	e.mustRun(ExitOK, "profile", "add", "codex", "-a", "codex")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "codex")
	e.mustFail(ExitFailure, []string{"the same playbook can only be in two enabled profiles whose target folders do " +
		"not overlap", "nothing was changed"}, "profile", "enable", "codex")
	e.assertLink(junie, filepath.Join(pb, "skills", "x-a"))
}

// TestTargetFolderLists checks a custom profile with several target folders for a kind: each artifact is linked into
// all of them, git warnings name the links of each, and unlinking removes them all, with the folders left empty.
func TestTargetFolderLists(t *testing.T) {
	needFileLinks(t)
	_, err := exec.LookPath("git")
	git := err == nil // without git, the rest is checked all the same
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	if git {
		e.git(project, "init", "-q")
	}
	e.app.Cwd = project
	e.mustRun(ExitOK, "init", ".", "-f", "skills:.claude/skills,skills:.agents/skills", "-f",
		"rules:.claude/rules,rules:.junie/rules")
	data, err := os.ReadFile(config.ProfileFile(project, "default"))
	if err != nil || !strings.Contains(string(data), "skills: [.claude/skills, .agents/skills]\n") {
		t.Fatalf("profile file: %v\n%s", err, data)
	}
	pb := e.playbook("pb", "x-a", "x-b")
	e.file("pb/rules/x-r.md")
	_, errOut := e.mustRun(ExitOK, "add", "x", pb)
	links := map[string]string{
		".claude/skills/x-a": "skills/x-a", ".agents/skills/x-a": "skills/x-a",
		".claude/skills/x-b": "skills/x-b", ".agents/skills/x-b": "skills/x-b",
		".claude/rules/x-r.md": "rules/x-r.md", ".junie/rules/x-r.md": "rules/x-r.md",
	}
	for link, src := range links {
		e.assertLink(filepath.Join(project, link), filepath.Join(pb, src))
	}
	for _, line := range []string{"/.claude/skills/x-*", "/.agents/skills/x-*", "/.claude/rules/x-*",
		"/.junie/rules/x-*"} {
		if git && !contains(errOut, line) {
			t.Fatalf("missing git line %s:\n%s", line, errOut)
		}
	}
	if err := os.WriteFile(filepath.Join(project, ".gitignore"), []byte("/.claude/\n/.agents/\n/.junie/\n"),
		0o644); err != nil {
		t.Fatal(err)
	}
	if out, errOut := e.mustRun(ExitOK, "status"); !contains(out, "Everything is up to date") || errOut != "" {
		t.Fatalf("status:\n%s%s", out, errOut)
	}
	if out, _ := e.mustRun(ExitOK, "list"); strings.Count(out, "x-a  playbook x") != 2 {
		t.Fatalf("list:\n%s", out)
	}

	if err := os.RemoveAll(filepath.Join(pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "update", "x")
	e.assertMissing(filepath.Join(project, ".claude", "skills", "x-b"))
	e.assertMissing(filepath.Join(project, ".agents", "skills", "x-b"))
	e.assertLink(filepath.Join(project, ".agents", "skills", "x-a"), filepath.Join(pb, "skills", "x-a"))
	e.mustRun(ExitOK, "remove", "x")
	for _, dir := range []string{".claude", ".agents", ".junie"} {
		e.assertMissing(filepath.Join(project, dir))
	}
}

// TestTargetFolderListsApart checks that the target folders of a profile, however many a kind has, are folders of
// their own once links are resolved: a link to another target folder, into one, to one that does not exist yet, or a
// name in another case on a disk that ignores it, is refused when the profile is made and when it is loaded, as are
// folders leading outside the managed folder or into .aiplam. Only custom profiles can have several folders for a kind.
func TestTargetFolderListsApart(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	refused := func(link, target string, msgs []string, folders string) {
		t.Helper()
		path := filepath.Join(project, link)
		if err := symlink(t, target, path); err != nil {
			t.Fatal(err)
		}
		e.mustFail(ExitFailure, msgs, "init", project, "-f", folders)
		if config.ProfileExists(project, "default") {
			t.Fatalf("%s -> %s: the profile was created", link, target)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	apart := []string{"target folders 'a' (skills) and 'b' (skills) are the same folder, or one is inside the other, " +
		"once links are resolved"}
	refused("b", "a", apart, "skills:a,skills:b")                       // a link to a folder that does not exist yet
	refused("b", filepath.Join("a", "sub"), apart, "skills:a,skills:b") // into one
	e.mkdir(filepath.Join(project, "a"))
	refused("b", "a", apart, "skills:a,skills:b") // a link to another
	refused("b", filepath.Join("..", "outside"), []string{"leads outside"}, "skills:a,skills:b")
	refused("b", filepath.Join(".aiplam", "x"), []string{"lies inside .aiplam"}, "skills:a,skills:b")
	// The same with the links aiplam makes to folders: on Windows, directory junctions (to a folder that exists, or
	// not yet), and a loop of them.
	junction := func(link, target string) {
		t.Helper()
		if err := fsutil.CreateLink(filepath.Join(project, link), filepath.Join(project, target)); err != nil {
			t.Fatal(err)
		}
	}
	junction("b", "a")
	e.mustFail(ExitFailure, apart, "init", project, "-f", "skills:a,skills:b")
	junction("c", "future")
	e.mustFail(ExitFailure, []string{"target folders 'future' (skills) and 'c' (skills) are the same folder"}, "init",
		project, "-f", "skills:future,skills:c")
	junction("d", "e")
	junction("e", "d")
	e.mustFail(ExitFailure, []string{"'d/x'"}, "init", project, "-f", "skills:a,skills:d/x")
	if config.ProfileExists(project, "default") {
		t.Fatal("a profile was created")
	}
	for _, link := range []string{"b", "c", "d", "e"} {
		if err := fsutil.RemoveLink(filepath.Join(project, link)); err != nil {
			t.Fatal(err)
		}
	}
	if folds := filepath.Join(e.root, "CaseProbe"); os.WriteFile(folds, nil, 0o644) == nil {
		if _, err := os.Stat(filepath.Join(e.root, "caseprobe")); err == nil {
			e.mustFail(ExitFailure, []string{"target folders 'a' (skills) and 'A/x' (skills) are the same folder, or " +
				"one is inside the other"}, "init", project, "-f", "skills:a,skills:A/x")
		}
	}

	// Loaded from a file edited by hand.
	e.mustRun(ExitOK, "init", project, "-f", "skills:a,skills:c")
	e.app.Cwd = project
	e.mustRun(ExitOK, "status")
	if err := symlink(t, "a", filepath.Join(project, "c")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"target folders 'a' (skills) and 'c' (skills) are the same folder"}, "status")
	if err := os.Remove(filepath.Join(project, "c")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "outside"), filepath.Join(project, "c")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"'c'", "leads outside"}, "status")
	if err := os.Remove(filepath.Join(project, "c")); err != nil {
		t.Fatal(err)
	}
	e.writeProfile(project, "default", "name: default\nagent: claude\ntargets:\n  skills: [a, c]\nplaybooks: []\n")
	e.mustFail(ExitFailure, []string{"kind 'skills' has several target folders, which only a custom profile can have"},
		"status")
}

// TestLinkMadeRedirectsOtherPlaybooksLink checks the same as TestLinkMadeRedirectsKeptSource for a link of another
// playbook, which the command neither makes nor keeps: a link made for one playbook leads another's (here, with the
// managed folder inside that other playbook's folder) outside that playbook's folder.
func TestLinkMadeRedirectsOtherPlaybooksLink(t *testing.T) {
	e := newEnv(t)
	other := e.mkdir(filepath.Join(e.root, "other"))
	managed := e.mkdir(filepath.Join(other, "m"))
	if err := symlink(t, filepath.Join("..", "m", ".agents", "skills", "x-b", "inner"),
		filepath.Join(e.mkdir(filepath.Join(other, "skills")), "y-a")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "init", managed, "-a", "standard")
	e.app.Cwd = managed
	e.mustRun(ExitOK, "add", "y", other)
	kept := filepath.Join(managed, ".agents", "skills", "y-a")
	pb := e.mkdir(filepath.Join(e.root, "pb", "skills", "x-b"))
	if err := symlink(t, e.file("outside.md"), filepath.Join(pb, "inner")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"now leads outside", "undone"}, "add", "x", filepath.Join(e.root, "pb"))
	e.assertMissing(filepath.Join(managed, ".agents", "skills", "x-b"))
	if _, err := os.Lstat(kept); err != nil {
		t.Fatalf("the other playbook's link is gone: %v", err)
	}
}

// TestDisableProfileWithOverlappingTargets checks that a profile whose target folders overlap once links are resolved,
// which earlier versions accepted, can still be disabled and removed, with its links: it is refused for anything
// else.
func TestDisableProfileWithOverlappingTargets(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	pb := e.playbook("pb", "x-s")
	e.file("pb/rules/x-r.md")
	e.mustRun(ExitOK, "init", project, "-f", "skills:a,rules:b", "-p", "one,two")
	e.app.Cwd = project
	e.mustRun(ExitOK, "add", "x", pb, "-p", "one")
	// As earlier versions left it: the rules folder a link to the skills one, and the links made in it.
	if err := os.RemoveAll(filepath.Join(project, "b")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, "a", filepath.Join(project, "b")); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.CreateLink(filepath.Join(project, "a", "x-r.md"), filepath.Join(pb, "rules", "x-r.md")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"are the same folder, or one is inside the other"}, "status")
	_, errOut := e.mustRun(ExitOK, "profile", "disable", "one")
	if !contains(errOut, "its links are removed all the same") {
		t.Fatalf("disable:\n%s", errOut)
	}
	for _, link := range []string{"x-s", "x-r.md"} {
		e.assertMissing(filepath.Join(project, "a", link))
	}
	e.mustRun(ExitOK, "profile", "remove", "two")
	if config.ProfileExists(project, "two") {
		t.Fatal("profile two was not removed")
	}
}

// TestSwitchReplacesLinksNotOwned checks that a switch to a profile that maps another folder of the same playbook, with
// links to the same artifacts, leaves the new profile's own links, not those of the one before.
func TestSwitchReplacesLinksNotOwned(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	pb := e.mkdir(filepath.Join(project, "pb"))
	e.mkdir(filepath.Join(pb, "real", "x-s"))
	for _, dir := range []string{"a", "b"} {
		e.mkdir(filepath.Join(pb, dir))
		if err := symlink(t, filepath.Join("..", "real", "x-s"), filepath.Join(pb, dir, "x-s")); err != nil {
			t.Fatal(err)
		}
	}
	e.mustRun(ExitOK, "init", project, "-f", "skills:links", "-p", "one,two")
	e.app.Cwd = project
	e.mustRun(ExitOK, "profile", "switch", "one")
	e.mustRun(ExitOK, "add", "x", pb, "-f", "skills:a", "-p", "one")
	e.mustRun(ExitOK, "add", "x", pb, "-f", "skills:b", "-p", "two")
	e.mustRun(ExitOK, "profile", "switch", "two")
	out, _ := e.mustRun(ExitOK, "list")
	if !contains(out, "x-s") {
		t.Fatalf("list:\n%s", out)
	}
	e.mustRun(ExitOK, "status")
	e.mustRun(ExitOK, "profile", "disable", "two")
	e.assertMissing(filepath.Join(project, "links", "x-s"))
}

// TestRemovalKeepsOtherLinksReachable checks that a link to a folder is not removed when the target folder of a profile
// that stays enabled is reached through it, and that both can be removed together.
func TestRemovalKeepsOtherLinksReachable(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	inner := e.mkdir(filepath.Join(project, "x", "skills", "x-s", "inner"))
	e.mkdir(filepath.Join(project, "y", "skills", "y-s"))
	e.mustRun(ExitOK, "init", project, "-f", "skills:links", "-p", "one")
	e.app.Cwd = project
	e.mustRun(ExitOK, "add", "x", filepath.Join(project, "x"))
	e.mustRun(ExitOK, "profile", "add", "two", "-f", "skills:links/x-s/inner")
	e.mustRun(ExitOK, "add", "y", filepath.Join(project, "y"), "-p", "two")
	e.mustRun(ExitOK, "profile", "enable", "two")
	link := filepath.Join(project, "links", "x-s")
	e.mustFail(ExitFailure, []string{"would no longer be there", "undone"}, "profile", "disable", "one")
	e.assertLink(link, filepath.Join(project, "x", "skills", "x-s"))
	if got := e.enabled(project); !strings.Contains(got, "one") {
		t.Fatalf("enabled: %s", got)
	}
	e.mustRun(ExitOK, "status")
	e.mustRun(ExitOK, "profile", "disable", "one", "two")
	e.assertMissing(link)
	e.assertMissing(filepath.Join(inner, "y-s"))
}

// TestStatusReportsUnreadableTargets checks that status does not say that everything is up to date when it cannot read
// a target folder, of an enabled profile or not, and that it reports each one once.
func TestStatusReportsUnreadableTargets(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot read")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-f", "skills:a", "-p", "one")
	e.app.Cwd = project
	e.mustRun(ExitOK, "profile", "add", "two", "-f", "skills:b")
	e.mustRun(ExitOK, "status") // missing target folders are fine
	check := func(name string) {
		t.Helper()
		dir := e.mkdir(filepath.Join(project, name))
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o755)
		e.mustFail(ExitFailure, []string{"1 item(s) need attention"}, "status")
	}
	check("a")
	check("b")
	e.mustRun(ExitOK, "add", "x", e.playbook("pb", "x-s"))
	check("a") // planning fails too
}

// TestHintsQuoteIDs checks that the ids in suggested commands are quoted when they need it.
func TestHintsQuoteIDs(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	e.app.Cwd = project
	pb := e.playbook("my pb", "x-s")
	e.mustRun(ExitOK, "add", "x", pb)
	e.mustRun(ExitOK, "add", "x", e.playbook("other", "x-t"))
	if err := fsutil.RemoveLink(filepath.Join(project, ".agents", "skills", "x-s")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{`'aiplam update "x@my pb"' would link`}, "status")
	e.mustFail(ExitFailure, []string{`use 'aiplam update "x@my pb"'`}, "add", "x", pb)
}

// TestSourcesShownOncePerKind checks that a kind with several target folders shows its source once.
func TestSourcesShownOncePerKind(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-f", "skills:a", "-f", "skills:b")
	e.app.Cwd = project
	added, _ := e.mustRun(ExitOK, "add", "x", e.playbook("pb", "x-s"))
	shown, _ := e.mustRun(ExitOK, "profile", "show", "default")
	for _, out := range []string{added, shown} {
		if n := strings.Count(out, "format 'x-*'"); n != 1 {
			t.Fatalf("the source is shown %d times:\n%s", n, out)
		}
	}
}

// TestDanglingConfigurationLinks checks that configuration files that are links leading nowhere are reported as such,
// not as missing.
func TestDanglingConfigurationLinks(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	e.app.Cwd = project
	for _, file := range []string{config.ProfileFile(project, "default"), config.ConfigFile(project)} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, "nowhere", file); err != nil {
			t.Fatal(err)
		}
		msgs := []string{filepath.Base(file), "it is a link that leads nowhere"}
		e.mustFail(ExitFailure, msgs, "status")
		code := ExitFailure
		if file == config.ProfileFile(project, "default") {
			code = ExitOK // what is linked is known: a warning
		}
		e.mustFail(code, msgs, "list")
	}
}

// needFileLinks skips the test where links to files cannot be created (Windows without developer mode or administrator
// rights).
func needFileLinks(t *testing.T) {
	t.Helper()
	if !fsutil.FileLinksAllowed() {
		t.Skip("links to files need developer mode or administrator rights on Windows")
	}
}

// snapshot returns everything in dir: each file with its content, each link with where it leads, and each folder.
func (e *env) snapshot(dir string) string {
	e.t.Helper()
	var b strings.Builder
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			e.t.Fatal(err)
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			state, target, err := fsutil.Inspect(path)
			switch {
			case err != nil:
				e.t.Fatal(err)
			case state == fsutil.Link:
				fmt.Fprintf(&b, "%s -> %s\n", path, target)
			case entry.IsDir():
				fmt.Fprintf(&b, "%s/\n", path)
				walk(path)
			case entry.Name() == lockName: // locked or not, it cannot always be read on Windows
			default:
				data, err := os.ReadFile(path)
				if err != nil {
					e.t.Fatal(err)
				}
				fmt.Fprintf(&b, "%s: %q\n", path, data)
			}
		}
	}
	walk(dir)
	return b.String()
}

// TestFailedSavesAreUndone checks that, when the configuration cannot be saved once the links were changed, everything
// is left as it was: the links, the folders made or removed for them, and the profiles already saved.
func TestFailedSavesAreUndone(t *testing.T) {
	const undone = "the link changes were undone and "
	const notRegistered, registered = "the playbook was not registered", "the playbook is still registered"
	const notChanged = undone + "the enabled profiles were not changed"
	for _, c := range []struct {
		name, fails, msg string // fails is the profile that cannot be saved, or the configuration when empty
		args             []string
	}{
		{"add", "a", undone + notRegistered, []string{"add", "n", "N", "-p", "a"}},
		{"add to two", "b", undone + notRegistered, []string{"add", "n", "N", "-p", "a,b"}},
		{"add, not enabled", "c", notRegistered, []string{"add", "n", "N", "-p", "c"}},
		{"remove", "a", undone + registered, []string{"remove", "x", "-p", "a"}},
		{"add, enabled profiles", "", undone + notRegistered, []string{"add", "n", "N", "-p", "a,b"}},
		{"remove, enabled profiles", "", undone + registered, []string{"remove", "x", "-p", "a,b"}},
		{"remove from two", "b", undone + registered, []string{"remove", "x", "-p", "a,b"}},
		{"remove, not enabled", "c", registered, []string{"remove", "x", "-p", "c"}},
		{"enable", "", notChanged, []string{"profile", "enable", "c"}},
		{"disable", "", notChanged, []string{"profile", "disable", "b"}},
		{"switch", "", notChanged, []string{"profile", "switch", "c"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			project := e.mkdir(filepath.Join(e.root, "project"))
			e.mustRun(ExitOK, "init", project, "-f", "skills:a/skills", "-p", "a")
			e.app.Cwd = project
			e.mustRun(ExitOK, "profile", "add", "b", "-f", "skills:b/skills")
			e.mustRun(ExitOK, "profile", "add", "c", "-f", "skills:c/skills")
			e.mustRun(ExitOK, "profile", "enable", "b")
			e.mustRun(ExitOK, "add", "x", e.playbook("X", "x-1"), "-p", "a,b,c")
			newPlaybook := e.playbook("N", "n-1", "n-2")
			for i, arg := range c.args {
				if arg == "N" {
					c.args[i] = newPlaybook
				}
			}
			before := e.snapshot(project)

			// A folder where the temporary file of the save must go makes it fail.
			file := config.ConfigFile(project)
			if c.fails != "" {
				file = config.ProfileFile(project, c.fails)
			}
			blocked := filepath.Join(config.Dir(project), fmt.Sprintf("%s.%d.tmp", filepath.Base(file), os.Getpid()))
			e.mkdir(filepath.Join(blocked, "x"))
			e.mustFail(ExitFailure, []string{c.msg}, c.args...)
			if err := os.RemoveAll(blocked); err != nil {
				t.Fatal(err)
			}
			if after := e.snapshot(project); after != before {
				t.Errorf("not as it was. Before:\n%s\nafter:\n%s", before, after)
			}

			// Nothing else was in the way.
			e.mustRun(ExitOK, c.args...)
			if after := e.snapshot(project); after == before {
				t.Error("the command changes nothing")
			}
			e.mustRun(ExitOK, "status")
		})
	}
}

// TestSelectPlaybook checks which registered playbook update and remove act on, for each way to designate one, and that
// nothing is changed when it designates none, or several.
func TestSelectPlaybook(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	p1, p2 := e.playbook("p1", "x-a", "y-c"), e.playbook("p2", "x-b")
	other := e.mkdir(filepath.Join(e.root, "other"))
	e.mustRun(ExitOK, "add", "x", p1)
	e.mustRun(ExitOK, "add", "x", p2)
	e.mustRun(ExitOK, "add", "y", p1)
	for _, dir := range []string{p1, p2} {
		e.skill(filepath.Join(dir, "skills"), "x-new-"+filepath.Base(dir))
	}
	e.skill(filepath.Join(p1, "skills"), "y-new")
	before := e.snapshot(e.home)
	for _, command := range []string{"update", "remove"} {
		for _, c := range []struct {
			args []string
			msg  string
		}{
			{[]string{"x"}, "several playbooks of profile 'default' match 'x' (x@p1, x@p2); give an id"},
			{[]string{p1}, "are registered for playbook folder"},
			{[]string{"z"}, "no playbook of profile 'default' is registered with name, id or playbook folder 'z'"},
			{[]string{"x@p3"}, "is registered with name, id or playbook folder 'x@p3'"},
			{[]string{other}, "is registered with name, id or playbook folder"},
			{[]string{"x", other}, "no playbook of profile 'default' named 'x' is registered for playbook folder"},
			{[]string{"y", p2}, "no playbook of profile 'default' named 'y' is registered for playbook folder"},
			{[]string{"x@p1", p1}, "no playbook of profile 'default' named 'x@p1' is registered"},
		} {
			e.mustFail(ExitFailure, []string{c.msg}, append([]string{command, "-u"}, c.args...)...)
		}
		e.mustFail(ExitUsage, []string{"too many arguments"}, command, "-u", "x", p1, p2)
	}
	e.mustFail(ExitUsage, []string{"remove needs a name, id or playbook folder"}, "remove", "-u")
	e.app.Cwd = p1
	e.mustFail(ExitFailure, []string{"several playbooks of profile 'default' are registered for the current folder " +
		"(x@p1, y)"}, "update", "-u")
	e.app.Cwd = other
	e.mustFail(ExitFailure, []string{"no playbook of profile 'default' is registered for the current folder"}, "update",
		"-u")
	if after := e.snapshot(e.home); after != before {
		t.Fatalf("something changed. Before:\n%s\nafter:\n%s", before, after)
	}

	// Each one is updated, and removed, alone.
	linked := func() string {
		entries, err := os.ReadDir(e.homeSkills())
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, " ")
	}
	e.app.Cwd = p2
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"update", "x", p2}, "x-a x-b x-new-p2 y-c"},
		{[]string{"update", "y", "../p1"}, "x-a x-b x-new-p2 y-c y-new"},
		{[]string{"update", "x@p1"}, "x-a x-b x-new-p1 x-new-p2 y-c y-new"},
		{[]string{"remove", "x", p1}, "x-b x-new-p2 y-c y-new"},
		{[]string{"update", "x"}, "x-b x-new-p2 y-c y-new"}, // now the only one with that name
		{[]string{"update"}, "x-b x-new-p2 y-c y-new"},
		{[]string{"remove", p1}, "x-b x-new-p2"}, // and the only one with that folder
	} {
		e.mustRun(ExitOK, append(c.args, "-u")...)
		if got := linked(); got != c.want {
			t.Fatalf("%v: linked %q, want %q", c.args, got, c.want)
		}
	}
	e.mustRun(ExitOK, "remove", "x", ".", "-u")
	e.assertMissing(e.homeSkills())
	if n := len(e.profile(e.home, "default").Playbooks); n != 0 {
		t.Fatalf("%d playbooks registered", n)
	}
}
