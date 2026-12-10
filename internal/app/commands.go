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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
	"arxila.io/aiplam/internal/playbook"
)

// targetOptions documents --agent and --folder for init and profile add.
const targetOptions = `Target folders (exactly one of):
  -a, --agent AGENT              take them from an agent template (` + "'aiplam profile --help'" + ` lists them): the
                                 template only fills them in; the profile then works as if they had been given by hand
  -f, --folder KIND:FOLDER,...   give them by hand: the folder, relative to the managed folder, where the artifacts of
                                 each kind are linked. Kinds are any names (skills, subagents, my-prompts...); by
                                 default, they match the playbooks' subfolders of the same name. Repeat the option or
                                 separate the items with commas; quote folders holding commas or colons ("my,
                                 folder"). A kind given more than once has several folders, and its artifacts are
                                 linked into each, for agents that read the same files from different folders
                                 (-f skills:.agents/skills -f skills:.claude/skills). Folders cannot contain '..', nor
                                 lead outside the managed folder through a link, nor be the same folder as another, or
                                 lie inside another, even through a link; in the user managed folder, they can start
                                 with %APPDATA% (Windows)`

// targetsFromOptions returns the agent and the targets given with --agent or --folder, for the user managed folder when
// user is set.
func (a *App) targetsFromOptions(p parsedArgs, user bool, command string) (string, config.Targets, error) {
	agents, folders := p.values["agent"], p.values["folder"]
	switch {
	case len(agents) == 0 && len(folders) == 0:
		return "", nil, usagef("%s needs the target folders: an agent template with --agent (%s), or folders with "+
			"--folder <kind>:<folder>", command, config.TemplateList())
	case len(agents) > 0 && len(folders) > 0:
		return "", nil, usagef("give either --agent or --folder, not both")
	case len(agents) > 1:
		return "", nil, usagef("--agent can be given only once")
	case len(agents) == 1:
		targets, ok := config.TemplateTargets(agents[0], user, a.GOOS)
		if !ok {
			return "", nil, usagef("unknown agent template '%s': use %s", agents[0], config.TemplateList())
		}
		return agents[0], targets, nil
	}
	targets, err := parseTargets(folders, user, a.GOOS)
	return config.CustomAgent, targets, err
}

// --- init ---------------------------------------------------------------------------------------------------------

var initUsage = `Usage: aiplam init <folder> (--agent AGENT | --folder KIND:FOLDER...) [--profile PROFILE...]
       aiplam init --user (--agent AGENT | --folder KIND:FOLDER...) [--profile PROFILE...]

Makes <folder> (or, with --user, the home folder) a managed folder:
  - creates <folder>/.aiplam, holding its configuration (one <profile>.yaml per profile, and the
    enabled ones in .local, which git ignores);
  - creates its first profiles (by default, one named 'default'), all with the same target folders, and enables them.

From then on, commands run inside <folder> use its configuration, unless a managed folder below it is nearer: each
command uses the nearest managed folder from the current folder up to the home folder (or, when there is none, the
home folder, if it is managed).

` + targetOptions + `

Options:
  -u, --user                 make the home folder (e.g. /home/username) the managed folder, instead of <folder>
  -p, --profile PROFILE,...  the names of the first profiles (default: 'default'); repeat the option or separate the
                             names with commas

Examples:
  aiplam init --user --agent claude                 # ~/.aiplam, with a profile for Claude Code (~/.claude/...)
  aiplam init . --agent junie:standard              # Junie, with skills in .agents/skills
  aiplam init . --folder skills:.agents/skills,rules:.junie/rules --profile backend
  aiplam init ~/Workspace/thymeleaf --agent claude --profile work,personal
`

