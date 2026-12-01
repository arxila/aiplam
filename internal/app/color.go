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

import "fmt"

// Styles for paint: SGR parameters of ANSI escape sequences. Only the basic colors are used, which terminal themes
// adapt to light and dark backgrounds; and colors never carry meaning alone (WARNING:, ERROR:, + and - stay).
const (
	styleWarning   = "1;33" // bold yellow
	styleError     = "1;31" // bold red
	styleAttention = "33"   // yellow
	styleGood      = "32"   // green
	styleAdded     = "32"   // green
	styleRemoved   = "31"   // red
	styleEnabled   = "32"   // green: the mark of enabled profiles
	styleHint      = "33"   // yellow: what to do next
	styleHeader    = "1"    // bold
)

// paint returns text in style when on (the stream it is written to shows colors, see App.ColorOut), or as it is.
func paint(on bool, style, text string) string {
	if !on {
		return text
	}
	return "\x1b[" + style + "m" + text + "\x1b[0m"
}

// hintf prints a line on what to do next, as a hint.
func (a *App) hintf(format string, args ...any) {
	a.printf("%s\n", a.paintOut(styleHint, fmt.Sprintf(format, args...)))
}

// headerf prints a header line.
func (a *App) headerf(format string, args ...any) {
	a.printf("%s\n", a.paintOut(styleHeader, fmt.Sprintf(format, args...)))
}

// paintOut returns text in style for the standard output, and paintErr for the error output.
func (a *App) paintOut(style, text string) string { return paint(a.ColorOut, style, text) }
func (a *App) paintErr(style, text string) string { return paint(a.ColorErr, style, text) }
