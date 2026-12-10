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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
)

// sharedProject creates a project with two profiles, a (enabled, with playbook x, whose skills are x-1 and x-2) and b
// (not enabled, without playbooks), and makes it the current folder.
func sharedProject(t *testing.T) (e *env, project, pb string) {
	e = newEnv(t)
	project = e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-f", "skills:a/skills", "-p", "a")
	e.app.Cwd = project
	e.mustRun(ExitOK, "profile", "add", "b", "-f", "skills:b/skills")
	pb = e.playbook("X", "x-1", "x-2")
	e.mustRun(ExitOK, "add", "x", pb, "-p", "a")
	return e, project, pb
}

const profileA = "name: a\nagent: custom\ntargets:\n  skills: a/skills\n"

// edit replaces what a profile says, by hand, keeping its playbook x.
func (e *env) edit(project, targets string) {
	e.t.Helper()
	e.writeProfile(project, "a", "# edited\nname: a\nagent: custom\ntargets:\n"+targets+
		"playbooks:\n  - name: x\n    folder: ../X\n")
}

// legacy turns the configuration into that of version 1.1, with the profiles enabled.
func (e *env) legacy(managed, enabled string) {
	e.t.Helper()
	if err := os.RemoveAll(config.LocalDir(managed)); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(config.LegacyFile(managed), []byte("enabled: ["+enabled+"]\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// TestNewClone checks that a managed folder with profiles only (as in a new clone) has none enabled, and is usable.
func TestNewClone(t *testing.T) {
	e, project, pb := sharedProject(t)
	e.mustRun(ExitOK, "profile", "disable", "a")
	if err := os.RemoveAll(config.LocalDir(project)); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitOK, []string{"enabled profiles: none", "Everything is up to date.",
		"No profile is enabled: enable one with 'aiplam profile enable <profile>'"}, "status")
	e.mustRun(ExitOK, "list")
	e.mustFail(ExitOK, []string{"No profile is enabled"}, "profile", "list")
	e.mustFail(ExitFailure, []string{"already a managed folder: it has profiles ('a', 'b')"}, "init", project, "-a", "claude")
	if exists(config.LocalDir(project)) {
		t.Fatal("the local folder was created without need")
	}
	e.mustRun(ExitOK, "profile", "enable", "a")
	e.assertLink(filepath.Join(project, "a", "skills", "x-1"), filepath.Join(pb, "skills", "x-1"))
	if e.enabled(project) != "a" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
}

// TestChangedProfile checks what each command does when the file of an enabled profile changed since it was enabled.
func TestChangedProfile(t *testing.T) {
	e, project, pb := sharedProject(t)
	link := func(dir, name string) string { return filepath.Join(project, dir, "skills", name) }

	// Written differently, but saying the same: not a change.
	e.edit(project, "  skills: a/skills\n")
	_, errOut := e.mustRun(ExitOK, "status")
	if contains(errOut, "has changed") {
		t.Fatalf("unexpected warning: %s", errOut)
	}

	e.edit(project, "  skills: c/skills\n")
	const advice = "run 'aiplam profile enable a'"
	before := e.snapshot(project)
	e.mustFail(ExitFailure, []string{"profile 'a' has changed", advice, "1 item(s) need attention"}, "status")
	for _, args := range [][]string{{"list"}, {"profile", "list"}, {"profile", "show", "a"}, {"profile", "show", "b"}} {
		e.mustFail(ExitOK, []string{"WARNING: profile 'a' has changed", advice}, args...)
	}
	n := e.playbook("N", "n-1")
	for _, args := range [][]string{{"add", "n", n}, {"update", "x"}, {"remove", "x"}, {"add", "n", n, "-p", "a,b"}} {
		e.mustFail(ExitFailure, []string{"ERROR: profile 'a' has changed", advice}, args...)
	}
	if after := e.snapshot(project); after != before {
		t.Fatalf("changed. Before:\n%s\nafter:\n%s", before, after)
	}
	// Other profiles can be used meanwhile, with a warning.
	e.mustFail(ExitOK, []string{"WARNING: profile 'a' has changed"}, "add", "n", n, "-p", "b")
	e.mustFail(ExitOK, []string{"WARNING: profile 'a' has changed"}, "profile", "enable", "b")
	e.assertLink(link("b", "n-1"), filepath.Join(n, "skills", "n-1"))
	e.assertLink(link("a", "x-1"), filepath.Join(pb, "skills", "x-1"))

	out, errOut := e.mustRun(ExitOK, "profile", "enable", "a")
	if !contains(out, "Enabling again 'a'") || !contains(out, "(profile changed)") ||
		!contains(out, "Enabled profiles: 'a', 'b'.") || contains(errOut, "has changed") {
		t.Fatalf("unexpected output:\n%s%s", out, errOut)
	}
	e.assertMissing(link("a", "x-1"))
	e.assertLink(link("c", "x-1"), filepath.Join(pb, "skills", "x-1"))
	e.mustRun(ExitOK, "status")
	e.mustFail(ExitOK, []string{"already enabled"}, "profile", "enable", "a")

	// By switching to it, too; and disabling goes by what is linked, not by the file.
	e.edit(project, "  skills: a/skills\n")
	e.mustFail(ExitOK, []string{"Disabling 'b'; enabling again 'a'"}, "profile", "switch", "a")
	e.assertLink(link("a", "x-1"), filepath.Join(pb, "skills", "x-1"))
	e.assertMissing(link("c", "x-1"))
	e.assertMissing(link("b", "n-1"))
	e.edit(project, "  skills: c/skills\n")
	e.mustRun(ExitOK, "profile", "switch", "b")
	e.assertMissing(link("a", "x-1"))
	e.assertMissing(link("c", "x-1"))
	e.mustRun(ExitOK, "profile", "enable", "a")
	e.edit(project, "  skills: a/skills\n")
	e.mustRun(ExitOK, "profile", "disable", "a")
	e.assertMissing(link("c", "x-1"))
	e.mustRun(ExitOK, "status")
}

// TestEnableAgainChangesOnlyWhatDiffers checks that the links that stay the same are not made again.
func TestEnableAgainChangesOnlyWhatDiffers(t *testing.T) {
	e, project, pb := sharedProject(t)
	e.skill(filepath.Join(pb, "more"), "x-3")
	e.writeProfile(project, "a", profileA+"  more: m\nplaybooks:\n  - name: x\n    folder: ../X\n")
	out, _ := e.mustRun(ExitOK, "profile", "enable", "a")
	if contains(out, "x-1") || !contains(out, "x-3") {
		t.Fatalf("unexpected changes:\n%s", out)
	}
	e.assertLink(filepath.Join(project, "a", "skills", "x-1"), filepath.Join(pb, "skills", "x-1"))
	// The folder of the playbook changed: every link is replaced, in place.
	if err := os.Rename(pb, pb+"2"); err != nil {
		t.Fatal(err)
	}
	e.writeProfile(project, "a", profileA+"playbooks:\n  - name: x\n    folder: ../X2\n")
	e.mustRun(ExitOK, "profile", "enable", "a")
	e.assertLink(filepath.Join(project, "a", "skills", "x-1"), filepath.Join(pb+"2", "skills", "x-1"))
	e.assertMissing(filepath.Join(project, "m"))
	e.mustRun(ExitOK, "status")
}

// TestEnableAgainIsAllOrNothing checks that a change that cannot be applied leaves what was linked, and enabled, as it
// was.
func TestEnableAgainIsAllOrNothing(t *testing.T) {
	for name, c := range map[string]struct{ targets, msg string }{
		"collision":        {"  skills: c/skills\n", "is in the way"},
		"missing playbook": {"", "does not exist"},
		"broken file":      {"  skills: ../out\n", "cannot contain '..'"},
	} {
		t.Run(name, func(t *testing.T) {
			e, project, pb := sharedProject(t)
			e.file("project/c/skills/x-2")
			if c.targets == "" {
				e.writeProfile(project, "a", profileA+"playbooks:\n  - name: x\n    folder: ../gone\n")
			} else {
				e.edit(project, c.targets)
			}
			before := e.snapshot(project)
			for _, args := range [][]string{{"profile", "enable", "a"}, {"profile", "switch", "a", "b"}} {
				e.mustFail(ExitFailure, []string{c.msg}, args...)
			}
			if after := e.snapshot(project); after != before {
				t.Fatalf("changed. Before:\n%s\nafter:\n%s", before, after)
			}
			e.assertLink(filepath.Join(project, "a", "skills", "x-1"), filepath.Join(pb, "skills", "x-1"))
			e.mustRun(ExitOK, "profile", "disable", "a")
			e.assertMissing(filepath.Join(project, "a"))
		})
	}
}

// TestMissingProfileFile checks that an enabled profile whose file is gone can only be disabled.
func TestMissingProfileFile(t *testing.T) {
	e, project, _ := sharedProject(t)
	if err := os.Remove(config.ProfileFile(project, "a")); err != nil {
		t.Fatal(err)
	}
	const advice = "'aiplam profile disable a' removes them"
	e.mustFail(ExitFailure, []string{advice, "1 item(s)"}, "status")
	e.mustFail(ExitOK, []string{advice, "x-1"}, "list")
	e.mustFail(ExitFailure, []string{advice}, "update", "x")
	for _, command := range []string{"enable", "switch", "show", "remove"} {
		e.mustFail(ExitFailure, []string{advice}, "profile", command, "a")
	}
	e.mustFail(ExitOK, []string{"* a ", "its file is missing", advice}, "profile", "list")
	for _, name := range []string{"a", "A"} {
		e.mustFail(ExitFailure, []string{"is still enabled", "'aiplam profile disable a'"}, "profile", "add", name, "-f",
			"skills:z")
	}
	e.mustRun(ExitOK, "profile", "disable", "a")
	e.assertMissing(filepath.Join(project, "a"))
	e.mustRun(ExitOK, "status")
	e.mustRun(ExitOK, "profile", "add", "a", "-f", "skills:z")
}

// TestInvalidEnabledProfiles checks that a file of enabled profiles that is not valid stops every command, changing
// nothing.
func TestInvalidEnabledProfiles(t *testing.T) {
	e, project, _ := sharedProject(t)
	for content, msg := range map[string]string{
		"profiles: x\n":    "enabled-profiles.yaml",
		"profiles:\n  -\n": "is not a valid profile name",
		"profiles:\n  - name: a\n    agent: custom\n    targets:\n      skills: ../out\n": "cannot contain '..'",
	} {
		if err := os.WriteFile(config.EnabledFile(project), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		before := e.snapshot(project)
		for _, args := range [][]string{{"status"}, {"list"}, {"update", "x"}, {"profile", "disable", "a"}} {
			e.mustFail(ExitFailure, []string{msg, "by hand"}, args...)
		}
		if after := e.snapshot(project); after != before {
			t.Fatalf("%q: changed", content)
		}
	}
}

// TestLocalFolderLeadingOutside checks that nothing is written through a local folder that leads outside.
func TestLocalFolderLeadingOutside(t *testing.T) {
	e, project, _ := sharedProject(t)
	outside := e.mkdir(filepath.Join(e.root, "outside"))
	if err := os.RemoveAll(config.LocalDir(project)); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.CreateLink(config.LocalDir(project), outside); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"leads outside"}, "profile", "enable", "b")
	if items, _ := os.ReadDir(outside); len(items) > 0 {
		t.Fatal("something was written outside")
	}
}

// TestMoveFromVersion11 checks how the enabled profiles of earlier versions are moved to their own file.
func TestMoveFromVersion11(t *testing.T) {
	// Any command that takes the lock moves them, even when it then fails; those that only read do not.
	e, project, pb := sharedProject(t)
	e.legacy(project, "a")
	for _, args := range [][]string{{"status"}, {"list"}} {
		e.mustRun(ExitOK, args...)
		if !exists(config.LegacyFile(project)) || exists(config.LocalDir(project)) {
			t.Fatalf("%v moved the enabled profiles", args)
		}
	}
	e.mustFail(ExitFailure, []string{"already a managed folder"}, "init", project, "-a", "claude")
	e.mustRun(ExitOK, "profile", "list")
	if exists(config.LegacyFile(project)) || e.enabled(project) != "a" {
		t.Fatalf("not moved; enabled: %s", e.enabled(project))
	}
	e.assertLink(filepath.Join(project, "a", "skills", "x-1"), filepath.Join(pb, "skills", "x-1"))

	// Once moved, a file of earlier versions (pulled, for example) is ignored, and goes with the next change.
	if err := os.WriteFile(config.LegacyFile(project), []byte("enabled: [b]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e.enabled(project) != "a" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	e.mustRun(ExitOK, "profile", "disable", "a")
	if exists(config.LegacyFile(project)) || e.enabled(project) != "" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}

	// Profiles whose files are missing are left out, with a warning.
	e.mustRun(ExitOK, "profile", "enable", "a", "b")
	e.legacy(project, "a, gone")
	e.mustFail(ExitFailure, []string{"profile 'gone' is no longer enabled", "is missing"}, "status")
	out, _ := e.mustRun(ExitOK, "profile", "list")
	if !contains(out, "Moved the enabled profiles from ") {
		t.Fatalf("the move was not told:\n%s", out)
	}
	if e.enabled(project) != "a" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	if _, errOut := e.mustRun(ExitOK, "update", "x"); contains(errOut, "no longer enabled") {
		t.Fatalf("warned again: %s", errOut)
	}

	// A configuration of earlier versions that is not valid is not moved.
	e.legacy(project, "a, A")
	e.mustFail(ExitFailure, []string{"aiplam-config.yaml", "more than once"}, "update", "x")
	if !exists(config.LegacyFile(project)) {
		t.Fatal("removed")
	}
}

// TestMoveFromVersion11NeedsProfiles checks that nothing is moved while the file of an enabled profile cannot be used, so
// that its links are still its own once that is fixed.
func TestMoveFromVersion11NeedsProfiles(t *testing.T) {
	e, project, _ := sharedProject(t)
	good := e.profile(project, "a")
	e.legacy(project, "a, b")
	e.writeProfile(project, "a", "name: a\nagent: custom\ntargets:\n  skils a/skills\n")
	before := e.snapshot(project)
	for _, args := range [][]string{{"status"}, {"list"}, {"profile", "list"}, {"update", "x"}, {"profile", "disable", "a"},
		{"profile", "disable", "b"}, {"profile", "remove", "a"}} {
		e.mustFail(ExitFailure, []string{"a.yaml", "fix it by hand", "aiplam-config.yaml"}, args...)
	}
	if after := e.snapshot(project); after != before {
		t.Fatalf("changed. Before:\n%s\nafter:\n%s", before, after)
	}
	if err := config.SaveProfile(project, good); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "profile", "list")
	if e.enabled(project) != "a,b" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	e.mustRun(ExitOK, "status")
	e.mustRun(ExitOK, "profile", "disable", "a")
	e.assertMissing(filepath.Join(project, "a"))
}

// TestLocalFolderNotAFolder checks that what is in the place of the local folder and is not one, also a link that leads
// nowhere, is told by its own name, instead of taking it for no profile being enabled; and that the configuration of an
// earlier version is left as it is then.
func TestLocalFolderNotAFolder(t *testing.T) {
	for _, what := range []string{"file", "broken link"} {
		for _, legacy := range []bool{false, true} {
			e, project, _ := sharedProject(t)
			if legacy {
				e.legacy(project, "a")
			} else if err := os.RemoveAll(config.LocalDir(project)); err != nil {
				t.Fatal(err)
			}
			msg := "is not a folder"
			if what == "file" {
				e.file("project/.aiplam/.local")
			} else {
				msg = "is a link that leads nowhere"
				if err := symlink(t, filepath.Join("..", "gone"), config.LocalDir(project)); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"status"}, {"list"}, {"profile", "list"}, {"profile", "enable", "b"},
				{"update", "x"}} {
				code, out, errOut := e.run(args...)
				if code != ExitFailure || !contains(errOut, ".local' "+msg) ||
					!contains(errOut, ".local is a folder that can be read") || contains(errOut, "aiplam-config.yaml") ||
					contains(errOut, "remove it by hand") {
					t.Fatalf("%s, %v: exit %d\n%s%s", what, args, code, out, errOut)
				}
			}
			if exists(config.LegacyFile(project)) != legacy || exists(filepath.Join(project, "gone")) {
				t.Fatalf("%s: the configuration changed", what)
			}
		}
	}
	// Nor does init write through it.
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mkdir(config.Dir(project))
	if err := symlink(t, filepath.Join("..", "gone"), config.LocalDir(project)); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"is a link that leads nowhere"}, "init", project, "-a", "standard")
	if exists(filepath.Join(project, "gone")) || exists(config.ProfileFile(project, "default")) {
		t.Fatal("init wrote something")
	}
}