func (a *App) cmdInit(args []string) (err error) {
	p, err := parseArgs(args, []string{"agent", "folder"}, nil)
	if err != nil {
		return err
	}
	switch {
	case a.user && len(p.positional) > 0:
		return usagef("give either a folder or --user, not both")
	case !a.user && len(p.positional) == 0:
		return usagef("init needs a folder to make a managed folder, or --user for the home folder")
	case len(p.positional) > 1:
		return usagef("unexpected argument: %s", p.positional[1])
	}
	a.Managed = fsutil.Canonical(a.Home)
	if !a.user {
		a.Managed = a.absPath(p.positional[0])
	}
	// The targets depend on whether the folder is the home folder, given with --user or not.
	agent, targets, err := a.targetsFromOptions(p, a.isUser(), "init")
	if err != nil {
		return err
	}
	if !a.user {
		if info, err := os.Stat(a.Managed); err == nil && !info.IsDir() {
			return fmt.Errorf("'%s' is not a folder: give a folder to make a managed folder", p.positional[0])
		}
		if !fsutil.IsDir(a.Managed) {
			return fmt.Errorf("folder '%s' does not exist", p.positional[0])
		}
	}
	if err := a.checkSandbox(); err != nil {
		return err
	}
	profiles := a.Profiles
	if len(profiles) == 0 {
		profiles = []string{config.DefaultProfile}
	}
	dir := config.Dir(a.Managed)
	// Created with one call, so that of two inits at once, only one takes the folder for its own.
	merr := os.Mkdir(dir, 0o755)
	if merr != nil && !errors.Is(merr, os.ErrExist) {
		return merr
	}
	created := merr == nil
	if !fsutil.IsDir(dir) {
		return fmt.Errorf("'%s' exists and is not a folder", a.pretty(dir))
	}
	unlock, err := a.lock()
	if err != nil {
		if created {
			_ = os.Remove(dir) // only if empty: when another init holds the lock, its files are left alone
		}
		return err
	}
	if created {
		// Another init may have taken the lock first, and set the folder up meanwhile: it is no longer this one's.
		profiles, perr := config.Profiles(a.Managed)
		created = !exists(config.ConfigFile(a.Managed)) && perr == nil && len(profiles) == 0
	}
	// A failed init removes the .aiplam folder it created, so that the folder does not become a managed folder without
	// configuration (which would shadow the managed folders above it). Only the init that holds the lock does it, and
	// while it holds it, so that a concurrent one never removes the files of another; only the lock file (on Windows)
	// and the folder itself are left for after the lock is released. Deferred calls run last first.
	if created {
		defer func() {
			if err != nil {
				removeNewConfigDirAfter(dir)
			}
		}()
	}
	defer unlock()
	if created {
		defer func() {
			if err != nil {
				removeNewConfigDir(dir)
			}
		}()
	}
	file := config.ConfigFile(a.Managed)
	existing, err := config.Profiles(a.Managed)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return fmt.Errorf("'%s' is already a managed folder: it has profiles (%s). Manage them with 'aiplam profile'",
			a.pretty(a.Managed), quotedList(existing))
	}
	if exists(file) { // anything there, even a broken link
		return fmt.Errorf("'%s' is already a managed folder: %s exists. Manage its profiles with 'aiplam profile'",
			a.pretty(a.Managed), a.pretty(file))
	}
	// The target folders as they are on disk (once links are resolved), as every later command checks them.
	if err := a.checkNewTargets(profiles[0], targets); err != nil {
		return err
	}
	a.showManaged()
	// On a failure, the profiles already written are removed, so that init can simply be run again.
	var written []string
	enabled := &config.Config{}
	undo := func(err error) error {
		for _, profile := range written {
			_ = os.Remove(config.ProfileFile(a.Managed, profile))
		}
		return err
	}
	for _, profile := range profiles {
		prof := &config.Profile{Name: profile, Agent: agent, Targets: targets}
		if err := config.SaveProfile(a.Managed, prof); err != nil {
			return undo(err)
		}
		enabled.Enabled = append(enabled.Enabled, prof)
		written = append(written, profile)
	}
	if err := config.SaveConfig(a.Managed, enabled); err != nil {
		return undo(err)
	}
	for _, profile := range profiles {
		a.printf("Created profile '%s' (%s), with agent %s, enabled\n", profile, a.profileFile(profile), agent)
	}
	a.printf("Target folders (where the artifacts of each kind are linked, relative to the managed folder):\n%s",
		targetList(targets))
	if !a.isUser() {
		// Only a managed folder above it (the home folder applies to folders outside it too, but does not hold them).
		if above, ok := config.FindManaged(filepath.Dir(a.Managed), a.Home); ok && !fsutil.SamePath(above, a.Managed) &&
			fsutil.Within(a.Managed, above) {
			a.printf("Note: '%s' is inside managed folder '%s': from now on, commands run inside '%s' use its own "+
				"configuration.\n", a.pretty(a.Managed), a.pretty(above), a.pretty(a.Managed))
		}
	}
	if config.GitRepository(a.Managed) != "" {
		a.printf("Note: '%s' is inside a git repository. Its %s folder can be committed to share the configuration "+
			"(playbook folders are stored relative to it), but the links aiplam makes belong to each machine and must "+
			"be ignored by git: aiplam warns about those that are not, with the lines to add to .gitignore.\n",
			a.pretty(a.Managed), config.DirName)
	}
	next := "add <name> <playbookfolder>"
	if len(profiles) > 1 {
		next += " --profile <profile>"
	}
	a.hintf("Next: register a playbook with '%s'.", a.hint(next))
	return nil
}

