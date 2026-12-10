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

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"arxila.io/aiplam/internal/app"
)

// asAiplam makes the test executable run as aiplam itself.
const asAiplam = "AIPLAM_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(asAiplam) != "" {
		main()
	}
	os.Exit(m.Run())
}

// aiplam returns the command that runs aiplam in dir, with home as the home folder, and env besides the environment.
func aiplam(t *testing.T, home, dir string, env []string, args ...string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, args...)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(v, "=")
		if !slices.Contains([]string{"HOME", "USERPROFILE", "APPDATA", "NO_COLOR", "AIPLAM_SANDBOX", "TERM"},
			strings.ToUpper(name)) {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, asAiplam+"=1", "HOME="+home, "USERPROFILE="+home, "TERM=xterm",
		"GORACE=atexit_sleep_ms=0") // the race detector, where enabled, sleeps for a second on exit by default
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// subfolder makes a folder in home (where looking for a managed folder ends: never in those of who runs the tests).
func subfolder(t *testing.T, home, name string) string {
	t.Helper()
	dir := filepath.Join(home, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runAiplam runs aiplam and returns its exit code and what it wrote.
func runAiplam(t *testing.T, home, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := aiplam(t, home, dir, env, args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

// TestExecutable checks the executable: exit codes, which stream each message goes to, that it uses the home and the
// current folders, and that it writes no colors to what is not a terminal.
func TestExecutable(t *testing.T) {
	home := t.TempDir()
	project := subfolder(t, home, "project")
	for _, c := range []struct {
		code     int
		out, err string // what each stream must hold; nothing, when empty
		args     []string
	}{
		{0, "Usage:", "", nil}, // as package managers check it
		{0, "Usage:", "", []string{"--help"}},
		{0, "aiplam " + app.Version + "\n", "", []string{"--version"}},
		{2, "", "ERROR: unknown command: nope", []string{"nope"}},
		{2, "", "ERROR: unknown option: --nope", []string{"status", "--nope"}},
		{1, "", "aiplam init", []string{"status"}},
		{0, "Created profile 'default'", "", []string{"init", ".", "-a", "standard"}},
		{0, "Everything is up to date.", "", []string{"status"}},
		{1, "", "ERROR: ", []string{"status", "-u"}},
		{0, "Managed folder: ~ (user managed folder)", "", []string{"init", "-u", "-a", "standard"}},
		{0, "Everything is up to date.", "", []string{"status", "-u"}},
	} {
		code, out, errOut := runAiplam(t, home, project, nil, c.args...)
		if code != c.code {
			t.Errorf("%v: exit %d, want %d\n%s%s", c.args, code, c.code, out, errOut)
		}
		for _, s := range []struct{ name, got, want string }{{"output", out, c.out}, {"error output", errOut, c.err}} {
			if !strings.Contains(s.got, s.want) || s.want == "" && s.got != "" {
				t.Errorf("%v: %s %q, want %q", c.args, s.name, s.got, s.want)
			}
			if strings.Contains(s.got, "\x1b") {
				t.Errorf("%v: colors in the %s, which is not a terminal: %q", c.args, s.name, s.got)
			}
		}
	}
	for _, dir := range []string{home, project} {
		if _, err := os.Stat(filepath.Join(dir, ".aiplam", ".local", "enabled-profiles.yaml")); err != nil {
			t.Error(err)
		}
	}
}

// TestExecutableEnvironment checks the environment variables that aiplam reads.
func TestExecutableEnvironment(t *testing.T) {
	home := t.TempDir()
	project, sandbox := subfolder(t, home, "project"), subfolder(t, home, "sandbox")
	env := []string{"AIPLAM_SANDBOX=" + sandbox}
	if code, _, errOut := runAiplam(t, home, project, env, "init", ".", "-a", "standard"); code != 1 ||
		!strings.Contains(errOut, "outside the aiplam sandbox") {
		t.Errorf("outside the sandbox: exit %d\n%s", code, errOut)
	}
	if entries, err := os.ReadDir(project); err != nil || len(entries) > 0 {
		t.Errorf("something was made outside the sandbox: %v, %v", entries, err)
	}
	if code, _, errOut := runAiplam(t, home, sandbox, env, "init", ".", "-a", "standard"); code != 0 {
		t.Errorf("inside the sandbox: exit %d\n%s", code, errOut)
	}

	appData := t.TempDir()
	args := []string{"init", "-u", "-f", "skills:%APPDATA%/tool/skills"}
	code, out, errOut := runAiplam(t, home, project, []string{"APPDATA=" + appData}, args...)
	if runtime.GOOS != "windows" {
		if code != 2 || !strings.Contains(errOut, "only exists on Windows") {
			t.Errorf("%%APPDATA%%: exit %d\n%s%s", code, out, errOut)
		}
		return
	}
	if code != 0 {
		t.Fatalf("%%APPDATA%%: exit %d\n%s%s", code, out, errOut)
	}
	pb := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pb, "skills", "x-a"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runAiplam(t, home, project, []string{"APPDATA=" + appData}, "add", "x", pb, "-u", "--yes")
	if _, err := os.Stat(filepath.Join(appData, "tool", "skills", "x-a")); code != 0 || err != nil {
		t.Errorf("not linked under %%APPDATA%%: exit %d, %v\n%s%s", code, err, out, errOut)
	}
}
