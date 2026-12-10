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

// Package app implements aiplam's command line: argument parsing, the commands and their output.
package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
	"arxila.io/aiplam/internal/gitinfo"
	"arxila.io/aiplam/internal/playbook"
	"arxila.io/aiplam/internal/term"
)

// sourceVersion is the version of this source code. The Makefile reads it from here.
const sourceVersion = "1.3.0-dev"

// Version is aiplam's version: the one set at build time with -ldflags "-X arxila.io/aiplam/internal/app.Version=..."
// (as the Makefile does), or else the module version recorded by the go command when it is a release (for example,
// by 'go install arxila.io/aiplam/cmd/aiplam@v1.2.3'), or else sourceVersion.
var Version string

func init() {
	Version = resolveVersion(Version, debug.ReadBuildInfo)
}

// resolveVersion returns the version to report, given the one set at build time (or "") and the build information.
func resolveVersion(set string, buildInfo func() (*debug.BuildInfo, bool)) string {
	if set != "" {
		return set
	}
	if info, ok := buildInfo(); ok && isRelease(info.Main.Version) {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return sourceVersion
}

// pseudoVersion matches the end of a Go pseudo-version, such as v1.0.1-0.20261201235544-a5fb568ef6d6: the time and
// commit the go command takes from git when building a commit that no release tag names.
var pseudoVersion = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}$`)

// isRelease reports whether a module version recorded by the go command names a release: not empty, not "(devel)",
// not a pseudo-version (which takes the last release before the commit, not the version being developed), and not a
// build with uncommitted changes ("+dirty").
func isRelease(version string) bool {
	return version != "" && version != "(devel)" && !strings.Contains(version, "+") && !pseudoVersion.MatchString(version)
}

// Copyright is the copyright line shown in the help.
const Copyright = "(c) 2026 Arxila OSS - https://aiplam.arxila.io"

// Exit codes.
const (
	ExitOK      = 0
	ExitFailure = 1 // an error, a cancelled operation, or (status) something needs attention
	ExitUsage   = 2 // invalid command line
)

// App runs aiplam commands. Its fields make it testable without touching the real home folder.
type App struct {
	// Home is the user's home folder: a leading "~" stands for it, it is the user managed folder when it is managed,
	// and the search for a managed folder stops there.
	Home string
	// Cwd is the current folder, where the search for a managed folder starts.
	Cwd    string
	Stdout io.Writer
	Stderr io.Writer
	Git    *gitinfo.Reader
	// AppData is the value of the APPDATA environment variable, for target folders under %APPDATA% (Windows).
	AppData string
	// GOOS is the operating system the agent templates are resolved for.
	GOOS string
	// Profiles are the profiles given with --profile (commands then act on them instead of the enabled profile). Run
	// sets them.
	Profiles []string
	// Managed is the managed folder commands act on (it holds the .aiplam folder). Run, or the command, sets it.
	Managed string
	// Sandbox, when set, is the only folder managed folders can be in: commands refuse any other. scripts/sandbox.sh
	// sets it, with the AIPLAM_SANDBOX environment variable, so that trying aiplam there cannot change the real
	// configuration, such as ~/.aiplam, even when run from a folder outside the sandbox or given one.
	Sandbox string
	// FileLinks reports whether links to files can be created (see fsutil.FileLinksAllowed, the default when nil).
	// When they cannot, the artifacts that are files are not linked, with a warning.
	FileLinks func() bool
	// Stdin is where the answers to questions are read from.
	Stdin io.Reader
	// Interactive says whether questions can be asked: whether Stdin is a terminal, where a user can answer them, and
	// Stdout and Stderr too, where the user sees the changes asked about and the question. New sets it.
	Interactive bool
	// ColorOut and ColorErr say whether colors are written to Stdout and Stderr: New sets them when each one is a
	// terminal that shows them (see term.Colors), unless the NO_COLOR environment variable is set and not empty.
	ColorOut, ColorErr bool

	fileLinks    *bool // the cached answer of FileLinks
	user         bool  // whether --user was given
	yes          bool  // whether --yes was given
	elsewhere    bool  // whether the managed folder is not the one commands run from the current folder would use
	managedShown bool  // whether the "Managed folder: ..." line has been printed
	gitWarned    bool
	locked       bool // whether the command holds the lock of the managed folder
	// interrupt is closed when an interruption is received while the command holds the lock (see lock), so that
	// confirm can stop waiting for an answer; askedOff says that confirm cancelled the command, so that an
	// interruption needs no warning.
	interrupt chan struct{}
	askedOff  bool
}

// New returns an App for the current user, working directory and standard streams.
func New() (*App, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("cannot determine the home folder: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("cannot determine the current folder: %w", err)
	}
	// Resolve links (for example /var -> /private/var on macOS) so that home matches the canonical paths of the
	// folders under it; and so is APPDATA (which also gets long names instead of short ones, on Windows), so that
	// paths under it are shown under home ('~\...') when it is inside it, as usual.
	appData := os.Getenv("APPDATA")
	if appData != "" {
		appData = fsutil.Canonical(appData)
	}
	a := &App{Home: fsutil.Canonical(home), Cwd: cwd, Stdout: os.Stdout, Stderr: os.Stderr, Git: gitinfo.NewReader(),
		AppData: appData, GOOS: runtime.GOOS, Stdin: os.Stdin,
		Interactive: term.IsTerminal(os.Stdin) && term.IsTerminal(os.Stdout) && term.IsTerminal(os.Stderr)}
	if os.Getenv("NO_COLOR") == "" { // https://no-color.org
		a.ColorOut, a.ColorErr = term.Colors(os.Stdout), term.Colors(os.Stderr)
	}
	if sandbox := os.Getenv("AIPLAM_SANDBOX"); sandbox != "" {
		a.Sandbox = fsutil.Canonical(sandbox)
	}
	return a, nil
}

// checkSandbox fails when a sandbox is set and the managed folder is outside it.
func (a *App) checkSandbox() error {
	if a.Sandbox == "" || fsutil.Within(fsutil.Canonical(a.Managed), a.Sandbox) {
		return nil
	}
	return fmt.Errorf("managed folder '%s' is outside the aiplam sandbox ('%s'), so it is not used: run aiplam from "+
		"a folder inside the sandbox, or unset AIPLAM_SANDBOX", a.Managed, a.Sandbox)
}

type command struct {
	name    string
	summary string
	usage   string
	run     func(a *App, args []string) error
	// profiles says whether the command takes --profile.
	profiles bool
	// resolves says whether the command finds the managed folder itself (init, status and list), instead of Run.
	resolves bool
	// readOnly says whether the command changes nothing, so it does not take the lock.
	readOnly bool
	// confirms says whether the command asks before changing links, so it takes --yes.
	confirms bool
}

var commands []command

func init() {
	commands = []command{
		{name: "init", summary: "make a folder a managed folder: its .aiplam folder and first profiles",
			usage: initUsage, run: (*App).cmdInit, profiles: true, resolves: true},
		{name: "status", summary: "show the managed folder, its enabled profiles, and anything that needs attention",
			usage: statusUsage, run: (*App).cmdStatus, resolves: true, readOnly: true},
		{name: "list", summary: "list the artifacts linked in the target folders of the enabled profiles",
			usage: listUsage, run: (*App).cmdList, resolves: true, readOnly: true},
		{name: "add", summary: "register a playbook and link its artifacts", usage: addUsage, run: (*App).cmdAdd,
			profiles: true, confirms: true},
		{name: "update", summary: "link new artifacts of a playbook and unlink deleted ones", usage: updateUsage,
			run: (*App).cmdUpdate, profiles: true, confirms: true},
		{name: "remove", summary: "unlink a playbook's artifacts and unregister it", usage: removeUsage,
			run: (*App).cmdRemove, profiles: true, confirms: true},
		{name: "profile", summary: "manage profiles: list, show, add, remove, enable, disable, switch", usage: profileUsage,
			run: (*App).cmdProfile, confirms: true},
	}
}

func (a *App) mainUsage() string {
	var b strings.Builder
	fmt.Fprintf(&b, "aiplam %s - AI Playbook Manager\n%s\n\n", Version, Copyright)
	b.WriteString("" +
		"Links the artifacts of AI playbooks (git repositories shared by a team), such as skills, from your local clones\n" +
		"into folders where coding agents read them (.agents/skills, .claude/skills, ...): symbolic links (on Windows,\n" +
		"directory junctions for folders, and symbolic links for files, which need developer mode or administrator\n" +
		"rights: without either, files are skipped with a warning).\n" +
		`