// --- add ----------------------------------------------------------------------------------------------------------

const addUsage = `Usage: aiplam add <name> <playbookfolder> [--folder KIND:SUBFOLDER[:FORMAT]...] [--profile PROFILE...]

Registers the playbook in <playbookfolder> under <name> in profiles and, in those that are enabled, links its
artifacts into their target folders, at whatever tag or commit is checked out:
  - the profiles are those given with --profile, enabled or not; it can be left out when exactly one profile is
    enabled;
  - for each kind of the profile's targets, the artifacts are the files and folders directly inside the playbook's
    subfolder for the kind whose names match the kind's format: by default, the subfolder named like the kind and
    the format '<name>-*'. A matching file is linked; a matching folder is linked as a whole, with everything inside
    it. Hidden entries (named '.*') are never artifacts;
  - <playbookfolder> is stored relative to the managed folder;
  - several playbooks can share a name if the last segments of their playbook folders differ: their ids are then
    '<name>@<last folder segment>'.

Subfolders that do not exist yet are fine: what a subfolder holds is linked whenever the playbook is updated or its
profile enabled.

On Windows without developer mode or administrator rights, the artifacts that are files (subagents, rules...) are
not linked, with a warning: links to files need either. The rest is linked, and the playbook is registered.

In a git repository, it warns about the links it makes that git does not ignore, with the lines to add to
.gitignore: links belong to each machine and must not be committed.

Every link belongs to a single playbook of a single profile, so nothing is registered or linked if:
  - something is already where a link must go, even a link to the same artifact that aiplam did not make for this
    playbook (except where a skipped link to a file would go, as nothing is created there);
  - another playbook, of this profile or of another enabled profile, would link something at the same place;
  - the same playbook (same name and playbook folder) is registered in another enabled profile whose target
    folders overlap this one's (the same folder, or one inside the other).

Options:
  -f, --folder KIND:SUBFOLDER[:FORMAT],...   where the artifacts of KIND are: SUBFOLDER of <playbookfolder> ('.' for
                                             <playbookfolder> itself, never '..'), and the FORMAT of their names, in
                                             which '*' matches any characters (default: '<name>-*'). KIND must be a
                                             kind of every profile given. Repeat the option or separate the items with
                                             commas; quote values holding commas or colons
  -p, --profile PROFILE,...                  the profiles to register it in (default: the enabled profile, when only
                                             one is)
  -y, --yes                                  make the links without asking (needed without a terminal)

Examples:
  aiplam add arxila .                                          # the current folder: skills/, subagents/... in it
  aiplam add arxila ~/Workspace/arxila-ai-playbook --folder skills:ai/skills --folder subagents:agents
  aiplam add team ../team-playbook --folder skills:.          # skills named team-* at the playbook's root
  aiplam add acme . -f 'subagents:agents:acme-*.agent.md'      # only the subagents in GitHub Copilot's format
  aiplam add acme ../acme-ai-playbook --profile acme,acme-ci   # in profiles 'acme' and 'acme-ci'
`