// TestNamesDifferingInCase checks that profiles whose names differ only in case are never enabled together, on disks
// that distinguish case.
func TestNamesDifferingInCase(t *testing.T) {
	e, project, _ := sharedProject(t)
	if err := os.Remove(config.ProfileFile(project, "a")); err != nil {
		t.Fatal(err)
	}
	e.writeProfile(project, "A", "name: A\nagent: custom\ntargets:\n  skills: q/skills\nplaybooks: []\n")
	if config.SameProfile(project, "a", "A") || config.ProfileExists(project, "a") {
		t.Skip("the file system ignores case")
	}
	e.mustFail(ExitFailure, []string{"differ only in case", "'aiplam profile disable a'"}, "profile", "enable", "A")
	if e.enabled(project) != "a" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	e.mustRun(ExitOK, "profile", "switch", "A")
	e.assertMissing(filepath.Join(project, "a"))
	e.mustRun(ExitOK, "status")
}

// TestMoveFromVersion11Unfolded checks that a configuration moved whole to a dotfiles folder (with its lock file), whose
// files are linked back, can be saved once moved from version 1.1.
func TestMoveFromVersion11Unfolded(t *testing.T) {
	e, project, _ := sharedProject(t)
	e.legacy(project, "a")
	dotfiles := filepath.Join(project, "dotfiles")
	if err := os.Rename(config.Dir(project), dotfiles); err != nil {
		t.Fatal(err)
	}
	e.mkdir(config.Dir(project))
	for _, file := range []string{"a.yaml", "b.yaml", "aiplam-config.yaml"} {
		if err := symlink(t, filepath.Join("..", "dotfiles", file), filepath.Join(config.Dir(project), file)); err != nil {
			t.Fatal(err)
		}
	}
	n := e.playbook("N", "n-1")
	e.mustRun(ExitOK, "add", "n", n)
	e.mustRun(ExitOK, "remove", "n")
	if !fsutil.IsFile(filepath.Join(dotfiles, "aiplam-config.yaml")) || e.enabled(project) != "a" {
		t.Fatalf("enabled: %s", e.enabled(project))
	}
	e.mustRun(ExitOK, "status")
}