Usage: aiplam <command> [arguments]

Commands:
`)
	for _, c := range commands {
		fmt.Fprintf(&b, "  %-8s %s\n", c.name, c.summary)
	}
	b.WriteString(`
How it works:
  - a managed folder is a folder with a .aiplam folder, which holds aiplam's configuration for it: usually the home
    folder (the user managed folder) and folders where agent sessions start, such as a project's top folder;
  - commands use the nearest managed folder from the current folder up to the home folder; when there is none, the
    home folder, if it is managed;
  - the configuration holds profiles: working scopes (a client, a team, a kind of work...), each with its target
    folders (where it links each artifact kind: skills, subagents, rules...) and its registered playbooks;
  - the target folders are given by hand, or taken from an agent template (` + "`--agent claude`" + `, ...);
  - aiplam links the artifacts of the playbooks of the enabled profiles into their target folders, so updating a
    playbook only takes switching its checkout to another tag and running 'aiplam update'.

`)
	b.WriteString(wrapWords("Agent templates: "+config.TemplateList()+". 'aiplam profile --help' shows their target "+
		"folders.", helpWidth) + "\n")
	b.WriteString(`
Options:
  -u, --user                 use the user managed folder (the home folder, e.g. /home/username)
  -p, --profile PROFILE,...  for add, update and remove: the profiles to act on; for init: the profiles to create
  -y, --yes                  for add, update, remove and profile: make the changes to links without asking (needed
                             without a terminal, as in scripts and git hooks, or with the output redirected)

Getting started:
  aiplam init --user --agent claude                   # ~ as managed folder, with a profile for Claude Code
  aiplam add arxila ~/Workspace/arxila-ai-playbook    # register a playbook and link its artifacts
  aiplam list

