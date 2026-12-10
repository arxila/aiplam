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

//go:build unix

package app

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"arxila.io/aiplam/internal/config"
)

// TestFailedInitRemovesItsFolder checks that an init that fails after creating the .aiplam folder removes it, so that
// the folder does not become a managed folder without configuration, and that it never removes one it did not create.
func TestFailedInitRemovesItsFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not apply to root")
	}
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	dir := filepath.Join(project, ".aiplam")

	// With this umask, the .aiplam folder is created without write permission, so nothing can be written in it.
	old := syscall.Umask(0o222)
	code, _, _ := e.run("init", project, "-a", "claude")
	syscall.Umask(old)
	if code != ExitFailure {
		t.Fatalf("init: exit %d, want %d", code, ExitFailure)
	}
	e.assertMissing(dir)

	// A .aiplam folder that was already there (here, read-only) is left in place.
	e.mkdir(dir)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	e.mustRun(ExitFailure, "init", project, "-a", "claude")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the .aiplam folder that was there before was removed: %v", err)
	}
}

// TestConfigurationPipes checks that a pipe in the place of a configuration file is refused, instead of waiting for
// something to be written to it.
func TestConfigurationPipes(t *testing.T) {
	e := newEnv(t)
	project := e.mkdir(filepath.Join(e.root, "project"))
	e.mustRun(ExitOK, "init", project, "-a", "standard")
	e.app.Cwd = project
	for _, file := range []string{config.ProfileFile(project, "default"), config.ConfigFile(project)} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(file, 0o644); err != nil {
			t.Fatal(err)
		}
		e.mustFail(ExitFailure, []string{"it is not a regular file"}, "status")
	}
}

// interrupter is an output that calls do when the first link is printed as made.
type interrupter struct {
	bytes.Buffer
	do func()
}

func (w *interrupter) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if do := w.do; do != nil && strings.Contains(w.String(), "  + ") {
		w.do = nil
		do()
	}
	return n, err
}

// TestInterruptedCommandsComplete checks that a command interrupted while it makes links is completed, and says so.
func TestInterruptedCommandsComplete(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		e := newEnv(t)
		e.mustRun(ExitOK, "init", "-u", "-a", "standard")
		pb := e.playbook("p", "x-a", "x-b", "x-c")
		// The test gets the signal too, so that it goes on even if aiplam did not handle it.
		got := make(chan os.Signal, 1)
		signal.Notify(got, sig)
		var errOut bytes.Buffer
		out := &interrupter{do: func() {
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Error(err)
			}
			<-got
			time.Sleep(100 * time.Millisecond) // for aiplam to notice it
		}}
		e.app.Stdout, e.app.Stderr = out, &errOut
		code := e.app.Run([]string{"add", "x", pb, "-u", "--yes"})
		signal.Stop(got)
		const msg = "interrupted: the command was completed"
		if code != ExitOK || out.do != nil || !strings.Contains(errOut.String(), msg) {
			t.Errorf("%v: exit %d\n%s%s", sig, code, out, &errOut)
		}
		for _, skill := range []string{"x-a", "x-b", "x-c"} {
			e.assertLink(filepath.Join(e.homeSkills(), skill), filepath.Join(pb, "skills", skill))
		}
		if n := len(e.profile(e.home, "default").Playbooks); n != 1 {
			t.Errorf("%v: %d playbooks registered", sig, n)
		}
		if _, errOut := e.mustRun(ExitOK, "status", "-u"); strings.Contains(errOut, "interrupted") {
			t.Errorf("%v: the interruption is told again:\n%s", sig, errOut)
		}
	}
}

// TestSecondInterruptionStops checks that a second interruption stops aiplam at once. It runs itself, interrupted
// twice.
func TestSecondInterruptionStops(t *testing.T) {
	const child = "AIPLAM_TEST_INTERRUPTED_TWICE"
	if os.Getenv(child) == "" {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(self, "-test.run=^TestSecondInterruptionStops$")
		cmd.Env = append(os.Environ(), child+"=1", "TMPDIR="+t.TempDir())
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("it was not stopped (%v):\n%s", err, out)
		}
		status, ok := exit.Sys().(syscall.WaitStatus)
		if !ok || !status.Signaled() || status.Signal() != syscall.SIGTERM {
			t.Fatalf("it was not stopped by the signal (%v):\n%s", err, out)
		}
		if !strings.Contains(string(out), "first one survived") {
			t.Fatalf("it was stopped by the first interruption:\n%s", out)
		}
		return
	}
	// Stopped, it cannot remove its temporary folder: it is in one of the test that runs it.
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	e.app.Stderr = &bytes.Buffer{}
	e.app.Stdout = &interrupter{do: func() {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		time.Sleep(200 * time.Millisecond)
		_, _ = os.Stdout.WriteString("first one survived\n")
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		time.Sleep(10 * time.Second)
	}}
	e.app.Run([]string{"add", "x", e.playbook("p", "x-a"), "-u", "--yes"})
}

// prompter is an output that calls do when the confirmation question is written.
type prompter struct {
	bytes.Buffer
	do func()
}

func (w *prompter) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if do := w.do; do != nil && strings.Contains(w.String(), "Proceed?") {
		w.do = nil
		go do()
	}
	return n, err
}

// TestInterruptedQuestion checks that an interruption while the confirmation question waits for an answer cancels the
// command, which changes nothing.
func TestInterruptedQuestion(t *testing.T) {
	e := newEnv(t)
	e.mustRun(ExitOK, "init", "-u", "-a", "standard")
	pb := e.playbook("p", "x-a")
	r, w, err := os.Pipe() // an input that never answers
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	got := make(chan os.Signal, 1)
	signal.Notify(got, syscall.SIGINT)
	defer signal.Stop(got)
	errOut := &prompter{do: func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			t.Error(err)
		}
	}}
	var out bytes.Buffer
	e.app.Stdout, e.app.Stderr, e.app.Stdin, e.app.Interactive = &out, errOut, r, true
	code := e.app.Run([]string{"add", "x", pb, "-u"})
	if code != ExitFailure || !strings.Contains(errOut.String(), "cancelled: nothing was changed.") ||
		strings.Contains(errOut.String(), "the command was completed") {
		t.Fatalf("exit %d\n%s%s", code, &out, errOut)
	}
	e.assertMissing(filepath.Join(e.homeSkills(), "x-a"))
}