func (a *App) cmdAdd(args []string) error {
	p, err := parseArgs(args, []string{"folder"}, nil)
	if err != nil {
		return err
	}
	if len(p.positional) != 2 {
		return usagef("add needs a name and a playbook folder")
	}
	name := p.positional[0]
	if !config.ValidName(name) {
		return usagef("invalid playbook name '%s': use letters, digits, '.', '_' and '-', starting with a letter or "+
			"digit", name)
	}
	mappings, err := parseMappings(p.values["folder"])
	if err != nil {
		return err
	}
	if len(mappings) == 0 {
		mappings = nil
	}
	folder := a.absPath(p.positional[1])
	if !fsutil.IsDir(folder) {
		return fmt.Errorf("playbook folder '%s' does not exist", p.positional[1])
	}

	st, err := a.loadState()
	if err != nil {
		return err
	}
	selected, err := a.selectProfiles(st, "register the playbook in")
	if err != nil {
		return err
	}
	rel, err := config.RelFolder(a.Managed, folder)
	if err != nil {
		return err
	}
	var updated []*profileState
	var entries []playbook.Entry
	scope := map[playbook.Key]bool{}
	for _, s := range selected {
		for kind := range mappings {
			if _, ok := s.prof.Targets.Folder(kind); !ok {
				return usagef("--folder: '%s' is not a kind of profile '%s' (its kinds: %s)", kind, s.name,
					strings.Join(s.prof.Targets.Kinds(), ", "))
			}
		}
		for _, e := range s.entries {
			if e.Name != name {
				continue
			}
			if fsutil.SamePath(e.Dir, folder) {
				return fmt.Errorf("playbook '%s' is already registered for playbook folder '%s' in profile '%s' (id %s); "+
					"use '%s'", name, a.pretty(folder), s.name, e.ID,
					a.withProfile(st, s.name, "update "+shellArg(runtime.GOOS, e.ID)))
			}
			if fsutil.SameName(filepath.Base(e.Dir), filepath.Base(folder)) {
				return fmt.Errorf("a playbook named '%s' is already registered in profile '%s' for playbook folder '%s', "+
					"whose last segment equals that of '%s': their ids would collide", name, s.name, a.pretty(e.Dir),
					a.pretty(folder))
			}
		}
		prof := *s.prof
		prof.Playbooks = append(append([]config.Playbook{}, s.prof.Playbooks...),
			config.Playbook{Name: name, Folder: rel, Mappings: mappings})
		u, err := a.newProfileState(&prof, s.enabled)
		if err != nil {
			return err
		}
		e := u.entries[len(u.entries)-1]
		if err := a.checkPlaybookFolders(e, u.targets, false); err != nil {
			return err
		}
		if u.enabled {
			if err := a.checkTargetFolders(u); err != nil {
				return err
			}
		}
		updated = append(updated, u)
		entries = append(entries, e)
		if u.enabled {
			scope[e.Key()] = true
		}
	}

	var plan playbook.Plan
	if len(scope) > 0 {
		plan, err = a.transition(st.enabled, replaceProfiles(st.enabled, updated...), scope)
		if err != nil {
			return err
		}
		if len(plan.Conflicts()) > 0 {
			a.printConflicts(plan)
			a.errorf("playbook '%s' was not added: %s.", name, a.conflictAdvice(plan))
			return errSilent
		}
		if dups := a.duplicates(createdLinks(plan), replaceProfiles(st.enabled, updated...)); len(dups) > 0 {
			for _, d := range dups {
				a.errorf("%s", a.duplicateText(d))
			}
			a.errorf("playbook '%s' was not added: remove it from the user managed folder, or use it only there.", name)
			return errSilent
		}
	}

	a.printf("Adding playbook %s (%s) from %s to profile(s) %s\n", name, a.version(folder), a.pretty(folder),
		profileNames(selected))
	total := 0
	for i, u := range updated {
		a.printf("  profile '%s':\n", u.name)
		total += a.printSources(u, entries[i])
	}
	if err := a.checkWritable(updated); err != nil {
		return err
	}
	if err := a.confirm(plan); err != nil {
		return err
	}
	if err := playbook.Apply(plan, quiet); err != nil {
		return fmt.Errorf("%w; the playbook was not registered: fix the problem and add it again", err)
	}
	if state, err := a.saveProfiles(st.conf, selected, updated, "the playbook was not registered"); err != nil {
		return a.undo(plan, err, state)
	}
	if total == 0 {
		a.warnf("no artifacts were found in '%s' for the kinds of the profile(s): check the subfolders and formats "+
			"above (artifacts that appear later are linked by 'aiplam update').", a.pretty(folder))
	}
	for i, u := range updated {
		if !u.enabled {
			a.printf("Nothing was linked in profile '%s': %s.\n", u.name, a.notEnabledNote(u.name))
		}
		a.reportRenamedIDs(selected[i].entries, u.entries)
	}
	a.warnSkipped(plan)
	a.warnUnignoredCreated(plan, replaceProfiles(st.enabled, updated...))
	var labels []string
	for _, e := range entries {
		labels = append(labels, e.Label())
	}
	a.printf("Added %s.\n", strings.Join(labels, ", "))
	return nil
}