Run 'aiplam <command> --help' for a command's help, and 'aiplam --version' for the version.
`)
	return b.String()
}

// helpWidth is the width of the help texts.
const helpWidth = 120

// wrapWords wraps text at its spaces into lines of at most width characters (longer words are not split).
func wrapWords(text string, width int) string {
	var b strings.Builder
	line := 0
	for i, word := range strings.Fields(text) {
		switch {
		case i == 0:
		case line+1+len(word) > width:
			b.WriteString("\n")
			line = 0
		default:
			b.WriteString(" ")
			line++
		}
		b.WriteString(word)
		line += len(word)
	}
	return b.String()
}

// templatesHelp describes the agent templates and their target folders, from the templates table.
func templatesHelp() string {
	var b strings.Builder
	for _, t := range config.TemplateTable {
		name := t.Name
		if t.Standard {
			name += " (and " + t.Name + config.StandardVariant + ")"
		}
		fmt.Fprintf(&b, "  %s: %s\n", name, t.Product)
		for _, tt := range t.Targets {
			user := "not in the user managed folder"
			if tt.User != "" {
				user = "~/" + tt.User
				if tt.UserWindows != "" {
					user += " (Windows: " + tt.UserWindows + ")"
				}
			}
			project := "not in projects"
			if tt.Project != "" {
				project = tt.Project
			}
			fmt.Fprintf(&b, "    %-13s %s, %s\n", tt.Kind, project, user)
		}
	}
	fmt.Fprintf(&b, "  The %s variants link skills into .agents/skills instead (in projects and in ~).\n",
		config.StandardVariant)
	return b.String()
}

// Run runs the command line args (without the program name) and returns the exit code.
func (a *App) Run(args []string) int {
	if len(args) == 0 {
		args = []string{"--help"} // the same as 'aiplam --help'
	}
	args, opts, err := extractGlobal(args)
	if err != nil {
		return a.exitCode(err, "Run 'aiplam --help' for help.\n")
	}
	a.Profiles, a.user, a.yes = opts.profiles, opts.user, opts.yes
	a.Managed, a.managedShown, a.elsewhere, a.locked = "", false, false, false
	a.interrupt, a.askedOff = nil, false
	if len(args) == 0 { // only global options
		return a.exitCode(usagef("no command given: --user, --profile and --yes go with a command, as in 'aiplam "+
			"status --user'"), "Run 'aiplam --help' for the commands.\n")
	}
	switch args[0] {
	case "-h", "--help", "help":
		if len(args) > 1 {
			for _, c := range commands {
				if c.name == args[1] {
					fmt.Fprint(a.Stdout, c.usage)
					return ExitOK
				}
			}
			a.errorf("unknown command: %s", args[1])
			fmt.Fprint(a.Stderr, "\nRun 'aiplam --help' for the commands.\n")
			return ExitUsage
		}
		fmt.Fprint(a.Stdout, a.mainUsage())
		return ExitOK
	case "-v", "--version", "version":
		fmt.Fprintf(a.Stdout, "aiplam %s\n", Version)
		return ExitOK
	}
	for _, c := range commands {
		if c.name != args[0] {
			continue
		}
		for _, arg := range args[1:] {
			if arg == "--" {
				break
			}
			if arg == "-h" || arg == "--help" {
				fmt.Fprint(a.Stdout, c.usage)
				return ExitOK
			}
		}
		if len(a.Profiles) > 0 && !c.profiles {
			return a.exitCode(usagef("'aiplam %s' does not take --profile", c.name), c.usage)
		}
		if a.yes && !c.confirms {
			return a.exitCode(usagef("'aiplam %s' does not take --yes", c.name), c.usage)
		}
		if !c.resolves {
			if err := a.resolveManaged(a.Cwd); err != nil {
				return a.exitCode(err, c.usage)
			}
			if err := a.checkSandbox(); err != nil {
				return a.exitCode(err, c.usage)
			}
		}
		// Commands that change the configuration or the links run one at a time per managed folder (init takes the
		// lock itself, once it knows the managed folder).
		if !c.resolves && !c.readOnly {
			unlock, err := a.lock()
			if err != nil {
				return a.exitCode(err, c.usage)
			}
			defer unlock()
			a.locked = true
		}
		return a.exitCode(c.run(a, args[1:]), c.usage)
	}
	if strings.HasPrefix(args[0], "-") {
		a.errorf("unknown option: %s", args[0])
	} else {
		a.errorf("unknown command: %s", args[0])
	}
	fmt.Fprint(a.Stderr, "\nRun 'aiplam --help' for the commands.\n")
	return ExitUsage
}

// globalOptions are the options that Run removes from the command line before running a command.
type globalOptions struct {
	profiles []string // --profile/-p (repeatable, each a comma-separated list)
	user     bool     // --user/-u
	yes      bool     // --yes/-y
}

// extractGlobal removes the --profile/-p, --user/-u and --yes/-y options (allowed anywhere before "--") from args and
// returns them.
func extractGlobal(args []string) ([]string, globalOptions, error) {
	var opts globalOptions
	var rest, profiles []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch {
		case arg == "--user" || arg == "-u":
			opts.user = true
		case arg == "--yes" || arg == "-y":
			opts.yes = true
		case arg == "--profile" || arg == "-p":
			if i+1 >= len(args) {
				return nil, opts, usagef("option %s needs a value", arg)
			}
			i++
			profiles = append(profiles, args[i])
		case strings.HasPrefix(arg, "--profile=") || strings.HasPrefix(arg, "-p="):
			_, v, _ := strings.Cut(arg, "=")
			profiles = append(profiles, v)
		default:
			rest = append(rest, arg)
		}
	}
	if len(profiles) > 0 {
		names, err := profileNameList(profiles)
		if err != nil {
			return nil, opts, err
		}
		opts.profiles = names
	}
	return rest, opts, nil
}

// resolveManaged sets a.Managed: the home folder with --user, or else the managed folder that applies to start (see
// config.FindManaged). It fails when there is none.
func (a *App) resolveManaged(start string) error {
	home := fsutil.Canonical(a.Home)
	if a.user {
		a.Managed = home
		if !config.IsManaged(home) {
			return fmt.Errorf("the home folder '%s' is not a managed folder (%s is missing): make it one with "+
				"'aiplam init --user --agent <agent>' first", a.pretty(home), a.pretty(config.Dir(home)))
		}
		return nil
	}
	managed, ok := config.FindManaged(a.absPathAsGiven(start), home)
	if !ok {
		return fmt.Errorf("no managed folder applies to '%s': none was found from it up to the home folder, and the "+
			"home folder is not one either. Make one with 'aiplam init <folder> --agent <agent>' (or 'aiplam init "+
			"--user --agent <agent>', for the home folder) first", a.pretty(a.absPathAsGiven(start)))
	}
	a.Managed = managed
	return nil
}

// isUser reports whether the managed folder is the user managed folder (the home folder).
func (a *App) isUser() bool {
	return fsutil.SamePath(a.Managed, fsutil.Canonical(a.Home))
}

// showManaged prints, once per command, the managed folder whose configuration the command uses.
func (a *App) showManaged() {
	if a.managedShown {
		return
	}
	a.managedShown = true
	if a.isUser() {
		a.headerf("Managed folder: %s (user managed folder)", a.pretty(a.Managed))
	} else {
		a.headerf("Managed folder: %s", a.pretty(a.Managed))
	}
}

// lockName is the name of the lock file in the .aiplam folder; ignoreName, of the file that keeps it (and the
// temporary files of interrupted saves) out of git, for when the .aiplam folder is committed.
const (
	lockName   = ".lock"
	ignoreName = ".gitignore"
)

// removeNewConfigDir removes what a failed init wrote in the .aiplam folder it created, while it still holds the lock:
// the .gitignore files, the local folder, temporary files of interrupted saves, and the lock file (see fsutil.Lock). On
// Windows, the lock file cannot be removed while it is open: removeNewConfigDirAfter does it. The lock file goes last:
// once it is removed, another command can lock a new one while this init finishes; all that is left then is removing
// the folder, which fails, leaving it, once that command has written in it.
func removeNewConfigDir(dir string) {
	// The folder's entries, not a pattern made from its path, which may hold characters special in patterns.
	local := filepath.Join(dir, config.LocalDirName)
	for _, d := range []string{dir, local} {
		if items, err := os.ReadDir(d); err == nil {
			for _, item := range items {
				if strings.HasSuffix(item.Name(), ".tmp") {
					_ = os.Remove(filepath.Join(d, item.Name()))
				}
			}
		}
	}
	_ = os.Remove(filepath.Join(local, ignoreName))
	_ = os.Remove(local) // only if empty
	for _, name := range []string{ignoreName, lockName} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// removeNewConfigDirAfter finishes removing the .aiplam folder of a failed init, once the lock is released: on Windows,
// the lock file (which fails if another command has opened it meanwhile; elsewhere, it is already gone, and a lock
// file there now is another command's), and then the folder, only if that leaves it empty.
func removeNewConfigDirAfter(dir string) {
	if runtime.GOOS == "windows" {
		_ = os.Remove(filepath.Join(dir, lockName))
	}
	_ = os.Remove(dir)
}

// lock makes sure that no other aiplam command changes the managed folder while this one runs, and defers the first
// interruption (Ctrl+C) until it ends, so that the links and the configuration stay consistent: changes take
// milliseconds. A second interruption stops aiplam at once. It does nothing for a folder without a .aiplam folder (the
// command then fails, as it is not set up). The returned function releases the lock and reports an interruption
// received meanwhile.
func (a *App) lock() (func(), error) {
	dir := config.Dir(a.Managed)
	if !fsutil.IsDir(dir) {
		return func() {}, nil
	}
	if err := a.checkInside(dir, a.Managed, config.DirName, "its configuration"); err != nil {
		return nil, err
	}
	if local := config.LocalDir(a.Managed); exists(local) {
		if err := a.checkInside(local, a.Managed, config.DirName+"/"+config.LocalDirName, "its configuration"); err != nil {
			return nil, err
		}
	}
	unlock, err := fsutil.Lock(filepath.Join(dir, lockName))
	if errors.Is(err, fsutil.ErrLocked) {
		return nil, fmt.Errorf("another aiplam command is changing managed folder '%s': try again when it ends",
			a.pretty(a.Managed))
	}
	if err != nil {
		return nil, fmt.Errorf("cannot lock managed folder '%s': %w", a.pretty(a.Managed), err)
	}
	// Only when nothing is there: never through a link, which could lead outside the managed folder.
	if ignore := filepath.Join(dir, ignoreName); !exists(ignore) {
		if f, err := os.OpenFile(ignore, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
			_, _ = f.WriteString("# aiplam's lock file, and temporary files of interrupted saves.\n/" + lockName +
				"\n/*.tmp\n")
			_ = f.Close()
		}
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	interrupt := make(chan struct{})
	a.interrupt, a.askedOff = interrupt, false
	var got atomic.Bool
	go func() {
		select {
		case <-interrupted:
			got.Store(true)
			signal.Stop(interrupted) // a second interruption is handled as usual: it stops aiplam
			close(interrupt)
		case <-done:
		}
	}()
	return func() {
		close(done)
		signal.Stop(interrupted)
		unlock()
		if got.Load() && !a.askedOff {
			a.warnf("interrupted: the command was completed first, so that links and configuration stay consistent.")
		}
	}, nil
}

// exists reports whether something (even a broken link) is at path.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// errSilent signals a failure whose messages have already been printed.
var errSilent = errors.New("failed")

func (a *App) exitCode(err error, usage string) int {
	if err == nil {
		return ExitOK
	}
	var ue *usageError
	if errors.As(err, &ue) {
		a.errorf("%s", ue.msg)
		// Only the synopsis: the full help is a --help away.
		if synopsis, _, ok := strings.Cut(usage, "\n\n"); ok && strings.HasPrefix(usage, "Usage: aiplam ") {
			name, _, _ := strings.Cut(strings.TrimPrefix(usage, "Usage: aiplam "), " ")
			usage = synopsis + "\n\nRun 'aiplam " + name + " --help' for details.\n"
		}
		fmt.Fprint(a.Stderr, "\n"+usage)
		return ExitUsage
	}
	if !errors.Is(err, errSilent) {
		a.errorf("%s", err)
	}
	return ExitFailure
}

func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.Stdout, format, args...) }

func (a *App) warnf(format string, args ...any) {
	fmt.Fprintf(a.Stderr, "%s "+format+"\n", append([]any{a.paintErr(styleWarning, "WARNING:")}, args...)...)
}

func (a *App) errorf(format string, args ...any) {
	fmt.Fprintf(a.Stderr, "%s "+format+"\n", append([]any{a.paintErr(styleError, "ERROR:")}, args...)...)
}

// pretty shortens paths under the home folder to "~/..." for display.
func (a *App) pretty(path string) string {
	if a.Home == "" {
		return path
	}
	rel, err := filepath.Rel(a.Home, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return path
	}
	if rel == "." {
		return "~"
	}
	return "~" + string(filepath.Separator) + rel
}

// absPath resolves a path given on the command line: "~" is expanded and relative paths are taken from the current
// folder; symbolic links are resolved when the path exists.
func (a *App) absPath(path string) string {
	return fsutil.Canonical(a.absPathAsGiven(path))
}

// absPathAsGiven returns a path given on the command line as an absolute, cleaned path ("~" expanded, relative paths
// taken from the current folder), without resolving links.
func (a *App) absPathAsGiven(path string) string {
	path = fsutil.ExpandHome(path, a.Home)
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.Cwd, path)
	}
	return filepath.Clean(path)
}

// version returns the version of a playbook folder, warning once when git is not available.
func (a *App) version(folder string) gitinfo.Version {
	if !a.Git.Available() {
		if !a.gitWarned {
			a.warnf("git was not found in the PATH: playbook versions are shown as unknown.")
			a.gitWarned = true
		}
		return gitinfo.Version{}
	}
	return a.Git.Read(folder)
}

// hint returns an aiplam command line to suggest to the user, acting on the managed folder of the command: with --user
// when it was given (or the managed folder, given as a folder, is the user one), or run from inside the managed folder
// when the current folder leads to another one.
func (a *App) hint(command string) string {
	switch {
	case a.user || (a.elsewhere && a.isUser()):
		return "aiplam " + command + " --user"
	case a.elsewhere:
		// On Windows, pushd: unlike cd in cmd, it also changes the drive, and PowerShell has it too.
		cd := "cd "
		if runtime.GOOS == "windows" {
			cd = "pushd "
		}
		return cd + shellPath(runtime.GOOS, a.pretty(a.Managed), a.Managed) + " && aiplam " + command
	}
	return "aiplam " + command
}

// shellPath returns a path to paste in a shell on the operating system goos. On Windows, it is the absolute path (cmd
// does not expand "~"), in double quotes when it holds spaces or characters that cmd or PowerShell treat specially
// (Windows paths cannot hold double quotes, and backslashes are not escapes there); but in single quotes, doubling
// those in it, when it holds '$' or '`', which PowerShell (Windows' usual shell) would still expand inside double
// quotes. No quoting suits both shells then (cmd does not take single quotes), nor for '%' in cmd, which may expand
// '%NAME%' even inside double quotes. Elsewhere, it is pretty (the path, shortened with "~") when it needs no quoting,
// or else the absolute path in double quotes, escaped for POSIX shells ("~" is not expanded inside quotes).
func shellPath(goos, pretty, abs string) string {
	if goos == "windows" {
		switch {
		case strings.ContainsAny(abs, "$`"):
			return "'" + strings.ReplaceAll(abs, "'", "''") + "'"
		case strings.ContainsAny(abs, " \t&|()<>^%!;,=`$'@{}#+"):
			return `"` + abs + `"`
		}
		return abs
	}
	if !strings.ContainsAny(pretty, " \t'\"$`\\;&|()<>*?[]#!{}") {
		return pretty
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")
	return `"` + r.Replace(abs) + `"`
}

// shellArg returns an argument that is not a path (such as a playbook's id) to paste in a shell on the operating system
// goos, quoted as shellPath does when it needs it. A '@' alone (as in ids) does not, as ids never start with it.
func shellArg(goos, arg string) string {
	if bare := strings.ReplaceAll(arg, "@", ""); shellPath(goos, bare, bare) == bare {
		return arg
	}
	return shellPath(goos, arg, arg)
}

// loadConfig loads the enabled profiles and fails when there is no configuration, or it is not valid. A command that
// changes the managed folder (it holds its lock) first moves the configuration of an earlier version, if it is one.
func (a *App) loadConfig() (*config.Config, error) {
	conf, err := config.LoadConfig(a.Managed, a.isUser())
	if errors.Is(err, config.ErrNotInitialized) {
		return nil, a.notInitialized()
	}
	a.showManaged()
	file := a.pretty(config.ConfigFile(a.Managed))
	var broken *config.ProfileError
	if errors.As(err, &broken) {
		return nil, errors.New(a.brokenLegacy(broken))
	}
	if err != nil {
		advice := "fix it by hand"
		if a.localUnusable() {
			advice = a.enabledAdvice()
		}
		return nil, fmt.Errorf("%s: %w; %s", file, err, strings.TrimSuffix(advice, "."))
	}
	if errs := conf.Validate(a.Managed, a.isUser()); len(errs) > 0 {
		for _, e := range errs {
			a.errorf("%s: %s", file, e)
		}
		a.errorf("%s", a.enabledAdvice())
		return nil, errSilent
	}
	for _, name := range conf.Dropped {
		a.warnf("%s; '%s' reports those that are broken.", a.droppedText(name), a.hint("status"))
	}
	if conf.Migrate && a.locked {
		if err := config.CheckWritable(a.Managed, config.EnabledFile(a.Managed)); err != nil {
			return nil, err
		}
		if err := config.SaveConfig(a.Managed, conf); err != nil {
			return nil, fmt.Errorf("cannot move the enabled profiles from %s to %s: %w", file,
				a.pretty(config.EnabledFile(a.Managed)), err)
		}
		a.printf("Moved the enabled profiles from %s (not used any more) to %s\n", file,
			a.pretty(config.EnabledFile(a.Managed)))
	}
	return conf, nil
}

// brokenLegacy tells that the configuration of an earlier version cannot be used because of a profile's file.
func (a *App) brokenLegacy(e *config.ProfileError) string {
	return fmt.Sprintf("%s: %v; fix it by hand (or delete it, leaving its links in place): it is needed to move the "+
		"enabled profiles from %s", a.profileFile(e.Name), e.Err, a.pretty(config.LegacyFile(a.Managed)))
}

// droppedText tells that a profile of the configuration of an earlier version is not enabled, as its file is missing.
func (a *App) droppedText(name string) string {
	return fmt.Sprintf("profile '%s' is no longer enabled, as its file does not exist (%s is missing): its links, if "+
		"any, are left in place", name, a.profileFile(name))
}

// enabledAdvice says what to do with a file of enabled profiles that is not valid.
func (a *App) enabledAdvice() string {
	if a.localUnusable() {
		return fmt.Sprintf("check that %s is a folder that can be read.", a.pretty(config.LocalDir(a.Managed)))
	}
	file := a.pretty(config.ConfigFile(a.Managed))
	return fmt.Sprintf("check that %s can be read, and fix it by hand (or delete it: no profile is enabled then, and the "+
		"links are left in place).", file)
}

// localUnusable reports whether it cannot even be told if there is a file of enabled profiles, as its folder is not one
// (or is a link that leads nowhere), or cannot be read.
func (a *App) localUnusable() bool {
	if config.CheckLocalDir(a.Managed) != nil {
		return true
	}
	_, err := os.Lstat(config.EnabledFile(a.Managed))
	return err != nil && !errors.Is(err, os.ErrNotExist)
}

// notInitialized returns the error for a managed folder without configuration.
func (a *App) notInitialized() error {
	arg := a.pretty(a.Managed)
	if a.isUser() {
		arg = "--user"
	}
	return fmt.Errorf("'%s' has a %s folder but no profiles: run 'aiplam init %s --agent <agent>' to set it up",
		a.pretty(a.Managed), config.DirName, arg)
}

// change is how the file of an enabled profile compares with the profile as it is linked.
type change int

const (
	unchanged change = iota
	redefined        // the file says something else
	gone             // the file does not exist
	unusable         // the file cannot be read, or is not valid
)

// compare compares the file of an enabled profile with the profile as it is linked. It returns the profile its file
// defines (when it is unchanged or redefined), and a text that tells the change.
func (a *App) compare(linked *config.Profile) (prof *config.Profile, c change, text string) {
	name := config.ProfileName(a.Managed, linked.Name)
	file := a.profileFile(name)
	prof, err := config.LoadProfile(a.Managed, name)
	if err == nil {
		if errs := prof.Validate(a.Managed, name, a.isUser()); len(errs) > 0 {
			err = errs[0]
		}
	}
	switch {
	case errors.Is(err, config.ErrNoProfile):
		return nil, gone, fmt.Sprintf("the enabled profile '%s' does not exist any more (%s is missing): its links are "+
			"those it had; '%s' removes them", linked.Name, file, a.hint("profile disable "+linked.Name))
	case err != nil:
		return nil, unusable, fmt.Sprintf("the file of the enabled profile '%s' cannot be used, so its links are those it "+
			"had: %s: %v; fix it by hand, and then run '%s'", linked.Name, file, err,
			a.hint("profile enable "+linked.Name))
	case !linked.Same(prof):
		return prof, redefined, fmt.Sprintf("profile '%s' has changed (%s) since it was enabled, so it has to be enabled "+
			"again: run '%s'", linked.Name, file, a.hint("profile enable "+name))
	}
	return prof, unchanged, ""
}

// warnChanged warns about the enabled profiles whose files have changed since they were enabled, except those named in
// except (which the command is about to enable or disable).
func (a *App) warnChanged(conf *config.Config, except ...string) {
	for _, linked := range conf.Enabled {
		skip := false
		for _, name := range except {
			skip = skip || config.SameProfile(a.Managed, linked.Name, name) || strings.EqualFold(linked.Name, name)
		}
		if skip {
			continue
		}
		if _, c, text := a.compare(linked); c != unchanged {
			a.warnf("%s.", text)
		}
	}
}

// profileState is a loaded profile.
type profileState struct {
	name    string
	prof    *config.Profile
	enabled bool              // whether it is enabled (its playbooks are linked)
	changed string            // for an enabled profile, how its file has changed since then, if it has (see compare)
	entries []playbook.Entry  // its playbooks
	targets []playbook.Target // its target folders, resolved
}

// group returns the profile's playbooks and targets.
func (s *profileState) group() playbook.Group {
	return playbook.Group{Profile: s.name, Entries: s.entries, Targets: s.targets}
}

// newProfileState builds the state of a loaded (valid) profile.
func (a *App) newProfileState(prof *config.Profile, enabled bool) (*profileState, error) {
	s := &profileState{name: prof.Name, prof: prof, enabled: enabled,
		entries: playbook.Entries(prof.Name, prof.Playbooks, a.Managed)}
	for _, t := range prof.Targets {
		dir, stop, err := config.TargetDir(a.Managed, t.Folder, a.AppData)
		if err == nil {
			err = a.checkInside(dir, stop, "target folder '"+t.Folder+"'", "links")
		}
		if err == nil {
			err = a.checkNotConfig(dir, t.Folder)
		}
		if err != nil {
			return nil, fmt.Errorf("profile '%s': %w", prof.Name, err)
		}
		s.targets = append(s.targets, playbook.Target{Kind: t.Kind, Folder: t.Folder, Dir: dir, Stop: stop,
			Config: config.Dir(a.Managed)})
	}
	if err := a.checkTargetsApart(s); err != nil {
		return s, &overlapError{err} // the state still serves to unlink it (see enabledProfiles)
	}
	return s, nil
}

// overlapError is the error of a profile whose target folders overlap (see checkTargetsApart): it cannot be used to
// link anything, but its links can still be told and removed, as ownership is decided for each link, at each place.
type overlapError struct{ err error }

func (e *overlapError) Error() string { return e.err.Error() }
func (e *overlapError) Unwrap() error { return e.err }

// checkTargetsApart fails when two target folders of a profile are the same folder, or one lies inside the other, once
// links are resolved (CheckTargets compares them as written), or when that cannot be told: every link goes to one of
// them, for one kind.
func (a *App) checkTargetsApart(s *profileState) error {
	x, y, ok, err := playbook.Overlapping(s.targets)
	if err != nil {
		return fmt.Errorf("profile '%s': %w", s.name, err)
	}
	if ok {
		return fmt.Errorf("profile '%s': target folders '%s' (%s) and '%s' (%s) are the same folder, or one is inside "+
			"the other, once links are resolved (they lead to '%s' and '%s'): every target folder must be a folder of "+
			"its own", s.name, x.Folder, x.Kind, y.Folder, y.Kind, a.pretty(fsutil.ResolveAsFar(x.Dir)),
			a.pretty(fsutil.ResolveAsFar(y.Dir)))
	}
	return nil
}

// checkNewTargets fails when a target folder of a profile being created leads where target folders must not, once
// links are resolved (see newProfileState), so that a profile is never saved that later commands refuse. Those that
// cannot be located yet (under %APPDATA%, while APPDATA is not set) are checked when they are used.
func (a *App) checkNewTargets(profile string, targets config.Targets) error {
	for _, t := range targets {
		dir, stop, err := config.TargetDir(a.Managed, t.Folder, a.AppData)
		if err != nil {
			continue
		}
		if err := a.checkInside(dir, stop, "target folder '"+t.Folder+"'", "links"); err != nil {
			return err
		}
		if err := a.checkNotConfig(dir, t.Folder); err != nil {
			return err
		}
	}
	// And, as loading checks them, no part of their paths is a file.
	s := &profileState{name: profile}
	for _, t := range targets {
		if dir, stop, err := config.TargetDir(a.Managed, t.Folder, a.AppData); err == nil {
			s.targets = append(s.targets, playbook.Target{Kind: t.Kind, Folder: t.Folder, Dir: dir, Stop: stop,
				Config: config.Dir(a.Managed)})
		}
	}
	if err := a.checkTargetsApart(s); err != nil {
		return err
	}
	return a.checkTargetFolders(s)
}

// checkNotConfig fails when dir, a target folder (as folder in its profile), once links are resolved, is the managed
// folder itself or lies inside its .aiplam folder, as the rules for target folders forbid however it is written: a
// folder under %APPDATA% can be either, when %APPDATA% holds the managed folder.
func (a *App) checkNotConfig(dir, folder string) error {
	resolved, err := fsutil.Resolve(dir)
	if err != nil {
		return err
	}
	top, err := fsutil.Resolve(a.Managed)
	if err != nil {
		return err
	}
	conf, err := fsutil.Resolve(config.Dir(a.Managed))
	if err != nil {
		return err
	}
	if info, err := os.Stat(resolved); err == nil {
		if topInfo, err := os.Stat(top); err == nil && os.SameFile(info, topInfo) {
			return fmt.Errorf("target folder '%s' is the managed folder '%s' itself", folder, a.pretty(a.Managed))
		}
	}
	if fsutil.Inside(resolved, conf) {
		return fmt.Errorf("target folder '%s' lies inside %s ('%s')", folder, config.DirName,
			a.pretty(config.Dir(a.Managed)))
	}
	return nil
}

// checkInside fails when dir, once the links on its way are resolved, does not lead inside top (the managed folder, or
// %APPDATA%), where aiplam keeps everything it writes. what names dir in the error, and writes what aiplam would write
// in it.
func (a *App) checkInside(dir, top, what, writes string) error {
	name := "managed folder '" + a.pretty(top) + "'"
	if !fsutil.SamePath(top, a.Managed) {
		name = "%APPDATA%"
	}
	resolved, err := fsutil.Resolve(dir)
	if err != nil {
		return fmt.Errorf("%s ('%s'): %w", what, a.pretty(dir), err)
	}
	resolvedTop, err := fsutil.Resolve(top)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if !fsutil.Inside(resolved, resolvedTop) {
		return fmt.Errorf("%s ('%s') leads outside %s, to '%s', through a link: aiplam only writes %s inside it; "+
			"replace the link with a folder, or move what it leads to inside %s", what, a.pretty(dir), name,
			a.pretty(resolved), writes, name)
	}
	return nil
}

// transition plans the link changes from the profiles in from to those in to for the playbooks in scope (see
// playbook.Transition). When links to files cannot be created, the plan skips them (see playbook.Plan.SkipFileLinks).
// Whether they can is only found out when the plan wants one, as finding it out creates a test link (on Windows).
//
// Undoing a failed change recreates the links it removed: without the rights, a link to a file made earlier (when
// they were available) cannot be recreated, and the failure to undo is reported (see undo).
func (a *App) transition(from, to []*profileState, scope map[playbook.Key]bool) (playbook.Plan, error) {
	plan, err := playbook.Transition(groups(from), groups(to), scope)
	if err == nil && plan.WantsFileLinks() && !a.fileLinksAllowed() {
		plan.SkipFileLinks()
	}
	return plan, err
}

// fileLinksAllowed reports, once per run, whether links to files can be created.
func (a *App) fileLinksAllowed() bool {
	if a.fileLinks == nil {
		check := a.FileLinks
		if check == nil {
			check = fsutil.FileLinksAllowed
		}
		allowed := check()
		a.fileLinks = &allowed
	}
	return *a.fileLinks
}

// skippedText describes the links to files a plan skips ("<count> artifact(s) <verb>", why, and one line per
// artifact).
func (a *App) skippedText(plan playbook.Plan, verb string) string {
	skipped := plan.Skipped()
	var b strings.Builder
	fmt.Fprintf(&b, "%d artifact(s) %s, as they are files and, on Windows, links to files need developer mode or "+
		"administrator rights; once you have either, '%s' shows what to update to link them:", len(skipped), verb,
		a.hint("status"))
	for _, s := range skipped {
		fmt.Fprintf(&b, "\n  %s (%s) of playbook %s -> %s", s.Name, s.Artifact, s.Playbook, a.pretty(s.Source))
	}
	return b.String()
}

// warnSkipped warns about the links to files a plan skips, if any.
func (a *App) warnSkipped(plan playbook.Plan) {
	if len(plan.Skipped()) > 0 {
		a.warnf("%s", a.skippedText(plan, "were not linked"))
	}
}

// groups returns the groups of profiles.
func groups(profiles []*profileState) []playbook.Group {
	var g []playbook.Group
	for _, s := range profiles {
		g = append(g, s.group())
	}
	return g
}

// state is what commands that act on profiles work with.
type state struct {
	conf    *config.Config
	enabled []*profileState // the enabled profiles, as they are linked
}

// profile returns the enabled profile named name, or nil.
func (st *state) profile(managed, name string) *profileState {
	for _, s := range st.enabled {
		if config.SameProfile(managed, s.name, name) {
			return s
		}
	}
	return nil
}

// profileFile returns the path of a profile's file, for display.
func (a *App) profileFile(profile string) string {
	return a.pretty(config.ProfileFile(a.Managed, profile))
}

// loadState loads every enabled profile.
func (a *App) loadState() (*state, error) {
	conf, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	st := &state{conf: conf}
	for _, linked := range conf.Enabled {
		s, err := a.linkedState(linked)
		if err != nil {
			return nil, err
		}
		st.enabled = append(st.enabled, s)
	}
	return st, nil
}

// linkedState builds the state of an enabled profile, as it is linked. It also returns the state when the profile's
// target folders overlap (see newProfileState).
func (a *App) linkedState(linked *config.Profile) (*profileState, error) {
	prof, c, text := a.compare(linked)
	if c == unchanged {
		linked = prof // the same, written as in its file
	}
	s, err := a.newProfileState(linked, true)
	if s != nil {
		s.changed = text
	}
	return s, err
}

// loadProfileState loads a profile and builds its state; it fails when the profile is missing or not valid.
func (a *App) loadProfileState(name string, enabled bool) (*profileState, error) {
	prof, err := a.loadProfile(name)
	if err != nil {
		return nil, err
	}
	return a.newProfileState(prof, enabled)
}

// loadProfile loads a profile and fails when it is missing or not valid.
func (a *App) loadProfile(profile string) (*config.Profile, error) {
	// The profile is known by its file's name ("work", even when given as "Work" on a file system that ignores case),
	// which its content must repeat, so that it is saved back to the same file.
	profile = config.ProfileName(a.Managed, profile)
	prof, err := config.LoadProfile(a.Managed, profile)
	if errors.Is(err, config.ErrNoProfile) {
		return nil, fmt.Errorf("profile '%s' does not exist ('%s' lists the profiles)", profile, a.hint("profile list"))
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w; fix it by hand", a.profileFile(profile), err)
	}
	if errs := prof.Validate(a.Managed, profile, a.isUser()); len(errs) > 0 {
		for _, e := range errs {
			a.errorf("%s: %s", a.profileFile(profile), e)
		}
		a.errorf("fix %s by hand.", a.profileFile(profile))
		return nil, errSilent
	}
	return prof, nil
}

// selectProfiles returns the profiles a command acts on: those given with --profile (enabled or not), or else the
// enabled profile, which must be the only one.
func (a *App) selectProfiles(st *state, verb string) ([]*profileState, error) {
	if len(a.Profiles) == 0 {
		switch len(st.enabled) {
		case 1:
			if s := st.enabled[0]; s.changed != "" {
				return nil, errors.New(s.changed)
			}
			return st.enabled, nil
		case 0:
			return nil, fmt.Errorf("no profile is enabled: choose the profile to %s with --profile", verb)
		}
		return nil, fmt.Errorf("%d profiles are enabled (%s): choose the profile to %s with --profile",
			len(st.enabled), profileNames(st.enabled), verb)
	}
	var selected []*profileState
	for _, name := range a.Profiles {
		if s := st.profile(a.Managed, name); s != nil {
			if s.changed != "" {
				return nil, errors.New(s.changed)
			}
			selected = append(selected, s)
			continue
		}
		if !config.ProfileExists(a.Managed, name) {
			return nil, fmt.Errorf("profile '%s' does not exist; create it with '%s' ('%s' lists the profiles)", name,
				a.hint("profile add "+name+" --agent <agent>"), a.hint("profile list"))
		}
		s, err := a.loadProfileState(name, st.conf.IsEnabled(a.Managed, name))
		if err != nil {
			return nil, err
		}
		selected = append(selected, s)
	}
	a.warnChanged(st.conf, namesOf(selected)...)
	return selected, nil
}

// withProfile returns a suggested aiplam command, with --profile when the profile has to be named (it is not the only
// enabled one).
func (a *App) withProfile(st *state, profile, command string) string {
	if len(st.enabled) == 1 && st.enabled[0].name == profile {
		return a.hint(command)
	}
	return a.hint(command + " --profile " + profile)
}

// replaceProfiles returns profiles with those named like one of updated replaced by it.
func replaceProfiles(profiles []*profileState, updated ...*profileState) []*profileState {
	out := append([]*profileState{}, profiles...)
	for i, p := range out {
		for _, u := range updated {
			if p.name == u.name {
				out[i] = u
			}
		}
	}
	return out
}

// profileNames returns the names of profiles, separated by commas.
func profileNames(profiles []*profileState) string {
	return quotedList(namesOf(profiles))
}

// quotedList lists names in messages, each quoted, as profile names always are: "'work', 'personal'".
func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = "'" + name + "'"
	}
	return strings.Join(quoted, ", ")
}

