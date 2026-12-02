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

package playbook

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
)

// sandbox is a managed folder with a playbook folder "pb" next to it.
type sandbox struct {
	t       *testing.T
	root    string
	managed string
	pb      string
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	root := fsutil.Canonical(t.TempDir())
	return &sandbox{t: t, root: root, managed: filepath.Join(root, "m"), pb: filepath.Join(root, "pb")}
}

// file creates a file (and its folders) at a path relative to the root.
func (s *sandbox) file(rel string) string {
	s.t.Helper()
	path := filepath.Join(s.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	return path
}

// skill creates a skill folder in the playbook's skills/ folder.
func (s *sandbox) skill(name string) string {
	s.t.Helper()
	return filepath.Dir(s.file("pb/skills/" + name + "/SKILL.md"))
}

// group builds a profile's group, with targets skills (in .agents/skills) and subagents (in .claude/agents), and the
// given playbooks.
func (s *sandbox) group(profile string, playbooks ...config.Playbook) Group {
	g := Group{Profile: profile, Entries: Entries(profile, playbooks, s.managed)}
	for _, t := range []config.Target{{Kind: "skills", Folder: ".agents/skills"},
		{Kind: "subagents", Folder: ".claude/agents"}} {
		dir, stop, _ := config.TargetDir(s.managed, t.Folder, "")
		g.Targets = append(g.Targets, Target{Kind: t.Kind, Folder: t.Folder, Dir: dir, Stop: stop})
	}
	return g
}

// pb returns a playbook registered for the sandbox's playbook folder.
func pb(name string, mappings map[string]config.Mapping) config.Playbook {
	return config.Playbook{Name: name, Folder: "../pb", Mappings: mappings}
}

// scopeOf returns the scope of every playbook of groups.
func scopeOf(groups ...Group) map[Key]bool {
	scope := map[Key]bool{}
	for _, g := range groups {
		for _, e := range g.Entries {
			scope[e.Key()] = true
		}
	}
	return scope
}

// actions describes the actions of a plan of a kind: "name,name".
func actions(plan Plan, kind ActionKind) string {
	var names []string
	for _, a := range plan.Actions {
		if a.Kind == kind {
			names = append(names, a.Name)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func (s *sandbox) link(rel string) string { return filepath.Join(s.managed, filepath.FromSlash(rel)) }

func (s *sandbox) transition(from, to []Group, scope map[Key]bool) Plan {
	s.t.Helper()
	plan, err := Transition(from, to, scope)
	if err != nil {
		s.t.Fatal(err)
	}
	return plan
}

func (s *sandbox) apply(plan Plan) {
	s.t.Helper()
	if err := Apply(plan, nil); err != nil {
		s.t.Fatal(err)
	}
}

func TestEntriesIDs(t *testing.T) {
	entries := Entries("p", []config.Playbook{{Name: "x", Folder: "a/pb"}, {Name: "x", Folder: "b/other"},
		{Name: "y", Folder: "a/pb"}}, "/m")
	if entries[0].ID != "x@pb" || entries[1].ID != "x@other" || entries[2].ID != "y" {
		t.Fatalf("ids: %s %s %s", entries[0].ID, entries[1].ID, entries[2].ID)
	}
	if entries[2].Label() != "y (profile 'p')" {
		t.Fatalf("label: %s", entries[2].Label())
	}
}

func TestItemsFormats(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	s.skill("x-b")
	s.skill("y-c")
	s.file("pb/skills/.x-hidden/SKILL.md")
	s.file("pb/skills/x-notes.txt") // a file matching the format: an artifact as well
	s.file("pb/agents/x-r.md")
	s.file("pb/agents/x-r.agent.md")
	s.file("pb/outside/x-out/SKILL.md")
	inside := filepath.Join(s.root, "pb", "outside", "x-out")
	if err := symlink(t, inside, filepath.Join(s.pb, "skills", "x-in")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.root, "elsewhere", "x-far"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(s.root, "elsewhere", "x-far"),
		filepath.Join(s.pb, "skills", "x-far")); err != nil {
		t.Fatal(err)
	}
	// Names with control characters are never artifacts.
	if runtime.GOOS != "windows" { // where they cannot be file names
		s.skill("x-line\nbreak")
	}
	// A broken link counts as leading where it would lead once its target exists.
	if err := symlink(t, filepath.Join(s.root, "elsewhere", "x-later"),
		filepath.Join(s.pb, "skills", "x-later")); err != nil {
		t.Fatal(err)
	}
	names := func(e Entry, kind string) string {
		t.Helper()
		items, err := Items(e, kind)
		if err != nil {
			t.Fatal(err)
		}
		var n []string
		for _, it := range items {
			n = append(n, it.Name)
		}
		return strings.Join(n, ",")
	}
	g := s.group("p", pb("x", nil), pb("all", map[string]config.Mapping{"skills": {Folder: "skills", Format: "*"},
		"subagents": {Folder: "agents", Format: "*.agent.md"}}))
	x, all := g.Entries[0], g.Entries[1]
	// Hidden entries and links leading outside the playbook folder are never artifacts; links inside it are.
	if got := names(x, "skills"); got != "x-a,x-b,x-in,x-notes.txt" {
		t.Errorf("x skills: %s", got)
	}
	if got := names(x, "subagents"); got != "" { // the default subfolder, subagents/, does not exist
		t.Errorf("x subagents: %s", got)
	}
	if got := names(all, "skills"); got != "x-a,x-b,x-in,x-notes.txt,y-c" {
		t.Errorf("all skills: %s", got)
	}
	if got := names(all, "subagents"); got != "x-r.agent.md" {
		t.Errorf("all subagents: %s", got)
	}
	// Ownership: the link's name matches the format and it points into the playbook's folder for the kind.
	src := filepath.Join(s.pb, "skills", "x-a")
	if !x.Owns("skills", "x-a", src) || x.Owns("subagents", "x-a", src) || x.Owns("skills", "x-b", src) {
		t.Errorf("ownership")
	}
	if o := Owner(g.Entries, "skills", "y-c", filepath.Join(s.pb, "skills", "y-c")); o == nil || o.Name != "all" {
		t.Errorf("owner of y-c: %v", o)
	}
}

func TestTransitionAddUpdateRemove(t *testing.T) {
	needFileLinks(t)
	s := newSandbox(t)
	s.skill("x-a")
	s.skill("x-b")
	s.file("pb/subagents/x-r.md")
	none := s.group("p")
	with := s.group("p", pb("x", nil))
	scope := scopeOf(with)

	// Adding links everything; adding again is a no-op.
	plan := s.transition([]Group{none}, []Group{with}, scope)
	if got := actions(plan, Create); got != "x-a,x-b,x-r.md" || len(plan.Conflicts()) > 0 {
		t.Fatalf("add: %+v", plan)
	}
	s.apply(plan)
	plan = s.transition([]Group{with}, []Group{with}, scope)
	if actions(plan, Keep) != "x-a,x-b,x-r.md" || len(plan.Changes()) > 0 {
		t.Fatalf("update with no change: %+v", plan)
	}

	// Update: a new artifact, one gone and a hand-added file next to the links.
	s.skill("x-c")
	if err := os.RemoveAll(filepath.Join(s.pb, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	s.file("m/.agents/skills/x-mine")
	plan = s.transition([]Group{with}, []Group{with}, scope)
	if actions(plan, Create) != "x-c" || actions(plan, Remove) != "x-b" {
		t.Fatalf("update: %+v", plan)
	}
	for _, a := range plan.Actions {
		if a.Kind == Remove && a.Reason != "broken link: its artifact no longer exists" {
			t.Errorf("reason: %s", a.Reason)
		}
	}
	s.apply(plan)

	// Removing the playbook removes its links only, and the folders left empty up to the managed folder.
	plan = s.transition([]Group{with}, []Group{none}, scope)
	if actions(plan, Remove) != "x-a,x-c,x-r.md" || plan.Actions[0].Reason != "playbook removed" {
		t.Fatalf("remove: %+v", plan)
	}
	s.apply(plan)
	var removed []string
	Cleanup(plan, func(dir string) { removed = append(removed, dir) })
	if strings.Join(removed, " ") != s.link(".claude/agents")+" "+s.link(".claude") {
		t.Fatalf("cleanup removed %v", removed)
	}
	if _, err := os.Stat(s.link(".agents/skills/x-mine")); err != nil {
		t.Fatal("hand-added file removed")
	}
	if _, err := os.Stat(s.managed); err != nil {
		t.Fatal("the managed folder must never be removed")
	}
}

func TestTransitionConflicts(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	s.skill("x-b")
	s.skill("x-c")
	s.skill("x-data-d")
	before := s.group("p")

	// Something in the way: a file, a link to something else, and a link to the same artifact made by hand.
	s.file("m/.agents/skills/x-a")
	if err := symlink(t, filepath.Join(s.root, "elsewhere"), s.link(".agents/skills/x-b")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(s.pb, "skills", "x-c"), s.link(".agents/skills/x-c")); err != nil {
		t.Fatal(err)
	}
	after := s.group("p", pb("x", nil))
	plan := s.transition([]Group{before}, []Group{after}, scopeOf(after))
	causes := map[string]ConflictCause{}
	for _, c := range plan.Conflicts() {
		causes[c.Name] = c.Cause
	}
	if causes["x-a"] != NotLink || causes["x-b"] != OtherLink || causes["x-c"] != Exists || len(causes) != 3 {
		t.Fatalf("conflicts: %+v", plan.Conflicts())
	}
	if err := Apply(plan, nil); err == nil {
		t.Fatal("a plan with conflicts must not be applied")
	}
	for _, name := range []string{"x-a", "x-b", "x-c"} {
		if err := os.Remove(s.link(".agents/skills/" + name)); err != nil {
			t.Fatal(err)
		}
	}

	// Two playbooks of the same profile linking the same artifact (overlapping formats on the same folder).
	both := s.group("p", pb("x", nil), pb("x-data", nil))
	plan = s.transition([]Group{before}, []Group{both}, scopeOf(both))
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Name != "x-data-d" || plan.Conflicts()[0].Cause != Duplicate {
		t.Fatalf("duplicate: %+v", plan.Conflicts())
	}

	// The same link from two profiles, from different playbook names: a duplicate as well.
	p1 := s.group("p1", pb("x", nil))
	p2 := s.group("p2", pb("y", map[string]config.Mapping{"skills": {Folder: "skills", Format: "x-a"}}))
	plan = s.transition([]Group{p1}, []Group{p1, p2}, scopeOf(p2))
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Cause != Duplicate ||
		plan.Conflicts()[0].Others[0] != "x (profile 'p1')" {
		t.Fatalf("duplicate across profiles: %+v", plan.Conflicts())
	}

	// The same playbook in two profiles enabled together: one conflict, not one per artifact.
	q1, q2 := s.group("q1", pb("x", nil)), s.group("q2", pb("x", nil))
	plan = s.transition(nil, []Group{q1, q2}, scopeOf(q2))
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Cause != SamePlaybook || len(plan.Changes()) > 0 {
		t.Fatalf("same playbook: %+v", plan)
	}
	// Different formats do not help: the same playbook cannot be in two enabled profiles.
	q3 := s.group("q3", pb("x", map[string]config.Mapping{"skills": {Folder: "skills", Format: "nothing-*"}}))
	plan = s.transition(nil, []Group{q1, q3}, scopeOf(q3))
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Cause != SamePlaybook {
		t.Fatalf("same playbook, other format: %+v", plan)
	}
}

func TestTransitionSwitch(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	s.skill("x-b")
	s.skill("y-c")
	a := s.group("a", pb("x", nil))
	b := s.group("b", pb("x", map[string]config.Mapping{"skills": {Folder: "skills", Format: "x-a"}}),
		pb("y", nil))
	s.apply(s.transition(nil, []Group{a}, scopeOf(a)))

	// Enabling b besides a: the same playbook in both.
	plan := s.transition([]Group{a}, []Group{a, b}, scopeOf(b))
	if len(plan.Conflicts()) == 0 {
		t.Fatalf("enable: want a conflict")
	}
	// Switching from a to b: x-a moves from a to b (kept), x-b goes, y-c comes.
	plan = s.transition([]Group{a}, []Group{b}, scopeOf(a, b))
	if len(plan.Conflicts()) > 0 || actions(plan, Keep) != "x-a" || actions(plan, Remove) != "x-b" ||
		actions(plan, Create) != "y-c" {
		t.Fatalf("switch: %+v", plan)
	}
	for _, act := range plan.Actions {
		if act.Kind == Remove && act.Reason != "profile disabled" {
			t.Errorf("reason: %s", act.Reason)
		}
	}
	s.apply(plan)
	// Disabling b removes everything; playbooks out of scope are not touched (z's x-b is not linked).
	other := s.group("c", pb("z", map[string]config.Mapping{"skills": {Folder: "skills", Format: "x-b"}}))
	plan = s.transition([]Group{b, other}, []Group{other}, scopeOf(b))
	if actions(plan, Remove) != "x-a,y-c" || len(plan.Changes()) != 2 || len(plan.Conflicts()) > 0 {
		t.Fatalf("disable: %+v", plan)
	}
}

func TestCleanupStops(t *testing.T) {
	s := newSandbox(t)
	appData := filepath.Join(s.root, "appdata")
	link := filepath.Join(appData, "devin", "skills", "x-a")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	keep := s.file("m/.claude/keep.txt")
	plan := Plan{Actions: []Action{
		{Kind: Remove, Link: link, Stop: appData},
		{Kind: Remove, Link: s.link(".claude/skills/x-a"), Stop: s.managed},
	}}
	if err := os.MkdirAll(s.link(".claude/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	Cleanup(plan, nil)
	for _, gone := range []string{filepath.Join(appData, "devin"), s.link(".claude/skills")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s should have been removed", gone)
		}
	}
	for _, kept := range []string{appData, keep} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s should have been kept", kept)
		}
	}
}

func TestRevert(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	g := s.group("p", pb("x", nil))
	plan := s.transition(nil, []Group{g}, scopeOf(g))
	s.apply(plan)
	link := s.link(".agents/skills/x-a")
	if err := Revert(plan.Changes()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("the creation was not reverted")
	}
	if _, err := os.Lstat(s.link(".agents")); !os.IsNotExist(err) {
		t.Fatal("the folders made for the link were left")
	}
	removal := []Action{{Kind: Remove, Link: link, Source: filepath.Join(s.pb, "skills", "x-a")}}
	if err := Revert(removal); err != nil {
		t.Fatal(err)
	}
	if state, _, _ := fsutil.Inspect(link); state != fsutil.Link {
		t.Fatal("the removal was not reverted")
	}
}

func TestMetadataVersion(t *testing.T) {
	dir := t.TempDir()
	for i, c := range []struct{ content, want string }{
		{"---\nname: x\nmetadata:\n  version: \"1.0\"\n---\nBody\n", "1.0"},
		{"---\nname: x\nmetadata:\n  version: 1.0\n  author: me\n---\n", "1.0"}, // as written, not as a number
		{"\xef\xbb\xbf---\r\nmetadata:\r\n  version: 2.1.3\r\n---\r\n", "2.1.3"},
		{"---\nmetadata:\n  version: v3\n---", "v3"},
		{"---\nname: x\nversion: 1.0\n---\n", ""}, // not the Agent Skills field
		{"---\nmetadata:\n  version:\n---\n", ""},
		{"---\nmetadata:\n  version: [1, 2]\n---\n", ""},
		{"---\nmetadata: [\n---\n", ""}, // invalid YAML
		{"---\n---\n", ""},
		{"---\nmetadata:\n  version: 1.0\n", ""}, // unterminated
		{"metadata:\n  version: 1.0\n", ""},      // no frontmatter
		{"# Title\n\n---\nmetadata:\n  version: 1.0\n---\n", ""},
	} {
		file := filepath.Join(dir, fmt.Sprintf("SKILL%d.md", i))
		if err := os.WriteFile(file, []byte(c.content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := MetadataVersion(file); got != c.want {
			t.Errorf("%q: %q, want %q", c.content, got, c.want)
		}
	}
	if got := MetadataVersion(filepath.Join(dir, "missing.md")); got != "" {
		t.Errorf("missing file: %q", got)
	}
}

// TestSamePlaybookReportedOnce checks that the same playbook in two profiles is one conflict, even when both
// registrations are in scope (as when status plans every playbook at once).
func TestSamePlaybookReportedOnce(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	a, b := s.group("a", pb("x", nil)), s.group("b", pb("x", nil))
	plan := s.transition(nil, []Group{a, b}, scopeOf(a, b))
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Cause != SamePlaybook || len(plan.Changes()) > 0 {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestSkipFileLinks(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	s.file("pb/subagents/x-r.md")
	s.file("pb/subagents/x-s.md")
	s.file("pb/subagents/x-t.md")
	before := s.group("p")
	// Something in the way of a link to a file (x-s), and of a link to a folder (x-a, left out of the rest).
	s.file("m/.claude/agents/x-s.md")
	after := s.group("p", pb("x", nil))
	plan := s.transition([]Group{before}, []Group{after}, scopeOf(after))
	plan.SkipFileLinks()
	if got := actions(plan, Skip); got != "x-r.md,x-s.md,x-t.md" {
		t.Fatalf("skipped: %s", got)
	}
	if got := actions(plan, Create); got != "x-a" {
		t.Fatalf("created: %s", got)
	}
	if len(plan.Conflicts()) > 0 {
		t.Fatalf("conflicts: %+v", plan.Conflicts())
	}
	if err := Apply(plan, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(s.link(".claude/agents/x-r.md")); !os.IsNotExist(err) {
		t.Fatalf("a skipped link was created")
	}

	// A conflict between playbooks over a link to a file stays: it is in the configuration.
	both := s.group("p", pb("x", nil), pb("y", map[string]config.Mapping{"subagents": {Folder: "subagents",
		Format: "x-t.md"}}))
	plan = s.transition([]Group{after}, []Group{both}, scopeOf(both))
	plan.SkipFileLinks()
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Cause != Duplicate || plan.Conflicts()[0].Name != "x-t.md" {
		t.Fatalf("duplicate: %+v", plan.Conflicts())
	}

	// Something in the way of a link to a folder is still a conflict.
	s.file("m/.agents/skills/x-b")
	s.skill("x-b")
	plan = s.transition([]Group{after}, []Group{after}, scopeOf(after))
	plan.SkipFileLinks()
	if len(plan.Conflicts()) != 1 || plan.Conflicts()[0].Name != "x-b" || plan.Conflicts()[0].Cause != NotLink {
		t.Fatalf("folder in the way: %+v", plan.Conflicts())
	}
}

// TestItemsUnreadable checks that a playbook subfolder that cannot be read is an error, not an empty folder: its links
// must not be planned for removal.
func TestItemsUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions that the user cannot bypass")
	}
	s := newSandbox(t)
	s.file("pb/inner/skills/x-a/SKILL.md")
	g := s.group("p", pb("x", map[string]config.Mapping{"skills": {Folder: "inner/skills"}}))
	s.apply(s.transition(nil, []Group{g}, scopeOf(g)))
	inner := filepath.Join(s.pb, "inner")
	if err := os.Chmod(inner, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(inner, 0o755) })
	if plan, err := Transition([]Group{g}, []Group{g}, scopeOf(g)); err == nil {
		t.Errorf("Transition with an unreadable subfolder succeeded; removals: %q", actions(plan, Remove))
	}
	if err := os.Chmod(inner, 0o755); err != nil {
		t.Fatal(err)
	}

	// An artifact that is a link to a folder that cannot be read: an error, not an artifact gone.
	s.file("pb/private/x-b/SKILL.md")
	if err := symlink(t, filepath.Join("..", "..", "private", "x-b"), filepath.Join(inner, "skills", "x-b")); err != nil {
		t.Fatal(err)
	}
	s.apply(s.transition([]Group{g}, []Group{g}, scopeOf(g)))
	private := filepath.Join(s.pb, "private")
	if err := os.Chmod(private, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(private, 0o755) })
	if plan, err := Transition([]Group{g}, []Group{g}, scopeOf(g)); err == nil {
		t.Errorf("Transition with an unreadable artifact succeeded; removals: %q", actions(plan, Remove))
	}
	if err := os.Chmod(private, 0o755); err != nil {
		t.Fatal(err)
	}

	// A target folder whose entries cannot be inspected: an error, not links left behind.
	target := s.link(".agents/skills")
	if err := os.Chmod(target, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o755) })
	if plan, err := Transition([]Group{g}, nil, scopeOf(g)); err == nil {
		t.Errorf("Transition with links that cannot be inspected succeeded; removals: %q", actions(plan, Remove))
	}
}

// TestLinkedArtifacts checks that an artifact that is a link inside the playbook folder (to another name) is linked
// under its own name, and that its link then belongs to the playbook: kept by an update, removed with the playbook.
func TestLinkedArtifacts(t *testing.T) {
	s := newSandbox(t)
	s.file("pb/shared/x-real/SKILL.md")
	if err := os.MkdirAll(filepath.Join(s.pb, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "shared", "x-real"), filepath.Join(s.pb, "skills", "x-alias")); err != nil {
		t.Fatal(err)
	}
	g := s.group("p", pb("x", nil))
	s.apply(s.transition(nil, []Group{g}, scopeOf(g)))
	link := s.link(".agents/skills/x-alias")
	if state, current, err := fsutil.Inspect(link); err != nil || state != fsutil.Link ||
		current != filepath.Join(s.pb, "skills", "x-alias") {
		t.Fatalf("link = %v %q %v, want a link to the artifact by its own name", state, current, err)
	}
	if plan := s.transition([]Group{g}, []Group{g}, scopeOf(g)); len(plan.Conflicts()) > 0 ||
		actions(plan, Keep) != "x-alias" {
		t.Errorf("update: conflicts %v, kept %q", plan.Conflicts(), actions(plan, Keep))
	}
	if plan := s.transition([]Group{g}, nil, scopeOf(g)); actions(plan, Remove) != "x-alias" {
		t.Errorf("removal: removed %q", actions(plan, Remove))
	}
}

// TestFailedApplyRemovesItsFolders checks that a failed Apply removes the folders it made for its links.
func TestFailedApplyRemovesItsFolders(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot write to")
	}
	s := newSandbox(t)
	s.skill("x-a")
	s.file("pb/subagents/x-r.md")
	locked := s.link(".claude/agents")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	g := s.group("p", pb("x", nil))
	if err := Apply(s.transition(nil, []Group{g}, scopeOf(g)), nil); err == nil {
		t.Fatal("Apply succeeded")
	}
	if _, err := os.Lstat(s.link(".agents")); !os.IsNotExist(err) {
		t.Fatal("the folders made for the links were left")
	}
}

// TestRevertKeepsLinkType checks that undoing the removal of a broken link makes the same kind of link again (on
// Windows, a symbolic link to a file or to a folder, whose target is missing: not a junction, nor the other kind).
func TestRevertKeepsLinkType(t *testing.T) {
	needFileLinks(t)
	s := newSandbox(t)
	artifact := s.file("pb/subagents/x-r.md")
	skill := s.skill("x-a")
	g := s.group("p", pb("x", nil))
	s.apply(s.transition(nil, []Group{g}, scopeOf(g)))
	// The skill's link, made by hand as a symbolic link to a folder (aiplam makes junctions on Windows).
	dirLink := s.link(".agents/skills/x-a")
	if err := fsutil.RemoveLink(dirLink); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, skill, dirLink); err != nil {
		t.Fatal(err)
	}
	links := []string{s.link(".claude/agents/x-r.md"), dirLink}
	var kinds []fsutil.LinkKind
	for _, link := range links {
		kinds = append(kinds, fsutil.KindOf(link))
	}
	for _, gone := range []string{artifact, skill} {
		if err := os.Rename(gone, gone+".gone"); err != nil {
			t.Fatal(err)
		}
	}
	plan := s.transition([]Group{g}, []Group{g}, scopeOf(g))
	if got := actions(plan, Remove); got != "x-a,x-r.md" {
		t.Fatalf("removals: %q", got)
	}
	s.apply(plan)
	if err := Revert(plan.Changes()); err != nil {
		t.Fatal(err)
	}
	for i, link := range links {
		info, err := os.Lstat(link)
		if err != nil || info.Mode()&os.ModeSymlink == 0 || fsutil.KindOf(link) != kinds[i] {
			t.Errorf("restored %s: %v, %v, kind %v (was %v)", link, info, err, fsutil.KindOf(link), kinds[i])
		}
	}
}

// TestAliasedTargetFolders checks that target folders that are the same folder through a link collide: two playbooks
// linking the same name there is a conflict, not two creations of which the second would fail.
func TestAliasedTargetFolders(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	if err := os.MkdirAll(s.link(".agents/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.link(".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", ".agents", "skills"), s.link(".claude/skills")); err != nil {
		t.Fatal(err)
	}
	p := s.group("p", pb("x", nil))
	q := Group{Profile: "q", Entries: Entries("q", []config.Playbook{pb("y", map[string]config.Mapping{
		"skills": {Folder: "skills", Format: "x-*"}})}, s.managed),
		Targets: []Target{{Kind: "skills", Folder: ".claude/skills", Dir: s.link(".claude/skills"), Stop: s.managed}}}
	plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
	if c := plan.Conflicts(); len(c) != 1 || c[0].Cause != Duplicate || c[0].Name != "x-a" {
		t.Fatalf("conflicts: %+v; creations: %q", c, actions(plan, Create))
	}
}

// TestTargetFoldersInAnotherCase checks that, on a disk that ignores case, target folders spelled in another case
// collide as the same folder.
func TestTargetFoldersInAnotherCase(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	if err := os.MkdirAll(s.link(".agents/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.link(".AGENTS/skills")); err != nil {
		t.Skip("the disk does not ignore case")
	}
	p := s.group("p", pb("x", nil))
	q := Group{Profile: "q", Entries: Entries("q", []config.Playbook{pb("y", map[string]config.Mapping{
		"skills": {Folder: "skills", Format: "x-*"}})}, s.managed),
		Targets: []Target{{Kind: "skills", Folder: ".AGENTS/skills", Dir: s.link(".AGENTS/skills"), Stop: s.managed}}}
	plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
	if c := plan.Conflicts(); len(c) != 1 || c[0].Cause != Duplicate {
		t.Fatalf("conflicts: %+v; creations: %q", c, actions(plan, Create))
	}
}

// TestLinksReadAsTheSystemDoes checks that a link whose target holds '..' after a link is taken for where the system
// takes it. On Linux and macOS, '..' applies to where that link leads, so a link that only seems, as text, to point to
// an artifact of the playbook does not belong to it. Windows reads the target as text, so there it does lead to the
// artifact, and belongs to the playbook.
func TestLinksReadAsTheSystemDoes(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	elsewhere := filepath.Dir(s.file("elsewhere/d/SKILL.md"))
	s.file("elsewhere/x-a/SKILL.md")
	if err := symlink(t, elsewhere, filepath.Join(s.pb, "skills", "sub")); err != nil {
		t.Fatal(err)
	}
	link := s.link(".agents/skills/x-a")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, s.pb+"/skills/sub/../x-a", link); err != nil {
		t.Fatal(err)
	}
	// A broken one, through a folder that is missing for now: where it will lead once that folder exists.
	s.skill("x-b")
	if runtime.GOOS != "windows" {
		if err := symlink(t, s.pb+"/skills/sub/missing/../../x-b", s.link(".agents/skills/x-b")); err != nil {
			t.Fatal(err)
		}
	}
	g := s.group("p", pb("x", nil))
	if runtime.GOOS == "windows" {
		if plan := s.transition([]Group{g}, nil, scopeOf(g)); actions(plan, Remove) != "x-a" {
			t.Errorf("removal of the playbook removes %q, want its link x-a", actions(plan, Remove))
		}
		return
	}
	if plan := s.transition([]Group{g}, nil, scopeOf(g)); actions(plan, Remove) != "" {
		t.Errorf("removal of the playbook removes %q", actions(plan, Remove))
	}
	if c := s.transition([]Group{g}, []Group{g}, scopeOf(g)).Conflicts(); len(c) != 2 || c[0].Cause != OtherLink ||
		c[1].Cause != OtherLink {
		t.Errorf("update: conflicts %+v, want the links in the way", c)
	}
}

// TestNewFoldersInAnotherCase checks that, on a disk that ignores case, target folders that do not exist yet and
// differ only in case collide, and so do artifact names that differ only in case.
func TestNewFoldersInAnotherCase(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	s.file("other/skills/X-A/SKILL.md")
	if err := os.MkdirAll(s.managed, 0o755); err != nil {
		t.Fatal(err)
	}
	if !ignoresCase(s.managed) {
		t.Skip("the disk does not ignore case")
	}
	p := s.group("p", pb("x", nil))
	q := Group{Profile: "q", Entries: Entries("q", []config.Playbook{pb("y", map[string]config.Mapping{
		"skills": {Folder: "skills", Format: "x-*"}})}, s.managed),
		Targets: []Target{{Kind: "skills", Folder: ".AGENTS/skills", Dir: s.link(".AGENTS/skills"), Stop: s.managed}}}
	plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
	if c := plan.Conflicts(); len(c) != 1 || c[0].Cause != Duplicate {
		t.Fatalf("new folders: conflicts %+v; creations %q", c, actions(plan, Create))
	}
	r := Group{Profile: "r", Entries: Entries("r", []config.Playbook{{Name: "z", Folder: "../other",
		Mappings: map[string]config.Mapping{"skills": {Folder: "skills", Format: "X-*"}}}}, s.managed),
		Targets: p.Targets}
	plan = s.transition(nil, []Group{p, r}, scopeOf(p, r))
	if c := plan.Conflicts(); len(c) != 1 || c[0].Cause != Duplicate {
		t.Fatalf("names in another case: conflicts %+v; creations %q", c, actions(plan, Create))
	}
}

// TestRevertReportsFoldersLeft checks that an empty folder that undoing a creation must remove, but cannot, is an
// error, while a folder with something in it is only kept.
func TestRevertReportsFoldersLeft(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder the current user cannot write to")
	}
	s := newSandbox(t)
	parent := filepath.Join(s.root, "parent")
	empty, full := filepath.Join(parent, "made"), filepath.Join(parent, "full")
	s.file("parent/full/kept")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	kept := []Action{{Kind: Create, Link: filepath.Join(full, "x"), madeDirs: mustMade(t, []string{full})}}
	if err := Revert(kept); err != nil {
		t.Errorf("a folder with something in it: %v", err)
	}
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	madeDirs := mustMade(t, []string{empty})
	if err := Revert([]Action{{Kind: Create, Link: filepath.Join(empty, "x"), madeDirs: madeDirs}}); err == nil {
		t.Error("an empty folder that cannot be removed: no error")
	}
	// A folder that cannot even be inspected: an error too.
	if err := os.Chmod(parent, 0); err != nil {
		t.Fatal(err)
	}
	if err := removeDirs(madeDirs); err == nil {
		t.Error("a folder that cannot be inspected: no error")
	}
}

// TestRemoveDirsOnlyFolders checks that undoing a creation removes only the folders it made: not a link found in the
// place of one, nor what it leads to, nor another folder put in its place.
func TestRemoveDirsOnlyFolders(t *testing.T) {
	s := newSandbox(t)
	elsewhere := filepath.Join(s.root, "elsewhere")
	path := filepath.Join(s.root, "made")
	for _, dir := range []string{elsewhere, path} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirs := mustMade(t, []string{path})

	// A link in its place (a junction on Windows, which needs no rights).
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.CreateLink(path, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := removeDirs(dirs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil || !fsutil.IsDir(elsewhere) {
		t.Fatalf("the link in the folder's place, or what it leads to, was removed: %v", err)
	}

	// Another (empty) folder in its place, made while the first one still existed, so that it is another folder.
	other := filepath.Join(s.root, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.RemoveLink(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, path); err != nil {
		t.Fatal(err)
	}
	if err := removeDirs(dirs); err != nil {
		t.Fatal(err)
	}
	if !fsutil.IsDir(path) {
		t.Fatal("another folder in the folder's place was removed")
	}
}

// TestIgnoresCase checks that case is detected from an entry of the folder, as the system compares its names.
func TestIgnoresCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Name"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a, errA := os.Lstat(filepath.Join(dir, "Name"))
	b, errB := os.Lstat(filepath.Join(dir, "nAME"))
	want := errA == nil && errB == nil && os.SameFile(a, b)
	if got := ignoresCase(dir); got != want {
		t.Errorf("ignoresCase = %v, want %v (as the folder compares its names)", got, want)
	}
}

// TestUnrelatedLinksInTargetFolders checks that a link in a target folder that cannot be resolved, but whose name no
// playbook's link can have, does not stop anything.
func TestUnrelatedLinksInTargetFolders(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	g := s.group("p", pb("x", nil))
	s.apply(s.transition(nil, []Group{g}, scopeOf(g)))
	dir := s.link(".agents/skills")
	if err := symlink(t, "loop", filepath.Join(dir, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(dir, "loop")+"/../y", filepath.Join(dir, "notes")); err != nil {
		t.Fatal(err)
	}
	if plan := s.transition([]Group{g}, nil, scopeOf(g)); actions(plan, Remove) != "x-a" {
		t.Errorf("removals: %q", actions(plan, Remove))
	}
	// Nor one with a name the playbook's links can have (Windows reads targets as text: they always resolve).
	if runtime.GOOS != "windows" {
		if err := symlink(t, filepath.Join(dir, "loop")+"/../y", filepath.Join(dir, "x-z")); err != nil {
			t.Fatal(err)
		}
		if plan := s.transition([]Group{g}, nil, scopeOf(g)); actions(plan, Remove) != "x-a" {
			t.Errorf("removals with x-z: %q", actions(plan, Remove))
		}
	}
}

// TestIgnoresCaseWithBothNames checks that a folder holding two names that differ only in case tells them apart, even
// when they are two names of one file (hard links).
func TestIgnoresCaseWithBothNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "a"), filepath.Join(dir, "A")); err != nil {
		t.Skip("the disk does not tell case apart: " + err.Error())
	}
	if ignoresCase(dir) {
		t.Error("a folder holding both a and A ignores case")
	}
}

// TestUnresolvableLinkInTheWay checks that a link whose target cannot be resolved, where a link must go, is reported as
// in the way, like any other link.
func TestUnresolvableLinkInTheWay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reads link targets as text: they always resolve")
	}
	s := newSandbox(t)
	s.skill("x-a")
	dir := s.link(".agents/skills")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, "loop", filepath.Join(dir, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(dir, "loop")+"/../x", filepath.Join(dir, "x-a")); err != nil {
		t.Fatal(err)
	}
	g := s.group("p", pb("x", nil))
	plan, err := Transition(nil, []Group{g}, scopeOf(g))
	if c := plan.Conflicts(); err != nil || len(c) != 1 || c[0].Cause != OtherLink || c[0].Name != "x-a" {
		t.Fatalf("conflicts %+v, %v; want the link in the way", c, err)
	}
	// Even when its target, read as text, is the artifact: it is not the link to it.
	link := filepath.Join(dir, "x-a")
	rel, err := filepath.Rel(dir, filepath.Join(s.pb, "skills", "x-a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join(dir, "loop")+"/../"+rel, link); err != nil {
		t.Fatal(err)
	}
	plan, err = Transition(nil, []Group{g}, scopeOf(g))
	if c := plan.Conflicts(); err != nil || len(c) != 1 || c[0].Cause != OtherLink {
		t.Fatalf("as text, the artifact: conflicts %+v, %v; want the link in the way", c, err)
	}
	// Where a link was made, it cannot be told whether it is that link: undoing it fails.
	if err := Revert([]Action{{Kind: Create, Link: link, Source: filepath.Join(s.pb, "skills", "x-a")}}); err == nil {
		t.Error("undoing a creation where a link that cannot be resolved is: no error")
	}
}

// mustMade returns made(dirs), failing the test on an error.
func mustMade(t *testing.T, dirs []string) []madeDir {
	t.Helper()
	out, err := made(dirs)
	if err != nil {
		t.Fatal(err)
	}
	return out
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

// TestRevertReportsLinksNotPutBack checks that undoing a removal reports when something else has taken the link's
// place (which is left as it is), and that the same link back is no error.
func TestRevertReportsLinksNotPutBack(t *testing.T) {
	s := newSandbox(t)
	source := s.skill("x-a")
	link := s.link(".agents/skills/x-a")
	s.file("m/.agents/skills/x-a")
	removal := []Action{{Kind: Remove, Link: link, Source: source}}
	if err := Revert(removal); err == nil {
		t.Error("a file in the link's place: no error")
	}
	if fsutil.IsDir(link) || !fsutil.IsFile(link) {
		t.Error("the file in the link's place was changed")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.CreateLink(link, source); err != nil {
		t.Fatal(err)
	}
	if err := Revert(removal); err != nil {
		t.Errorf("the same link back: %v", err)
	}
}

// TestRevertWantsTheSameLink checks that undoing a removal does not take a link to the same place in the end, but by
// another name, for the link removed: here, the artifact is a link inside the playbook to another name.
func TestRevertWantsTheSameLink(t *testing.T) {
	s := newSandbox(t)
	real := filepath.Dir(s.file("pb/shared/x-real/SKILL.md"))
	source := filepath.Join(s.pb, "skills", "x-alias")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, filepath.Join("..", "shared", "x-real"), source); err != nil {
		t.Fatal(err)
	}
	link := s.link(".agents/skills/x-alias")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.CreateLink(link, real); err != nil {
		t.Fatal(err)
	}
	if err := Revert([]Action{{Kind: Remove, Link: link, Source: source}}); err == nil {
		t.Error("a link to the same place by another name: taken for the link removed")
	}
}

// groupAt builds a profile's group with a single target folder, for skills, and the given playbooks.
func (s *sandbox) groupAt(profile, folder string, playbooks ...config.Playbook) Group {
	dir, stop, _ := config.TargetDir(s.managed, folder, "")
	return Group{Profile: profile, Entries: Entries(profile, playbooks, s.managed),
		Targets: []Target{{Kind: "skills", Folder: folder, Dir: dir, Stop: stop}}}
}

// TestSamePlaybookInProfilesApart checks that the same playbook can be in two profiles enabled together when their
// target folders are apart: each profile links it in its own folders, and disabling one leaves the other's links.
func TestSamePlaybookInProfilesApart(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	p, q := s.groupAt("p", ".claude/skills", pb("x", nil)), s.groupAt("q", ".agents/skills", pb("x", nil))
	plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
	if c := plan.Conflicts(); len(c) != 0 || actions(plan, Create) != "x-a,x-a" {
		t.Fatalf("conflicts %+v; creations %q", c, actions(plan, Create))
	}
	s.apply(plan)
	src := filepath.Join(s.pb, "skills", "x-a")
	for _, link := range []string{".claude/skills/x-a", ".agents/skills/x-a"} {
		if _, current, err := fsutil.Inspect(s.link(link)); err != nil || !fsutil.SamePath(current, src) {
			t.Fatalf("%s: %q, %v", link, current, err)
		}
	}
	if plan := s.transition([]Group{p, q}, []Group{p, q}, scopeOf(p, q)); len(plan.Changes()) != 0 ||
		len(plan.Conflicts()) != 0 {
		t.Fatalf("not up to date: %+v", plan)
	}
	plan = s.transition([]Group{p, q}, []Group{q}, scopeOf(p))
	if actions(plan, Remove) != "x-a" || len(plan.Conflicts()) != 0 || plan.Changes()[0].Profile != "p" {
		t.Fatalf("disabling p: %+v", plan)
	}
	s.apply(plan)
	if _, err := os.Lstat(s.link(".claude/skills/x-a")); !os.IsNotExist(err) {
		t.Fatalf("p's link is still there: %v", err)
	}
	if _, err := os.Lstat(s.link(".agents/skills/x-a")); err != nil {
		t.Fatalf("q's link is gone: %v", err)
	}
}

// TestSamePlaybookInProfilesOverlapping checks that the same playbook cannot be in two profiles enabled together whose
// target folders overlap, however they are spelled: the same folder, one inside the other, through a link (also one
// leading to a folder that does not exist yet), or in another case on a disk that ignores it.
func TestSamePlaybookInProfilesOverlapping(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	if err := os.MkdirAll(s.link(".claude/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := s.groupAt("p", ".claude/skills", pb("x", nil))
	refused := func(what string, q Group, p Group) {
		t.Helper()
		plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
		if c := plan.Conflicts(); len(c) != 1 || c[0].Cause != SamePlaybook || len(plan.Changes()) != 0 {
			t.Fatalf("%s: conflicts %+v; changes %+v", what, c, plan.Changes())
		}
	}
	refused("same folder", s.groupAt("q", ".claude/skills", pb("x", nil)), p)
	refused("one inside the other", s.groupAt("q", ".claude", pb("x", nil)), p)
	refused("the other inside the one", s.groupAt("q", ".claude/skills/deeper", pb("x", nil)), p)
	if err := symlink(t, ".claude", s.link(".alt")); err != nil {
		t.Fatal(err)
	}
	refused("through a link", s.groupAt("q", ".alt/skills", pb("x", nil)), p)
	if err := symlink(t, ".future", s.link(".ahead")); err != nil {
		t.Fatal(err)
	}
	refused("through a link to a missing folder", s.groupAt("q", ".ahead/skills", pb("x", nil)),
		s.groupAt("p", ".future/skills", pb("x", nil)))
	if ignoresCase(s.managed) {
		refused("in another case", s.groupAt("q", ".CLAUDE/Skills", pb("x", nil)), p)
	}
	// Through the links aiplam makes to folders (on Windows, directory junctions), to a folder that exists or not yet.
	if err := fsutil.CreateLink(s.link(".junction"), s.link(".claude")); err != nil {
		t.Fatal(err)
	}
	refused("through a junction", s.groupAt("q", ".junction/skills", pb("x", nil)), p)
	if err := fsutil.CreateLink(s.link(".junction-ahead"), s.link(".later")); err != nil {
		t.Fatal(err)
	}
	refused("through a junction to a missing folder", s.groupAt("q", ".junction-ahead/skills", pb("x", nil)),
		s.groupAt("p", ".later/skills", pb("x", nil)))
	// Through a loop of links, where the folder leads cannot be told: no plan.
	if err := symlink(t, ".loop", s.link(".loop")); err != nil {
		t.Fatal(err)
	}
	loop := s.groupAt("q", ".loop/skills", pb("x", nil))
	if _, err := Transition(nil, []Group{p, loop}, scopeOf(p, loop)); err == nil ||
		!strings.Contains(err.Error(), "cannot tell whether target folders") {
		t.Fatalf("through a loop of links: %v", err)
	}
	// Other playbooks in overlapping folders are not concerned.
	q := s.groupAt("q", ".claude/skills", pb("y", map[string]config.Mapping{"skills": {Folder: "other"}}))
	if plan := s.transition(nil, []Group{p, q}, scopeOf(p, q)); len(plan.Conflicts()) != 0 {
		t.Fatalf("other playbook: %+v", plan.Conflicts())
	}
}

// TestApplyChecksProfilesStayApart checks that Apply refuses to change anything when the target folders of two
// profiles holding the same playbook have come to overlap since the plan was made, and undoes its changes when they
// overlap once the links are made.
func TestApplyChecksProfilesStayApart(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	p, q := s.groupAt("p", ".claude/skills", pb("x", nil)), s.groupAt("q", ".other/skills", pb("x", nil))
	plan := s.transition(nil, []Group{p, q}, scopeOf(p, q))
	if len(plan.Conflicts()) != 0 {
		t.Fatalf("conflicts %+v", plan.Conflicts())
	}
	if err := os.MkdirAll(s.link(".claude/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, ".claude", s.link(".other")); err != nil {
		t.Fatal(err)
	}
	if err := Apply(plan, nil); err == nil || !strings.Contains(err.Error(), "now overlap") {
		t.Fatalf("before changing anything: %v", err)
	}
	if _, err := os.Lstat(s.link(".claude/skills/x-a")); !os.IsNotExist(err) {
		t.Fatalf("a link was made: %v", err)
	}

	// Overlapping only once the links are made (here, changed while they were made).
	if err := os.Remove(s.link(".other")); err != nil {
		t.Fatal(err)
	}
	plan = s.transition(nil, []Group{p, q}, scopeOf(p, q))
	made := 0
	err := Apply(plan, func(Action) {
		if made++; made == len(plan.Changes()) {
			if err := os.Rename(s.link(".other"), s.link(".other-was")); err != nil {
				t.Fatal(err)
			}
			if err := symlink(t, ".claude", s.link(".other")); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err == nil || !strings.Contains(err.Error(), "now overlap") {
		t.Fatalf("once made: %v", err)
	}
	if _, err := os.Lstat(s.link(".claude/skills/x-a")); !os.IsNotExist(err) {
		t.Fatalf("a link was left: %v", err)
	}
}

// TestSeveralFoldersForAKind checks a kind with several target folders: each artifact is linked into all of them;
// folders that overlap, as the system sees them, are refused; and Apply checks again that they are still apart.
func TestSeveralFoldersForAKind(t *testing.T) {
	s := newSandbox(t)
	s.skill("x-a")
	group := func(folders ...string) Group {
		g := Group{Profile: "p", Entries: Entries("p", []config.Playbook{pb("x", nil)}, s.managed)}
		for _, f := range folders {
			dir, stop, _ := config.TargetDir(s.managed, f, "")
			g.Targets = append(g.Targets, Target{Kind: "skills", Folder: f, Dir: dir, Stop: stop})
		}
		return g
	}
	g := group(".claude/skills", ".agents/skills")
	plan := s.transition(nil, []Group{g}, scopeOf(g))
	if len(plan.Conflicts()) != 0 || actions(plan, Create) != "x-a,x-a" {
		t.Fatalf("conflicts %+v; creations %q", plan.Conflicts(), actions(plan, Create))
	}

	// Come to overlap since the plan was made: nothing is changed.
	if err := os.MkdirAll(s.link(".claude/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := symlink(t, ".claude", s.link(".agents")); err != nil {
		t.Fatal(err)
	}
	if err := Apply(plan, nil); err == nil || !strings.Contains(err.Error(), "profile 'p': target folders") ||
		!strings.Contains(err.Error(), "now overlap") {
		t.Fatalf("before changing anything: %v", err)
	}
	if _, err := os.Lstat(s.link(".claude/skills/x-a")); !os.IsNotExist(err) {
		t.Fatalf("a link was made: %v", err)
	}
	// Overlapping when planning: no plan.
	if _, err := Transition(nil, []Group{g}, scopeOf(g)); err == nil ||
		!strings.Contains(err.Error(), "are the same folder, or one is inside the other") {
		t.Fatalf("planning: %v", err)
	}

	// Overlapping once the links are made (here, changed while they were made): undone.
	if err := os.Remove(s.link(".agents")); err != nil {
		t.Fatal(err)
	}
	plan = s.transition(nil, []Group{g}, scopeOf(g))
	made := 0
	err := Apply(plan, func(Action) {
		if made++; made == len(plan.Changes()) {
			if err := os.Rename(s.link(".agents"), s.link(".agents-was")); err != nil {
				t.Fatal(err)
			}
			if err := symlink(t, ".claude", s.link(".agents")); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err == nil || !strings.Contains(err.Error(), "now overlap") {
		t.Fatalf("once made: %v", err)
	}
	if _, err := os.Lstat(s.link(".claude/skills/x-a")); !os.IsNotExist(err) {
		t.Fatalf("a link was left: %v", err)
	}
}

// TestLinkMadeLeadsOtherProfilesTogether checks that a link made for a playbook in scope cannot lead the target
// folders of profiles out of scope into each other: two folders of one profile, or of two profiles that register the
// same playbook. Here, a skill's folder holds a link to one of those folders, and the other leads through the place
// where the skill's link is made.
func TestLinkMadeLeadsOtherProfilesTogether(t *testing.T) {
	for _, shared := range []bool{false, true} {
		s := newSandbox(t)
		s.skill("x-dir")
		if err := symlink(t, s.link(".ra"), filepath.Join(s.pb, "skills", "x-dir", "inner")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(s.managed, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, filepath.Join(".claude", "skills", "x-dir", "inner"), s.link(".rb")); err != nil {
			t.Fatal(err)
		}
		p := s.groupAt("p", ".claude/skills", pb("x", nil))
		y := pb("y", map[string]config.Mapping{"skills": {Folder: "other"}})
		var others []Group
		if shared {
			others = []Group{s.groupAt("q", ".ra", y), s.groupAt("r", ".rb", y)}
		} else {
			r := s.groupAt("r", ".ra", y)
			rb := s.groupAt("r", ".rb", y)
			r.Targets = append(r.Targets, rb.Targets...)
			others = []Group{r}
		}
		to := append([]Group{p}, others...)
		plan := s.transition(to[1:], to, scopeOf(p))
		if len(plan.Conflicts()) != 0 || actions(plan, Create) != "x-dir" {
			t.Fatalf("shared %v: conflicts %+v; creations %q", shared, plan.Conflicts(), actions(plan, Create))
		}
		if err := Apply(plan, nil); err == nil || !strings.Contains(err.Error(), "now overlap") ||
			!strings.Contains(err.Error(), "undone") {
			t.Fatalf("shared %v: %v", shared, err)
		}
		if _, err := os.Lstat(s.link(".claude/skills/x-dir")); !os.IsNotExist(err) {
			t.Fatalf("shared %v: the link was left: %v", shared, err)
		}
	}
}

// TestLinkMadeLeadsTargetIntoConfiguration checks that a link made by a plan cannot lead the folder where a later link
// is made into the managed folder's .aiplam folder, nor to the managed folder itself: here, the rules target folder of
// one profile leads through the place where a skill's link is made for another (profiles can share folders), and the
// skill's folder holds a link to either.
func TestLinkMadeLeadsTargetIntoConfiguration(t *testing.T) {
	for _, into := range []string{".aiplam/inner", "."} {
		s := newSandbox(t)
		s.skill("x-dir")
		s.file("pb/rules/y-r.md")
		if err := os.MkdirAll(filepath.Join(s.managed, ".aiplam", "inner"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, filepath.Join(s.managed, into), filepath.Join(s.pb, "skills", "x-dir", "sub")); err != nil {
			t.Fatal(err)
		}
		if err := symlink(t, filepath.Join("a", "x-dir", "sub"), s.link("b")); err != nil {
			t.Fatal(err)
		}
		group := func(profile, kind, folder string, p config.Playbook) Group {
			dir, stop, _ := config.TargetDir(s.managed, folder, "")
			return Group{Profile: profile, Entries: Entries(profile, []config.Playbook{p}, s.managed),
				Targets: []Target{{Kind: kind, Folder: folder, Dir: dir, Stop: stop, Config: config.Dir(s.managed)}}}
		}
		one, two := group("one", "skills", "a", pb("x", nil)), group("two", "rules", "b", pb("y", nil))
		plan := s.transition(nil, []Group{one, two}, scopeOf(one, two))
		if actions(plan, Create) != "x-dir,y-r.md" {
			t.Fatalf("into %s: creations %q", into, actions(plan, Create))
		}
		err := Apply(plan, nil)
		if err == nil || !strings.Contains(err.Error(), "through a link made by this command") ||
			!strings.Contains(err.Error(), "undone") {
			t.Fatalf("into %s: %v", into, err)
		}
		for _, link := range []string{filepath.Join(".aiplam", "inner", "y-r.md"), "y-r.md", "a/x-dir"} {
			if _, err := os.Lstat(filepath.Join(s.managed, link)); !os.IsNotExist(err) {
				t.Fatalf("into %s: %s was left: %v", into, link, err)
			}
		}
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
