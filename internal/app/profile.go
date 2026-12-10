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
	"strings"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
	"arxila.io/aiplam/internal/playbook"
)

var profileUsage = `Usage: aiplam profile list
       aiplam profile show <profile>
       aiplam profile add <profile> (--agent AGENT | --folder KIND:FOLDER...)
       aiplam profile remove <profile>
       aiplam profile enable <profile>[,<profile>...]
       aiplam profile disable <profile>[,<profile>...]
       aiplam profile switch <profile>[,<profile>...]

Manages profiles: working scopes, such as a client, a team or a kind of work, each kept in its own file
(<managedfolder>/.aiplam/<profile>.yaml) with its target folders (where the artifacts of each kind are linked), its
agent (the template its target folders were taken from, or '` + config.CustomAgent + `') and its registered playbooks:
  - only the playbooks of the enabled profiles are linked, so switching scopes is enabling and disabling profiles;
  - several profiles can be enabled at once, combining their scopes; every link belongs to a single playbook of a
    single profile, so profiles enabled together cannot link anything at the same place, nor register the same
    playbook (same name and playbook folder) when their target folders overlap (profiles for different agents, each
    with folders of its own, can);
  - 'add', 'update' and 'remove' act on the enabled profile (when only one is), or on those given with --profile.

Subcommands:
  list      list the profiles and their agents; '*' marks the enabled ones
  show      show a profile: its agent, its target folders, and its playbooks, with their versions and, for each kind,
            their subfolder, their format and how many artifacts they provide
  add       create a profile, not enabled, with its target folders; names: letters, digits, '_' and '-'
            ('` + config.LegacyName + `' is reserved)
  remove    delete a profile, with its playbook registrations; if it is enabled, its links are removed first
  enable    enable profiles besides those already enabled: link their playbooks; for those already enabled whose files
            have changed since then (edited by hand, or by a 'git pull'), bring their links in line with the change
  disable   disable profiles: unlink their playbooks
  switch    enable exactly the given profiles: disable the others and enable these, all-or-nothing

Enabling, disabling, switching and removing an enabled profile show the links they would make and remove, and ask
before changing them; -y, --yes changes them without asking, and is needed without a terminal (or with the output
redirected).

Enabling, disabling and switching are all-or-nothing: nothing changes if any link cannot be made (except links to
files on Windows without developer mode or administrator rights, which are skipped with a warning). A profile's target
folders and agent are not changed by any command: edit its file (and set its agent to '` + config.CustomAgent + `'
when the targets no longer match its template, as 'aiplam status' warns), or remove it and create it again. If it is
enabled, commands warn that it has changed until it is enabled again ('aiplam profile enable'); until then, its links
stay as they were, and it can be disabled as usual.

Which profiles are enabled is kept apart from the profiles, in .aiplam/.local, which git ignores: when a project
shares its profiles, each copy of it enables its own.

Folders are created when an artifact is first linked there, and removed when unlinking leaves them empty (such as
.claude/agents, and then .claude itself, up to the managed folder), but never when they hold anything else, such as
artifacts added by hand.

` + targetOptions + `

Agent templates, and their target folders (in a project, in the user managed folder):
` + templatesHelp() + `
Examples:
  aiplam profile add acme --agent claude                       # a profile for the work for client Acme
  aiplam add acme ~/Workspace/acme-ai-playbook --profile acme
  aiplam profile enable acme                                   # link Acme's playbooks too
  aiplam profile switch acme                                   # work only on Acme: disable the other profiles
  aiplam profile switch default,acme                           # enable exactly default and acme
  aiplam profile disable acme                                  # unlink Acme's playbooks
`