// notEnabledNote explains that a profile's playbooks are not linked.
func (a *App) notEnabledNote(profile string) string {
	return fmt.Sprintf("profile '%s' is not enabled (its playbooks are linked when it is enabled with '%s')", profile,
		a.hint("profile enable "+profile))
}

// templateCheck warns when a profile created from an agent template no longer has the template's targets.
func (a *App) templateCheck(s *profileState) {
	if s.prof.Agent == config.CustomAgent {
		return
	}
	targets, ok := config.TemplateTargets(s.prof.Agent, a.isUser(), a.GOOS)
	if !ok || targets.Same(s.prof.Targets) {
		return
	}
	var want []string
	for _, t := range targets {
		want = append(want, t.Kind+": "+t.Folder)
	}
	a.warnf("profile '%s': its target folders no longer match those of its agent template '%s' (%s); if they were "+
		"changed on "+
		"purpose, set 'agent: %s' in %s.", s.name, s.prof.Agent, strings.Join(want, ", "), config.CustomAgent,
		a.profileFile(s.name))
}

// targetList describes a profile's targets, one per line, indented.
func targetList(targets config.Targets) string {
	var b strings.Builder
	for _, kind := range targets.Kinds() {
		fmt.Fprintf(&b, "  %s: %s\n", kind, strings.Join(targets.Folders(kind), ", "))
	}
	return b.String()
}

