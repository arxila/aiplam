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

//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

// TestExecutableColors checks that colors are written to a terminal, and only to the stream that is one, unless
// NO_COLOR or TERM says otherwise.
func TestExecutableColors(t *testing.T) {
	home := t.TempDir()
	project := subfolder(t, home, "project")
	if code, _, errOut := runAiplam(t, home, project, nil, "init", ".", "-a", "standard"); code != 0 {
		t.Fatal(errOut)
	}
	for _, c := range []struct {
		env    []string
		colors bool
	}{
		{nil, true},
		{[]string{"NO_COLOR="}, true}, // empty: as if it were not there
		{[]string{"NO_COLOR=1"}, false},
		{[]string{"TERM=dumb"}, false},
	} {
		// The standard output is a terminal, and the error output is not; then, the other way around.
		for _, args := range [][]string{{"status"}, {"nope"}} {
			master, terminal := openTerminal(t)
			cmd := aiplam(t, home, project, c.env, args...)
			var other bytes.Buffer
			cmd.Stdout, cmd.Stderr = terminal, &other
			if args[0] == "nope" {
				cmd.Stdout, cmd.Stderr = &other, terminal
			}
			_ = cmd.Run()
			got := readTerminal(t, master, terminal)
			if !strings.Contains(got, "Everything is up to date.") && !strings.Contains(got, "unknown command") {
				t.Errorf("%v %v: %q", c.env, args, got)
			}
			if strings.Contains(got, "\x1b[") != c.colors {
				t.Errorf("%v %v: want colors %v: %q", c.env, args, c.colors, got)
			}

			// The same message where there is no terminal, while the other stream is one.
			master, terminal = openTerminal(t)
			cmd = aiplam(t, home, project, c.env, args...)
			cmd.Stdout, cmd.Stderr = &other, terminal
			if args[0] == "nope" {
				cmd.Stdout, cmd.Stderr = terminal, &other
			}
			_ = cmd.Run()
			readTerminal(t, master, terminal)
			if other.Len() == 0 || strings.Contains(other.String(), "\x1b[") {
				t.Errorf("%v %v: colors where there is no terminal: %q", c.env, args, &other)
			}
		}
	}
}

// readTerminal returns what was written to terminal, which it closes.
func readTerminal(t *testing.T, master, terminal *os.File) string {
	t.Helper()
	const end = "<end of the output>"
	got := make(chan string, 1)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for !strings.Contains(b.String(), end) {
			n, err := master.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		got <- b.String()
	}()
	if _, err := terminal.WriteString(end); err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer terminal.Close()
	select {
	case s := <-got:
		return strings.TrimSuffix(s, end)
	case <-time.After(10 * time.Second):
		t.Fatal("nothing can be read from the terminal")
		return ""
	}
}
