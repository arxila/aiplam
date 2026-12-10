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

// Package term tells whether the standard streams are terminals, and whether they can show colors.
package term

import "os"

// Colors reports whether colors (ANSI escape sequences) can be written to f: whether f is a terminal, other than a
// dumb one (TERM=dumb), that shows them. On Windows, it turns on their processing in the console, which older
// consoles need, and reports false when that fails. It never reports true for a pipe or a file.
func Colors(f *os.File) bool {
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return colors(f)
}

// IsTerminal reports whether f is a terminal (on Windows, a console, as in Windows Terminal), so that a user can answer
// a question there. A pipe or a file is not, and neither may be a terminal emulator that is not a console on Windows,
// such as an older mintty (current Git Bash windows are consoles behind the scenes).
func IsTerminal(f *os.File) bool {
	return isTerminal(f)
}

// KeyMode puts the terminal f (on Windows, the console) in a mode where each key is read as soon as it is typed,
// without waiting for Enter and without echoing it; interruptions (Ctrl+C) still interrupt. What was typed before is
// discarded, so that it does not answer a question asked afterwards. The returned function puts the terminal back as it
// was, discarding the input already waiting (the rest of a key that sends several bytes, such as an arrow key); what is
// typed afterwards is read as usual by the program that reads next, such as the shell. It fails when f is not a
// terminal, or its mode cannot be changed.
func KeyMode(f *os.File) (restore func(), err error) {
	return keyMode(f)
}

// Restore gives back to the consoles whose mode Colors changed (on Windows) the mode they had, so that aiplam leaves
// them as it found them. Call it before exiting.
func Restore() {
	restore()
}