// selectEntry finds the registered playbook of a profile that args designate:
//   - no argument: the playbook registered for the current folder (it must be the only one there);
//   - one argument: an id, else a name, else a folder, each of which must designate a single playbook;
//   - two arguments: a name and a folder, which must match a single registered playbook.
func (a *App) selectEntry(s *profileState, args []string) (playbook.Entry, error) {
	list := func(es []playbook.Entry) string {
		var ids []string
		for _, e := range es {
			ids = append(ids, e.ID)
		}
		return strings.Join(ids, ", ")
	}
	filter := func(match func(playbook.Entry) bool) []playbook.Entry {
		var out []playbook.Entry
		for _, e := range s.entries {
			if match(e) {
				out = append(out, e)
			}
		}
		return out
	}
	where := fmt.Sprintf("profile '%s'", s.name)
	switch len(args) {
	case 0:
		cwd := fsutil.Canonical(a.Cwd)
		matches := filter(func(e playbook.Entry) bool { return fsutil.SamePath(e.Dir, cwd) })
		switch len(matches) {
		case 0:
			return playbook.Entry{}, fmt.Errorf("no playbook of %s is registered for the current folder '%s'; give "+
				"a name, id or playbook folder", where, a.pretty(a.Cwd))
		case 1:
			return matches[0], nil
		default:
			return playbook.Entry{}, fmt.Errorf("several playbooks of %s are registered for the current folder (%s); "+
				"give a name or id", where, list(matches))
		}
	case 1:
		arg := args[0]
		for _, match := range []func(playbook.Entry) bool{
			func(e playbook.Entry) bool { return e.ID == arg },
			func(e playbook.Entry) bool { return e.Name == arg },
		} {
			if matches := filter(match); len(matches) == 1 {
				return matches[0], nil
			} else if len(matches) > 1 {
				return playbook.Entry{}, fmt.Errorf("several playbooks of %s match '%s' (%s); give an id, or the name "+
					"and the playbook folder", where, arg, list(matches))
			}
		}
		folder := a.absPath(arg)
		matches := filter(func(e playbook.Entry) bool { return fsutil.SamePath(e.Dir, folder) })
		switch len(matches) {
		case 0:
			return playbook.Entry{}, fmt.Errorf("no playbook of %s is registered with name, id or playbook folder '%s'",
				where, arg)
		case 1:
			return matches[0], nil
		default:
			return playbook.Entry{}, fmt.Errorf("several playbooks of %s are registered for playbook folder '%s' (%s); "+
				"give a name or id", where, arg, list(matches))
		}
	case 2:
		folder := a.absPath(args[1])
		matches := filter(func(e playbook.Entry) bool { return e.Name == args[0] && fsutil.SamePath(e.Dir, folder) })
		if len(matches) == 1 {
			return matches[0], nil
		}
		return playbook.Entry{}, fmt.Errorf("no playbook of %s named '%s' is registered for playbook folder '%s'",
			where, args[0], args[1])
	default:
		return playbook.Entry{}, usagef("too many arguments")
	}
}