func (a *App) cmdProfile(args []string) error {
	p, err := parseArgs(args, []string{"agent", "folder"}, nil)
	if err != nil {
		return err
	}
	if len(p.positional) == 0 {
		return usagef("profile needs a subcommand: list, show, add, remove, enable, disable or switch")
	}
	sub, rest := p.positional[0], p.positional[1:]
	if sub != "add" && (len(p.values["agent"]) > 0 || len(p.values["folder"]) > 0) {
		return usagef("only 'profile add' takes --agent and --folder")
	}
	switch sub {
	case "list":
		if len(rest) > 0 {
			return usagef("unexpected argument: %s", rest[0])
		}
		return a.profileList()
	case "add":
		if len(rest) != 1 {
			return usagef("profile add needs one profile name, and its target folders with --agent or --folder")
		}
		if !config.ValidProfileName(rest[0]) {
			return invalidProfileName(rest[0])
		}
		agent, targets, err := a.targetsFromOptions(p, a.isUser(), "profile add")
		if err != nil {
			return err
		}
		conf, err := a.loadConfig()
		if err != nil {
			return err
		}
		a.warnChanged(conf)
		return a.profileAdd(conf, rest[0], agent, targets)
	case "show":
		if len(rest) != 1 {
			return usagef("profile show needs one profile name")
		}
		if !config.ValidProfileName(rest[0]) {
			return invalidProfileName(rest[0])
		}
		conf, err := a.loadConfig()
		if err != nil {
			return err
		}
		return a.profileShow(conf, rest[0])
	case "remove":
		if len(rest) != 1 {
			return usagef("profile remove needs one profile name")
		}
		if !config.ValidProfileName(rest[0]) {
			return invalidProfileName(rest[0])
		}
		conf, err := a.loadConfig()
		if err != nil {
			return err
		}
		return a.profileRemove(conf, rest[0])
	case "enable", "disable", "switch":
		names, err := profileNameList(rest)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			return usagef("profile %s needs one or more profile names", sub)
		}
		conf, err := a.loadConfig()
		if err != nil {
			return err
		}
		for i, name := range names {
			if sub != "disable" && !config.ProfileExists(a.Managed, name) {
				if err := a.goneError(conf, name); err != nil {
					return err
				}
				return fmt.Errorf("profile '%s' does not exist; create it with '%s'", name,
					a.hint("profile add "+name+" --agent <agent>"))
			}
			// The configuration names profiles by their files ("work", even when given as "Work" on a file system
			// that ignores case), so that it works on any file system.
			if sub != "disable" {
				names[i] = config.ProfileName(a.Managed, name)
			}
		}
		switch sub {
		case "enable":
			return a.profileEnable(conf, names)
		case "disable":
			return a.profileDisable(conf, names)
		default:
			return a.profileSwitch(conf, names)
		}
	default:
		return usagef("unknown profile subcommand: %s", sub)
	}
}

func (a *App) profileList() error {
	conf, err := a.loadConfig()
	if err != nil {
		return err
	}
	profiles, err := config.Profiles(a.Managed)
	if err != nil {
		return err
	}
	for _, profile := range profiles {
		mark := " "
		if conf.IsEnabled(a.Managed, profile) {
			mark = a.paintOut(styleEnabled, "*")
		}
		prof, err := config.LoadProfile(a.Managed, profile)
		if err != nil {
			a.printf("%s %-20s cannot be read (%s); see '%s'\n", mark, profile, err, a.hint("status"))
			continue
		}
		line := fmt.Sprintf("%s %-20s %-18s %d playbook(s)", mark, profile, prof.Agent, len(prof.Playbooks))
		if errs := prof.Validate(a.Managed, profile, a.isUser()); len(errs) > 0 {
			line += fmt.Sprintf("; %d problem(s) to fix by hand ('%s' shows them)", len(errs), a.hint("status"))
		}
		a.printf("%s\n", line)
	}
	for _, linked := range conf.Enabled {
		if _, c, _ := a.compare(linked); c == gone {
			a.printf("%s %-20s %-18s %d playbook(s); its file is missing\n", a.paintOut(styleEnabled, "*"), linked.Name,
				linked.Agent, len(linked.Playbooks))
		}
	}
	a.warnChanged(conf)
	if len(conf.Enabled) == 0 {
		a.noProfileHint(true)
	}
	return nil
}

// goneError returns the error of naming an enabled profile whose file does not exist, or nil when it is not enabled.
func (a *App) goneError(conf *config.Config, name string) error {
	if linked := conf.Profile(a.Managed, name); linked != nil {
		if _, c, text := a.compare(linked); c == gone {
			return errors.New(text)
		}
	}
	return nil
}

