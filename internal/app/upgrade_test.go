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
	"path/filepath"
	"strings"
	"testing"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
)

// files10 are the files of a managed folder as aiplam 1.0.0 wrote them: never change them.
var files10 = map[string]string{
	"aiplam-config.yaml": `# aiplam (AI Playbook Manager) configuration of this managed folder.
# enabled: the profiles whose playbooks are linked; change them with 'aiplam profile enable',
#   'aiplam profile disable' and 'aiplam profile switch'.
enabled:
  - default
  - claude
`,
	"default.yaml": `# aiplam (AI Playbook Manager) profile 'default'.
# agent: the agent template the target folders were taken from, or 'custom' if they were given by hand.
#   aiplam only uses it to warn ('aiplam status', 'aiplam list') when the target folders no longer match
#   the template; set it to 'custom' when changing them on purpose.
# targets: for each artifact kind, the target folder (relative to the managed folder) where its artifacts
#   are linked.
# playbooks: registered playbooks, managed with 'aiplam add', 'aiplam update' and 'aiplam remove'; their
#   mappings are those given with 'aiplam add --folder' (other kinds use the subfolder named like the kind,
#   and the format '<name>-*').
name: default
agent: custom
targets:
  skills: .agents/skills
  rules: my rules, all
  notes: docs/notes
playbooks:
  - name: x
    folder: ../pb1
`,
	"two.yaml": `# aiplam (AI Playbook Manager) profile 'two'.
# agent: the agent template the target folders were taken from, or 'custom' if they were given by hand.
#   aiplam only uses it to warn ('aiplam status', 'aiplam list') when the target folders no longer match
#   the template; set it to 'custom' when changing them on purpose.
# targets: for each artifact kind, the target folder (relative to the managed folder) where its artifacts
#   are linked.
# playbooks: registered playbooks, managed with 'aiplam add', 'aiplam update' and 'aiplam remove'; their
#   mappings are those given with 'aiplam add --folder' (other kinds use the subfolder named like the kind,
#   and the format '<name>-*').
name: two
agent: custom
targets:
  skills: .agents/skills
  rules: my rules, all
  notes: docs/notes
playbooks:
  - name: z
    folder: ../pb2
    mappings:
      notes:
        folder: a b
        format: '*'
`,
	"claude.yaml": `# aiplam (AI Playbook Manager) profile 'claude'.
# agent: the agent template the target folders were taken from, or 'custom' if they were given by hand.
#   aiplam only uses it to warn ('aiplam status', 'aiplam list') when the target folders no longer match
#   the template; set it to 'custom' when changing them on purpose.
# targets: for each artifact kind, the target folder (relative to the managed folder) where its artifacts
#   are linked.
# playbooks: registered playbooks, managed with 'aiplam add', 'aiplam update' and 'aiplam remove'; their
#   mappings are those given with 'aiplam add --folder' (other kinds use the subfolder named like the kind,
#   and the format '<name>-*').
name: claude
agent: claude
targets:
  skills: .claude/skills
  subagents: .claude/agents
  commands: .claude/commands
  rules: .claude/rules
playbooks:
  - name: "y"
    folder: ../pb2
    mappings:
      skills:
        folder: skills
        format: '*'
      subagents:
        folder: ai/agents
        format: y-*
`,
}

// TestFilesOfVersion10 checks that a managed folder set up with aiplam 1.0.0 is used as it is, and that its files, when
// written again, hold the same as 1.0.0 wrote; its aiplam-config.yaml becomes the file of the enabled profiles.
func TestFilesOfVersion10(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mkdir(config.Dir(project))
	for name, content := range files10 {
		if err := os.WriteFile(filepath.Join(config.Dir(project), name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Folders, so that their links need no rights on Windows.
	links := map[string]string{
		".agents/skills/x-a": "pb1/skills/x-a", "my rules, all/x-r": "pb1/rules/x-r",
		".claude/skills/one": "pb2/skills/one", ".claude/agents/y-s": "pb2/ai/agents/y-s",
	}
	for link, artifact := range links {
		e.skill(filepath.Join(e.root, filepath.Dir(artifact)), filepath.Base(artifact))
		link = filepath.Join(project, link)
		e.mkdir(filepath.Dir(link))
		if err := fsutil.CreateLink(link, filepath.Join(e.root, artifact)); err != nil {
			t.Fatal(err)
		}
	}
	e.skill(filepath.Join(e.root, "pb2", "a b"), "note")
	e.app.Cwd = project
	assertLinked := func() {
		t.Helper()
		for link, artifact := range links {
			e.assertLink(filepath.Join(project, link), filepath.Join(e.root, artifact))
		}
	}
	assertFiles := func() {
		t.Helper()
		e.assertMissing(config.LegacyFile(project))
		for name, want := range files10 {
			if name == "aiplam-config.yaml" {
				continue // moved to the file of the enabled profiles
			}
			got, err := os.ReadFile(filepath.Join(config.Dir(project), name))
			if err != nil || withoutComments(string(got)) != withoutComments(want) {
				t.Errorf("%s (%v):\n%s\nwant:\n%s", name, err, got, want)
			}
		}
	}

	e.mustFail(ExitOK, []string{"Everything is up to date."}, "status")
	out, _ := e.mustRun(ExitOK, "list")
	for _, want := range []string{"Profile default (agent custom)", "Profile claude (agent claude)", "x-a", "x-r",
		"one", "y-s"} {
		if !contains(out, want) {
			t.Errorf("list: missing %q in:\n%s", want, out)
		}
	}
	// Commands that only read move nothing.
	if !exists(config.LegacyFile(project)) || exists(config.LocalDir(project)) {
		t.Fatal("status or list changed the configuration")
	}
	e.mustFail(ExitOK, []string{"up to date"}, "update", "x", "-p", "default")
	if exists(config.LegacyFile(project)) || e.enabled(project) != "default,claude" {
		t.Fatalf("not moved; enabled: %s", e.enabled(project))
	}
	e.mustFail(ExitOK, []string{"up to date"}, "update", "y", "-p", "claude")
	assertLinked()

	// Every file written again, with another playbook registered and removed, and other profiles enabled.
	extra := e.playbook("pb3", "n-1")
	e.mustRun(ExitOK, "add", "n", extra, "-p", "default,two,claude")
	e.assertLink(filepath.Join(project, ".agents", "skills", "n-1"), filepath.Join(extra, "skills", "n-1"))
	e.mustRun(ExitOK, "remove", "n", "-p", "default,two,claude")
	e.mustRun(ExitOK, "profile", "switch", "two")
	e.assertLink(filepath.Join(project, "docs", "notes", "note"), filepath.Join(e.root, "pb2", "a b", "note"))
	for link := range links {
		e.assertMissing(filepath.Join(project, link))
	}
	e.mustRun(ExitOK, "profile", "switch", "default", "claude")
	assertLinked()
	assertFiles()
	e.mustFail(ExitOK, []string{"Everything is up to date."}, "status")
}

// withoutComments returns the lines of a configuration file that are not comments.
func withoutComments(content string) string {
	var b strings.Builder
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "#") {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}