// confirm prints the changes a plan makes to links and asks the user to confirm them, unless --yes was given: in a
// terminal, a single key answers. Without a terminal to ask in, it refuses. It is called right before applying a plan
// with changes; the plan is applied with quiet, as its changes have been printed.
func (a *App) confirm(plan playbook.Plan) error {
	changes := plan.Changes()
	for _, act := range changes {
		a.printAction(act)
	}
	if a.yes || len(changes) == 0 {
		return nil
	}
	if !a.Interactive || a.Stdin == nil {
		a.askedOff = true // nothing was changed: an interruption needs no warning
		a.errorf("nothing was changed: the changes above need confirming, and there is no terminal to ask in (the " +
			"input or the output is not one); run the command again with --yes (-y) to make them.")
		return errSilent
	}
	// In a terminal, a single key answers, without Enter: y goes ahead, any other key cancels. Otherwise (as when the
	// terminal mode cannot be changed), a line: y or yes goes ahead.
	keys := false
	if f, ok := a.Stdin.(*os.File); ok {
		if restore, err := keyMode(f); err == nil {
			keys = true
			defer restore()
		}
	}
	fmt.Fprint(a.Stderr, "Proceed? [y/N] ")
	answers := make(chan string, 1)
	go func() {
		if keys {
			key := make([]byte, 1)
			n, _ := a.Stdin.Read(key)
			answers <- string(key[:n])
			return
		}
		answer, _ := bufio.NewReader(a.Stdin).ReadString('\n')
		answers <- answer
	}()
	var answer string
	select {
	case answer = <-answers:
		if keys {
			if len(answer) == 1 && answer[0] > ' ' && answer[0] < 0x7f {
				fmt.Fprint(a.Stderr, answer) // the key, as the terminal does not echo it
			}
			fmt.Fprintln(a.Stderr)
			if answer == "y" || answer == "Y" {
				return nil
			}
			break
		}
		if !strings.HasSuffix(answer, "\n") {
			fmt.Fprintln(a.Stderr) // the end of the input: the next message goes on a line of its own
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return nil
		}
	case <-a.interrupt: // nil (waits for ever) when the command does not hold the lock
		fmt.Fprintln(a.Stderr)
	}
	// Nothing was changed, so an interruption needs no warning, even one received after the answer: on Windows, a
	// console read ends, empty, on Ctrl+C before the interruption arrives.
	a.askedOff = true
	a.errorf("cancelled: nothing was changed.")
	return errSilent
}