// TestStatusChecksNewDefinitionFolders checks that status reports the folders that keep a changed profile from being
// enabled again.
func TestStatusChecksNewDefinitionFolders(t *testing.T) {
	e, project, _ := sharedProject(t)
	e.writeProfile(project, "a", profileA+"playbooks:\n  - name: x\n    folder: ../gone\n")
	e.mustFail(ExitFailure, []string{"has changed", "does not exist", "cannot be enabled again", "2 item(s)",
		"or remove the playbook from "}, "status")
	e.mustFail(ExitFailure, []string{"or remove the playbook from "}, "profile", "enable", "a")
	e.mustFail(ExitOK, []string{"or remove the playbook from "}, "profile", "show", "a")
	e.file("project/c")
	e.edit(project, "  skills: c/skills\n")
	e.mustFail(ExitFailure, []string{"has changed", "is not a folder", "cannot be enabled again", "2 item(s)"}, "status")
}

// TestStatusChecksNewDefinition checks that status reports what is in the way of enabling a changed profile again.
func TestStatusChecksNewDefinition(t *testing.T) {
	e, project, pb := sharedProject(t)
	e.edit(project, "  skills: c/skills\n")
	e.mkdir(filepath.Join(project, "c", "skills"))
	link := filepath.Join(project, "c", "skills", "x-1")
	if err := fsutil.CreateLink(link, filepath.Join(pb, "skills", "x-1")); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"has changed", "c/skills/x-1 -> ", "remove it by hand", "2 item(s)"}, "status")

	// A command interrupted between saving the profile and the enabled profiles: its links are reported, too.
	e.edit(project, "  skills: a/skills\n")
	before, err := os.ReadFile(config.EnabledFile(project))
	if err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "add", "n", e.playbook("N", "n-1"))
	if err := os.WriteFile(config.EnabledFile(project), before, 0o644); err != nil {
		t.Fatal(err)
	}
	e.mustFail(ExitFailure, []string{"a/skills/n-1 -> ", "remove it by hand"}, "status")
	if err := fsutil.RemoveLink(filepath.Join(project, "a", "skills", "n-1")); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "profile", "enable", "a")
	if err := fsutil.RemoveLink(link); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "status")
}

// TestMoveFromVersion11Link checks that, when the file of earlier versions is a link, only the link goes.
func TestMoveFromVersion11Link(t *testing.T) {
	e, project, _ := sharedProject(t)
	e.legacy(project, "a")
	backing := filepath.Join(project, "config.yaml")
	if err := os.Rename(config.LegacyFile(project), backing); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, backing, config.LegacyFile(project)); err != nil {
		t.Fatal(err)
	}
	e.mustRun(ExitOK, "update", "x")
	if exists(config.LegacyFile(project)) || !fsutil.IsFile(backing) || e.enabled(project) != "a" {
		t.Fatal("the link was not removed, or its file was, or the enabled profiles were not moved")
	}
}

// TestEnabledProfilesIgnoredByGit checks that git does not see the local folder.
func TestEnabledProfilesIgnoredByGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	e, project, _ := sharedProject(t)
	e.git(project, "init", "-q")
	data, err := exec.Command("git", "-C", project, "status", "--porcelain", "-uall").Output()
	if out := string(data); err != nil || strings.Contains(out, ".local") || !strings.Contains(out, ".aiplam/a.yaml") {
		t.Fatalf("git status: %v\n%s", err, out)
	}
}