// profileShow shows a profile's agent, target folders and playbooks.
func (a *App) profileShow(conf *config.Config, name string) error {
	if !config.ProfileExists(a.Managed, name) {
		if err := a.goneError(conf, name); err != nil {
			return err
		}
		return fmt.Errorf("profile '%s' does not exist ('%s' lists the profiles)", name, a.hint("profile list"))
	}
	a.warnChanged(conf)
	s, err := a.loadProfileState(name, conf.IsEnabled(a.Managed, name))
	if err != nil {
		return err
	}
	changed := false
	if linked := conf.Profile(a.Managed, name); linked != nil {
		_, c, _ := a.compare(linked)
		changed = c != unchanged
	}
	status := "not enabled"
	if s.enabled {
		status = "enabled"
	}
	a.headerf("Profile %s (%s): %s, agent %s", s.name, a.profileFile(s.name), status, s.prof.Agent)
	a.headerf("Target folders:")
	a.printf("%s", targetList(s.prof.Targets))
	a.templateCheck(s)
	if len(s.entries) == 0 {
		a.printf("No playbooks are registered.\n")
		return nil
	}
	a.headerf("Playbooks:")
	for _, e := range s.entries {
		version := "unknown"
		if err := a.checkPlaybookFolders(e, s.targets, changed); err != nil {
			a.warnf("%s", err)
		}
		if fsutil.IsDir(e.Dir) {
			version = a.version(e.Dir).String()
		}
		a.printf("  %s: %s (%s)\n", e.ID, a.pretty(e.Dir), version)
		a.printSources(s, e)
	}
	return nil
}

func (a *App) profileAdd(conf *config.Config, name, agent string, targets config.Targets) error {
	if config.ProfileExists(a.Managed, name) {
		return fmt.Errorf("profile '%s' already exists (%s)", name, a.profileFile(name))
	}
	// Names that differ only in case are one profile on disks that ignore case, and are refused together in the
	// enabled list: never two profiles of them, wherever the configuration is used.
	existing, err := config.Profiles(a.Managed)
	if err != nil {
		return err
	}
	for _, other := range existing {
		if strings.EqualFold(other, name) {
			return fmt.Errorf("profile '%s' already exists (%s): profile names that differ only in case cannot be "+
				"told apart", other, a.profileFile(other))
		}
	}
	// The target folders as they are on disk (once links are resolved), as every later command checks them.
	if err := a.checkNewTargets(name, targets); err != nil {
		return err
	}
	for _, linked := range conf.Enabled {
		if strings.EqualFold(linked.Name, name) { // its file is gone
			return fmt.Errorf("profile '%s' is still enabled, although its file does not exist: run '%s' first, which "+
				"removes its links", linked.Name, a.hint("profile disable "+linked.Name))
		}
	}
	prof := &config.Profile{Name: name, Agent: agent, Targets: targets}
	if err := config.SaveProfile(a.Managed, prof); err != nil {
		return err
	}
	a.printf("Created profile '%s' (%s), with agent %s, not enabled. Target folders:\n%s", name, a.profileFile(name),
		agent, targetList(targets))
	a.hintf("Register playbooks in it with '%s', and enable it with '%s'.",
		a.hint("add <name> <playbookfolder> --profile "+name), a.hint("profile enable "+name))
	return nil
}

func (a *App) profileRemove(conf *config.Config, name string) error {
	if !config.ProfileExists(a.Managed, name) {
		if err := a.goneError(conf, name); err != nil {
			return err
		}
		return fmt.Errorf("profile '%s' does not exist ('%s' lists the profiles)", name, a.hint("profile list"))
	}
	count := 0
	if prof, err := config.LoadProfile(a.Managed, name); err == nil {
		count = len(prof.Playbooks)
	}
	if conf.IsEnabled(a.Managed, name) {
		// Disable it first: its links go.
		if err := a.profileDisable(conf, []string{name}); err != nil {
			if errors.Is(err, errSilent) {
				a.errorf("the profile was not removed.")
				return errSilent
			}
			return fmt.Errorf("%w; the profile was not removed", err)
		}
	} else {
		a.warnChanged(conf)
	}
	if err := os.Remove(config.ProfileFile(a.Managed, name)); err != nil {
		return err
	}
	if count == 0 {
		a.printf("Removed profile '%s' (it registered no playbooks).\n", name)
	} else {
		a.printf("Removed profile '%s' and its %d playbook registration(s).\n", name, count)
	}
	return nil
}