// keyMode is term.KeyMode, replaced in tests.
var keyMode = term.KeyMode

// quiet is the report function of playbook.Apply for plans whose changes confirm has printed.
func quiet(playbook.Action) {}

// printAction prints a creation as "  + link -> source" and a removal as "  - link (reason)".
func (a *App) printAction(act playbook.Action) {
	switch act.Kind {
	case playbook.Create:
		a.printf("  %s %s -> %s\n", a.paintOut(styleAdded, "+"), a.pretty(act.Link), a.pretty(act.Source))
	case playbook.Remove:
		a.printf("  %s %s (%s)\n", a.paintOut(styleRemoved, "-"), a.pretty(act.Link), act.Reason)
	}
}

// cleanup removes the folders that the removals of an applied plan left empty, printing each one.
func (a *App) cleanup(plan playbook.Plan) {
	playbook.Cleanup(plan, func(dir string) {
		a.printf("  %s %s (empty folder removed)\n", a.paintOut(styleRemoved, "-"), a.pretty(dir))
	})
}

// checkWritable fails when the file of one of profiles cannot be saved (see config.CheckWritable), or that of the
// enabled profiles, when one of them is enabled, before anything is changed.
func (a *App) checkWritable(profiles []*profileState) error {
	for _, s := range profiles {
		if err := config.CheckWritable(a.Managed, config.ProfileFile(a.Managed, s.name)); err != nil {
			return err
		}
		if s.enabled {
			if err := a.checkEnabledWritable(); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkEnabledWritable fails when the file of the enabled profiles cannot be saved, before anything is changed.
func (a *App) checkEnabledWritable() error {
	return config.CheckWritable(a.Managed, config.EnabledFile(a.Managed))
}

// saveProfiles saves the profiles in updated, which replace those in before (one by one), and, when any is enabled, the
// enabled profiles with them. When saving fails, it puts back what was already saved, and returns the error and the
// state to report (see undo): state, or what could not be put back.
func (a *App) saveProfiles(conf *config.Config, before, updated []*profileState, state string) (string, error) {
	saved := func(n int) []*config.Profile {
		var profiles []*config.Profile
		for _, s := range before[:n] {
			profiles = append(profiles, s.prof)
		}
		return profiles
	}
	enabled := config.Config{Enabled: append([]*config.Profile{}, conf.Enabled...)}
	changed := false
	for i, u := range updated {
		if err := config.SaveProfile(a.Managed, u.prof); err != nil {
			return a.restoreProfiles(saved(i), state), err
		}
		for j, linked := range enabled.Enabled {
			if u.enabled && linked.Name == u.name {
				enabled.Enabled[j], changed = u.prof, true
			}
		}
	}
	if changed {
		if err := config.SaveConfig(a.Managed, &enabled); err != nil {
			return a.restoreProfiles(saved(len(updated)), state), err
		}
	}
	return "", nil
}

// restoreProfiles saves back the profiles that a command had already saved when saving another one failed, and returns
// the state to report: state when they were all put back, or else which ones could not be.
func (a *App) restoreProfiles(saved []*config.Profile, state string) string {
	var failed, show []string
	for _, prof := range saved {
		if err := config.SaveProfile(a.Managed, prof); err != nil {
			failed = append(failed, fmt.Sprintf("'%s' (%v)", prof.Name, err))
			show = append(show, "'"+a.hint("profile show "+prof.Name)+"'")
		}
	}
	if len(failed) == 0 {
		return state
	}
	// status only shows the enabled profiles: profile show shows each one, enabled or not.
	which, keeps, see := "profile", "it keeps", "see it with"
	if len(failed) > 1 {
		which, keeps, see = "profiles", "they keep", "see them with"
	}
	return fmt.Sprintf("putting back %s %s also failed, so %s the change (%s %s): %s", which,
		strings.Join(failed, ", "), keeps, see, strings.Join(show, " and "), a.leftAdvice())
}

// leftAdvice says how to find what a change that could not be completed nor undone left.
func (a *App) leftAdvice() string {
	return fmt.Sprintf("run '%s' to see what is left", a.hint("status"))
}

// undo reverts the link changes of an applied plan after saving the configuration failed.
func (a *App) undo(plan playbook.Plan, saveErr error, state string) error {
	if err := playbook.Revert(plan.Changes()); err != nil {
		if !strings.HasSuffix(state, a.leftAdvice()) {
			state += ": " + a.leftAdvice()
		}
		return fmt.Errorf("%w; undoing the link changes also failed (%v), and %s", saveErr, err, state)
	}
	if len(plan.Changes()) == 0 {
		return fmt.Errorf("%w; %s", saveErr, state)
	}
	return fmt.Errorf("%w; the link changes were undone and %s", saveErr, state)
}

// Advice for each kind of conflict (see conflictAdvice).
const (
	adviceInTheWay = "remove or rename what is in the way (a link to the same artifact that aiplam did not make for " +
		"this playbook is in the way too: every link belongs to a single playbook of a single profile)"
	adviceDuplicate = "give one of the playbooks a format (or name) that does not match the same artifacts, or " +
		"unregister one of them"
	adviceSame = "register the playbook in only one of the profiles enabled together, or give them target folders " +
		"that do not overlap"
)

// conflictAdvice says how to resolve the conflicts of a plan, for each kind of conflict it has.
func (a *App) conflictAdvice(plan playbook.Plan) string {
	var advice []string
	if hasConflicts(plan, playbook.NotLink, playbook.OtherLink, playbook.Exists) {
		advice = append(advice, adviceInTheWay)
	}
	if hasConflicts(plan, playbook.Duplicate) {
		advice = append(advice, adviceDuplicate)
	}
	if hasConflicts(plan, playbook.SamePlaybook) {
		advice = append(advice, adviceSame)
	}
	return strings.Join(advice, "; and ") + "; then try again"
}

// hasConflicts reports whether plan has conflicts with any of causes.
func hasConflicts(plan playbook.Plan, causes ...playbook.ConflictCause) bool {
	for _, c := range plan.Conflicts() {
		if slices.Contains(causes, c.Cause) {
			return true
		}
	}
	return false
}

// printConflicts prints the conflicts of a plan, once each.
func (a *App) printConflicts(plan playbook.Plan) {
	seen := map[string]bool{}
	for _, c := range plan.Conflicts() {
		if text := a.conflictText(c); !seen[text] {
			seen[text] = true
			a.errorf("%s", text)
		}
	}
}

// conflictText describes a conflicting action: "skills x-a (playbook x (profile default)): '~/.agents/skills/x-a'
// already exists and ...".
func (a *App) conflictText(c playbook.Action) string {
	var why string
	switch c.Cause {
	case playbook.SamePlaybook:
		folders := fmt.Sprintf("'%s' is a target folder of both", a.pretty(c.Link))
		if a.pretty(c.Link) != a.pretty(c.Current) {
			folders = fmt.Sprintf("'%s' and '%s' are the same folder, or one is inside the other", a.pretty(c.Link),
				a.pretty(c.Current))
		}
		return fmt.Sprintf("playbook %s: the same playbook (name '%s', playbook folder '%s') is registered in %s, and "+
			"the same playbook can only be in two enabled profiles whose target folders do not overlap (%s)",
			c.Playbook, c.Name, a.pretty(c.Source), strings.Join(c.Others, ", "), folders)
	case playbook.OtherLink:
		why = fmt.Sprintf("'%s' already exists and links to '%s'", a.pretty(c.Link), a.pretty(c.Current))
	case playbook.Exists:
		why = fmt.Sprintf("'%s' already exists, linking to the same artifact, but it does not belong to this playbook",
			a.pretty(c.Link))
	case playbook.Duplicate:
		why = fmt.Sprintf("'%s' would also be linked by %s", a.pretty(c.Link), strings.Join(c.Others, ", "))
	default:
		why = fmt.Sprintf("'%s' already exists and is not a link", a.pretty(c.Link))
		// Whether it is a copy of the artifact (as when moving from copied skills), or not: nothing when unknown.
		// An artifact that is a link (to a file or folder of the playbook) is compared by what it leads to.
		source := c.Source
		if resolved, err := fsutil.Resolve(source); err == nil {
			source = resolved
		}
		if same, err := fsutil.SameContent(c.Link, source); err == nil && same {
			why += " (an identical copy of the artifact: it can be removed)"
		} else if err == nil {
			why += " (it differs from the artifact)"
		}
	}
	return fmt.Sprintf("%s (%s) of playbook %s: %s", c.Name, c.Artifact, c.Playbook, why)
}

// checkPlaybookFolders returns an error when a playbook folder is missing, or when one of its folders for the kinds
// of its profile's targets lies outside the playbook folder (through a link). changed is set when its profile is enabled
// and its file has changed, so that commands cannot unregister the playbook.
func (a *App) checkPlaybookFolders(e playbook.Entry, targets []playbook.Target, changed bool) error {
	if _, err := os.Stat(e.Dir); err == nil && !fsutil.IsDir(e.Dir) {
		return fmt.Errorf("playbook %s: playbook folder '%s' is not a folder", e.Label(), a.pretty(e.Dir))
	}
	if !fsutil.IsDir(e.Dir) {
		unregister := "unregister the playbook"
		if changed {
			unregister = "remove the playbook from " + a.profileFile(e.Profile) + " by hand"
		}
		return fmt.Errorf("playbook %s: playbook folder '%s' does not exist; restore it, or %s", e.Label(),
			a.pretty(e.Dir), unregister)
	}
	for _, t := range targets {
		dir := e.SourceDir(t.Kind)
		if _, err := os.Stat(dir); err == nil && !fsutil.IsDir(dir) {
			return fmt.Errorf("playbook %s: its subfolder for %s, '%s', is not a folder", e.Label(), t.Kind,
				a.pretty(dir))
		}
		if fsutil.IsDir(dir) && !fsutil.Within(dir, e.Dir) {
			return fmt.Errorf("playbook %s: its subfolder for %s, '%s', is outside the playbook folder '%s' (through a link)",
				e.Label(), t.Kind, a.pretty(dir), a.pretty(e.Dir))
		}
	}
	return nil
}

// checkTargetFolders returns an error when a target folder of a profile, or one of its parents up to the managed folder
// (or %APPDATA%), exists and is not a folder, so that nothing can be linked there.
func (a *App) checkTargetFolders(s *profileState) error {
	for _, t := range s.targets {
		for dir := t.Dir; fsutil.Within(dir, t.Stop) && !fsutil.SamePath(dir, t.Stop); dir = filepath.Dir(dir) {
			info, err := os.Stat(dir)
			if err != nil {
				continue // missing: created when the first artifact is linked
			}
			if !info.IsDir() {
				return fmt.Errorf("profile '%s': target folder '%s' cannot be used: '%s' exists and is not a folder",
					s.name, t.Folder, a.pretty(dir))
			}
			break
		}
	}
	return nil
}