// printSources prints, for each kind of a profile's targets, where a playbook's artifacts are and how many there are,
// and returns how many there are in all.
func (a *App) printSources(s *profileState, e playbook.Entry) int {
	total := 0
	for _, kind := range s.prof.Targets.Kinds() { // once each, even with several target folders
		dir := e.SourceDir(kind)
		what := "not found"
		if _, err := os.Stat(dir); err == nil && !fsutil.IsDir(dir) {
			what = "not a folder"
		} else if fsutil.IsDir(dir) {
			items, _ := playbook.Items(e, kind)
			what = fmt.Sprintf("%d artifact(s)", len(items))
			total += len(items)
		}
		a.printf("    %s: %s, format '%s': %s\n", kind, a.pretty(dir), e.Format(kind), what)
	}
	return total
}

// reportRenamedIDs tells the user when registering or removing a playbook changed the ids of others.
func (a *App) reportRenamedIDs(before, after []playbook.Entry) {
	for _, b := range before {
		for _, f := range after {
			if b.Name == f.Name && fsutil.SamePath(b.Dir, f.Dir) && b.ID != f.ID {
				a.printf("Playbook %s of profile '%s' is now identified as %s.\n", b.ID, f.Profile, f.ID)
			}
		}
	}
}

// --- update -------------------------------------------------------------------------------------------------------

const updateUsage = `Usage: aiplam update [<name|id|playbookfolder>] [<playbookfolder>] [--profile PROFILE...]
       aiplam update --all [--profile PROFILE...]

Brings a playbook's links in line with its playbook folder, as currently checked out:
  - links its new artifacts;
  - removes the links of artifacts that no longer exist, and the folders this leaves empty.

The playbook is chosen, in each profile, by:
  - nothing: the playbook registered for the current folder;
  - an id, a name or a playbook folder, when it designates a single playbook;
  - a name and a playbook folder;
  - --all: every playbook of every enabled profile (or of the profiles given with --profile).

aiplam never fetches, pulls or switches a checkout: select the version in the playbook folder first. Only the
playbooks of the enabled profiles are linked, so only they have anything to update. Nothing is changed if a link
cannot be made ('aiplam add --help' explains why that can happen), except links to files on Windows without developer
mode or administrator rights, which are skipped with a warning.

Options:
  -A, --all                   update every playbook of the profiles
  -p, --profile PROFILE,...   the profiles to update the playbook in (default: the enabled profile, when only one is;
                              with --all, every enabled profile)
  -y, --yes                   change the links without asking (needed without a terminal, as in git hooks)

Examples:
  cd ~/Workspace/arxila-ai-playbook
  git checkout v1.3.0
  aiplam update                # the playbook registered for the current folder
  aiplam update arxila
  aiplam update --all          # after a 'git pull' in a monorepo, for example
  aiplam update --all --yes    # the same in a git hook, where nobody can answer
`