// enabledProfiles builds the states of the enabled profiles, as they are linked. Those for which lenient is true (being
// disabled, or enabled again) and whose target folders cannot be used are left out, with a warning: disabling must stay
// possible, to get out of such a state.
func (a *App) enabledProfiles(conf *config.Config, lenient func(s *config.Profile) bool) ([]*profileState, error) {
	var profiles []*profileState
	for _, linked := range conf.Enabled {
		s, err := a.linkedState(linked)
		var overlap *overlapError
		if err != nil && lenient(linked) && errors.As(err, &overlap) && s != nil {
			// Accepted by earlier versions: its links can still be removed (see overlapError).
			a.warnf("%s; its links are removed all the same.", err)
			err = nil
		}
		if err != nil && lenient(linked) {
			a.errorf("%s", err)
			a.warnf("profile '%s' cannot be loaded: its links (if any) are left in place; remove them by hand if needed.",
				linked.Name)
			continue
		}
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, s)
	}
	return profiles, nil
}

// split separates profiles into those named in names and the others.
func (a *App) split(profiles []*profileState, names []string) (in, out []*profileState) {
	for _, s := range profiles {
		found := false
		for _, n := range names {
			found = found || config.SameProfile(a.Managed, s.name, n)
		}
		if found {
			in = append(in, s)
		} else {
			out = append(out, s)
		}
	}
	return in, out
}

func (a *App) profileEnable(conf *config.Config, names []string) error {
	a.warnChanged(conf, names...)
	var added []*profileState
	for _, name := range names {
		linked := conf.Profile(a.Managed, name)
		if linked != nil {
			if _, c, _ := a.compare(linked); c == unchanged {
				a.printf("Profile '%s' is already enabled.\n", name)
				continue
			}
		}
		s, err := a.loadProfileState(name, true)
		if err != nil {
			return err
		}
		added = append(added, s)
	}
	if len(added) == 0 {
		return nil
	}
	again := a.namedIn(namesOf(added))
	current, err := a.enabledProfiles(conf, again)
	if err != nil {
		return err
	}
	removed, stay := a.split(current, namesOf(added))
	// Those enabled again keep their place.
	var enabled []*config.Profile
	placed := map[string]bool{}
	for _, linked := range conf.Enabled {
		for _, s := range added {
			if config.SameProfile(a.Managed, s.name, linked.Name) {
				linked = s.prof
				placed[s.name] = true
			}
		}
		enabled = append(enabled, linked)
	}
	for _, s := range added {
		if !placed[s.name] {
			enabled = append(enabled, s.prof)
		}
	}
	return a.changeProfiles(enabled, removed, added, stay)
}

// namedIn returns a function that tells whether a profile is one of names.
func (a *App) namedIn(names []string) func(s *config.Profile) bool {
	return func(s *config.Profile) bool {
		for _, name := range names {
			if config.SameProfile(a.Managed, s.Name, name) {
				return true
			}
		}
		return false
	}
}

func (a *App) profileDisable(conf *config.Config, names []string) error {
	var notEnabled []string
	for _, name := range names {
		if !conf.IsEnabled(a.Managed, name) {
			notEnabled = append(notEnabled, name)
		}
	}
	if len(notEnabled) > 0 {
		return fmt.Errorf("not enabled: %s ('%s' shows the enabled profiles)", quotedList(notEnabled),
			a.hint("profile list"))
	}
	a.warnChanged(conf, names...)
	current, err := a.enabledProfiles(conf, func(*config.Profile) bool { return true })
	if err != nil {
		return err
	}
	removed, stay := a.split(current, names)
	var enabled []*config.Profile
	for _, linked := range conf.Enabled {
		if !a.namedIn(names)(linked) {
			enabled = append(enabled, linked)
		}
	}
	return a.changeProfiles(enabled, removed, nil, stay)
}