func (a *App) cmdUpdate(args []string) error {
	p, err := parseArgs(args, nil, []string{"all"})
	if err != nil {
		return err
	}
	all := p.bools["all"]
	if len(p.positional) > 2 {
		return usagef("too many arguments")
	}
	if all && len(p.positional) > 0 {
		return usagef("--all takes no playbook: it updates every playbook of the profiles")
	}
	var st *selectionState
	if all {
		st, err = a.loadAll()
	} else {
		st, err = a.load(p.positional, "update the playbook in")
	}
	if err != nil {
		return err
	}
	if len(st.selections) == 0 {
		a.printf("No playbooks are registered in profile(s) %s: nothing to update.\n", profileNames(st.profiles))
		return nil
	}
	scope := map[playbook.Key]bool{}
	for _, sel := range st.selections {
		if !sel.profile.enabled {
			a.printf("Nothing to update for playbook %s: %s.\n", sel.entry.Label(), a.notEnabledNote(sel.profile.name))
			continue
		}
		if err := a.checkPlaybookFolders(sel.entry, sel.profile.targets, false); err != nil {
			return err
		}
		if err := a.checkTargetFolders(sel.profile); err != nil {
			return err
		}
		scope[sel.entry.Key()] = true
		a.printf("Updating playbook %s of profile '%s' (%s) from %s\n", sel.entry.ID, sel.profile.name,
			a.version(sel.entry.Dir), a.pretty(sel.entry.Dir))
	}
	if len(scope) == 0 {
		return nil
	}
	plan, err := a.transition(st.enabled, st.enabled, scope)
	if err != nil {
		return err
	}
	if len(plan.Conflicts()) > 0 {
		a.printConflicts(plan)
		a.errorf("update cancelled, nothing was changed: %s.", a.conflictAdvice(plan))
		return errSilent
	}
	a.warnDuplicates(plan, st.enabled)
	if len(plan.Changes()) == 0 {
		if len(plan.Skipped()) > 0 {
			a.printf("  up to date, except the files that cannot be linked (see below)\n")
		} else {
			a.printf("  up to date\n")
		}
		a.warnSkipped(plan)
		return nil
	}
	if err := a.confirm(plan); err != nil {
		return err
	}
	if err := playbook.Apply(plan, quiet); err != nil {
		return err
	}
	a.cleanup(plan)
	a.warnSkipped(plan)
	a.warnUnignoredCreated(plan, st.enabled)
	var labels []string
	for _, sel := range st.selections {
		if sel.profile.enabled {
			labels = append(labels, sel.entry.Label())
		}
	}
	a.printf("Updated %s.\n", strings.Join(labels, ", "))
	return nil
}

// selection is a playbook chosen in a profile.
type selection struct {
	profile *profileState
	entry   playbook.Entry
}

// selectionState is a state with the playbooks chosen by update or remove, in the profiles acted on.
type selectionState struct {
	*state
	profiles   []*profileState
	selections []selection
}

// loadAll loads the state and chooses every playbook of the profiles given with --profile, or else of every enabled
// profile (update --all).
func (a *App) loadAll() (*selectionState, error) {
	st, err := a.loadState()
	if err != nil {
		return nil, err
	}
	profiles := st.enabled
	if len(a.Profiles) > 0 {
		if profiles, err = a.selectProfiles(st, "update the playbooks in"); err != nil {
			return nil, err
		}
	} else {
		if len(st.enabled) == 0 {
			return nil, fmt.Errorf("no profile is enabled, so there is nothing to update: enable one with '%s'",
				a.hint("profile enable <profile>"))
		}
		for _, s := range st.enabled {
			if s.changed != "" {
				return nil, errors.New(s.changed)
			}
		}
	}
	sst := &selectionState{state: st, profiles: profiles}
	for _, s := range profiles {
		for _, e := range s.entries {
			sst.selections = append(sst.selections, selection{profile: s, entry: e})
		}
	}
	return sst, nil
}