func (a *App) profileSwitch(conf *config.Config, names []string) error {
	var added []*profileState
	var enabled []*config.Profile
	for _, name := range names {
		linked := conf.Profile(a.Managed, name)
		if linked != nil {
			if _, c, _ := a.compare(linked); c == unchanged {
				enabled = append(enabled, linked)
				continue
			}
		}
		s, err := a.loadProfileState(name, true)
		if err != nil {
			return err
		}
		added = append(added, s)
		enabled = append(enabled, s.prof)
	}
	current, err := a.enabledProfiles(conf, a.namedIn(namesOf(added)))
	if err != nil {
		return err
	}
	stay, removed := a.split(current, names)
	again, stay := a.split(stay, namesOf(added))
	removed = append(removed, again...)
	if len(added) == 0 && len(removed) == 0 && len(conf.Enabled) == len(names) {
		a.printf("The enabled profiles are unchanged.\n")
		return nil
	}
	return a.changeProfiles(enabled, removed, added, stay)
}

func namesOf(profiles []*profileState) []string {
	var names []string
	for _, s := range profiles {
		names = append(names, s.name)
	}
	return names
}

// changeProfiles unlinks the playbooks of the profiles in removed, links those of the profiles in added, keeps those of
// the profiles in stay, and saves enabled as the enabled profiles. A profile in both removed (as it is linked) and added
// (as its file defines it now) is enabled again: only the links that differ change. It is all-or-nothing.
func (a *App) changeProfiles(enabled []*config.Profile, removed, added, stay []*profileState) error {
	// Names that differ only in case are never enabled together (see profileAdd): the file would not be valid.
	for i, s := range enabled {
		for _, o := range enabled[:i] {
			if strings.EqualFold(s.Name, o.Name) {
				return fmt.Errorf("profiles '%s' and '%s' cannot be enabled together, as their names differ only in "+
					"case: run '%s' first", o.Name, s.Name, a.hint("profile disable "+o.Name))
			}
		}
	}
	scope := map[playbook.Key]bool{}
	for _, s := range added {
		again, _ := a.split([]*profileState{s}, namesOf(removed))
		if err := a.checkTargetFolders(s); err != nil {
			return fmt.Errorf("%w; profile '%s' cannot be enabled, so nothing was changed", err, s.name)
		}
		for _, e := range s.entries {
			if err := a.checkPlaybookFolders(e, s.targets, len(again) > 0); err != nil {
				return fmt.Errorf("%w; profile '%s' cannot be enabled, so nothing was changed", err, s.name)
			}
			scope[e.Key()] = true
		}
	}
	for _, s := range removed {
		for _, e := range s.entries {
			scope[e.Key()] = true
		}
	}
	from := append(append([]*profileState{}, stay...), removed...)
	to := append(append([]*profileState{}, stay...), added...)
	plan, err := a.transition(from, to, scope)
	if err != nil {
		return err
	}
	if len(plan.Conflicts()) > 0 {
		a.printConflicts(plan)
		a.errorf("nothing was changed: %s.", a.conflictAdvice(plan))
		return errSilent
	}
	a.warnDuplicates(plan, to)

	again, new := a.split(added, namesOf(removed))
	_, old := a.split(removed, namesOf(added))
	var what []string
	if len(old) > 0 {
		what = append(what, "disabling "+profileNames(old))
	}
	if len(again) > 0 {
		what = append(what, "enabling again "+profileNames(again))
	}
	if len(new) > 0 {
		what = append(what, "enabling "+profileNames(new))
	}
	if text := strings.Join(what, "; "); text != "" {
		a.printf("%s\n", strings.ToUpper(text[:1])+text[1:])
	}
	if err := a.checkEnabledWritable(); err != nil {
		return err
	}
	if err := a.confirm(plan); err != nil {
		return err
	}
	if err := playbook.Apply(plan, quiet); err != nil {
		return fmt.Errorf("%w; the enabled profiles were not changed", err)
	}
	if err := config.SaveConfig(a.Managed, &config.Config{Enabled: enabled}); err != nil {
		return a.undo(plan, err, "the enabled profiles were not changed")
	}
	a.cleanup(plan)
	a.warnSkipped(plan)
	a.warnUnignoredCreated(plan, to)
	if len(enabled) == 0 {
		a.printf("No profile is enabled now.\n")
	} else {
		a.printf("Enabled profiles: %s.\n", quotedList((&config.Config{Enabled: enabled}).Names()))
	}
	return nil
}