// load loads the state and chooses, in each profile acted on (see selectProfiles), the playbook args designate.
func (a *App) load(args []string, verb string) (*selectionState, error) {
	st, err := a.loadState()
	if err != nil {
		return nil, err
	}
	profiles, err := a.selectProfiles(st, verb)
	if err != nil {
		return nil, err
	}
	sst := &selectionState{state: st, profiles: profiles}
	for _, s := range profiles {
		e, err := a.selectEntry(s, args)
		if err != nil {
			return nil, err
		}
		sst.selections = append(sst.selections, selection{profile: s, entry: e})
	}
	return sst, nil
}

// --- remove -------------------------------------------------------------------------------------------------------

const removeUsage = `Usage: aiplam remove <name|id|playbookfolder> [<playbookfolder>] [--profile PROFILE...]

Unregisters a playbook and, in enabled profiles, removes its links from their target folders, and the folders this
leaves empty (up to the managed folder):
  - the playbook is chosen, in each profile, by an id, a name or a playbook folder (when it designates a single
    playbook), or by a name and a playbook folder;
  - only links are removed: the playbook folder, and anything that is not a link into it, are left in place.

Options:
  -p, --profile PROFILE,...   the profiles to remove it from (default: the enabled profile, when only one is)
  -y, --yes                   remove the links without asking (needed without a terminal)

Examples:
  aiplam remove arxila
  aiplam remove arxila@arxila-ai-playbook         # by id, when several playbooks share the name
  aiplam remove ../old-playbook --profile acme    # by playbook folder, in profile 'acme'
`

func (a *App) cmdRemove(args []string) error {
	p, err := parseArgs(args, nil, nil)
	if err != nil {
		return err
	}
	if len(p.positional) == 0 {
		return usagef("remove needs a name, id or playbook folder")
	}
	if len(p.positional) > 2 {
		return usagef("too many arguments")
	}
	st, err := a.load(p.positional, "remove the playbook from")
	if err != nil {
		return err
	}
	var before, updated []*profileState
	scope := map[playbook.Key]bool{}
	for _, sel := range st.selections {
		prof := *sel.profile.prof
		prof.Playbooks = nil
		for _, pb := range sel.profile.prof.Playbooks {
			if !(pb.Name == sel.entry.Name && fsutil.SamePath(pb.Dir(a.Managed), sel.entry.Dir)) {
				prof.Playbooks = append(prof.Playbooks, pb)
			}
		}
		u, err := a.newProfileState(&prof, sel.profile.enabled)
		if err != nil {
			return err
		}
		before, updated = append(before, sel.profile), append(updated, u)
		if u.enabled {
			scope[sel.entry.Key()] = true
		}
		a.printf("Removing playbook %s of profile '%s' (%s)\n", sel.entry.ID, sel.profile.name, a.pretty(sel.entry.Dir))
	}
	var plan playbook.Plan
	if len(scope) > 0 {
		plan, err = a.transition(st.enabled, replaceProfiles(st.enabled, updated...), scope)
		if err != nil {
			return err
		}
	}
	if err := a.checkWritable(updated); err != nil {
		return err
	}
	if err := a.confirm(plan); err != nil {
		return err
	}
	if err := playbook.Apply(plan, quiet); err != nil {
		return fmt.Errorf("%w; the playbook is still registered: fix the problem and remove it again", err)
	}
	if state, err := a.saveProfiles(st.conf, before, updated, "the playbook is still registered"); err != nil {
		return a.undo(plan, err, state)
	}
	a.cleanup(plan)
	for i, u := range updated {
		a.reportRenamedIDs(st.selections[i].profile.entries, u.entries)
	}
	var ids []string
	for _, sel := range st.selections {
		ids = append(ids, sel.entry.Label())
	}
	sort.Strings(ids)
	a.printf("Removed %s.\n", strings.Join(ids, ", "))
	return nil
}
