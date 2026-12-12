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

// Package playbook computes playbook ids, discovers the artifacts each registered playbook provides for each kind of
// its profile's targets, and plans the link changes needed to add, update or remove playbooks, or to change the
// enabled profiles, in the target folders.
package playbook

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"syscall"
	"unicode"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
)

// Entry is a registered playbook with its computed id and resolved folder.
type Entry struct {
	config.Playbook
	// ID is the name, or "name@<last folder segment>" when several playbooks of its profile share the name.
	ID string
	// Profile is the profile the playbook is registered in.
	Profile string
	// Dir is the playbook folder, resolved against the managed folder, with links resolved.
	Dir string
}

// Key identifies a registered playbook: its profile, name and playbook folder.
type Key struct {
	Profile, Name, Dir string
}

// Key returns the entry's key.
func (e Entry) Key() Key {
	return Key{Profile: e.Profile, Name: e.Name, Dir: e.Dir}
}

// Label describes the entry in messages: "<id> (profile '<profile>')".
func (e Entry) Label() string {
	return fmt.Sprintf("%s (profile '%s')", e.ID, e.Profile)
}

// Entries builds the entries of the playbooks of a profile, computing their ids and resolving their folders against the
// managed folder.
func Entries(profile string, playbooks []config.Playbook, managed string) []Entry {
	count := map[string]int{}
	for _, p := range playbooks {
		count[p.Name]++
	}
	entries := make([]Entry, len(playbooks))
	for i, p := range playbooks {
		id, dir := p.Name, p.Dir(managed)
		if count[p.Name] > 1 {
			id = p.Name + "@" + filepath.Base(dir)
		}
		entries[i] = Entry{Playbook: p, ID: id, Profile: profile, Dir: dir}
	}
	return entries
}

// SourceDir returns the folder holding the playbook's artifacts of kind, with links resolved.
func (e Entry) SourceDir(kind string) string {
	folder, _ := e.Source(kind)
	return fsutil.Canonical(filepath.Join(e.Dir, filepath.FromSlash(folder)))
}

// Format returns the format of the playbook's artifacts of kind.
func (e Entry) Format(kind string) string {
	_, format := e.Source(kind)
	return format
}

// Owns reports whether a link named name in the target folder of kind, pointing to current, belongs to the playbook:
// it points to an entry of the same name in the playbook's folder for the kind, and the name matches its format.
func (e Entry) Owns(kind, name, current string) bool {
	return config.MatchFormat(e.Format(kind), name) && fsutil.SameName(filepath.Base(current), name) &&
		fsutil.SamePath(fsutil.Canonical(filepath.Dir(current)), e.SourceDir(kind))
}

// MayOwn reports whether a link named name in the target folder of kind, whose target cannot be resolved (target is
// its target as written, made absolute), may belong to the playbook: whether that target, read as text, or resolved
// as far as it can be (see fsutil.ResolveAsFar: for example, through the playbook's former path, now a link to it),
// is an entry of the same name in the playbook's folder for the kind (see Owns). That is all that can be told of such
// a link: its playbook's folder may be one that cannot be read for now.
func (e Entry) MayOwn(kind, name, target string) bool {
	clean := filepath.Clean(target)
	if !config.MatchFormat(e.Format(kind), name) || !fsutil.SameName(filepath.Base(clean), name) {
		return false
	}
	folder, _ := e.Source(kind)
	sources := []string{e.SourceDir(kind), filepath.Join(e.Dir, filepath.FromSlash(folder))}
	for _, dir := range []string{filepath.Dir(clean), fsutil.ResolveAsFar(filepath.Dir(clean))} {
		for _, source := range sources {
			if fsutil.SamePath(dir, source) {
				return true
			}
		}
	}
	return false
}

// MayOwner returns the entry, among entries, that a link in the target folder of kind, whose target cannot be
// resolved, may belong to (see MayOwn), or nil.
func MayOwner(entries []Entry, kind, name, target string) *Entry {
	for i := range entries {
		if entries[i].MayOwn(kind, name, target) {
			return &entries[i]
		}
	}
	return nil
}

// Owner returns the entry, among entries, that a link in the target folder of kind belongs to (see Owns), or nil.
func Owner(entries []Entry, kind, name, current string) *Entry {
	for i := range entries {
		if entries[i].Owns(kind, name, current) {
			return &entries[i]
		}
	}
	return nil
}

// Target is a profile's target folder for a kind, resolved.
type Target struct {
	Kind string
	// Folder is the target folder as configured.
	Folder string
	// Dir is the folder where the artifacts are linked.
	Dir string
	// Stop is the folder at which removing the folders that unlinking leaves empty stops (it is never removed): the
	// managed folder, or the %APPDATA% folder.
	Stop string
	// Config is the configuration folder (.aiplam) of the managed folder: links are never made inside it, nor in the
	// managed folder itself (its parent), however Dir leads there (see stillInside).
	Config string
}

// Group is the playbooks of a profile and its targets.
type Group struct {
	Profile string
	Entries []Entry
	Targets []Target
}

// Item is an artifact provided by a playbook.
type Item struct {
	Name   string
	Source string
}

// Items returns the artifacts that e provides for kind: the entries of its folder for the kind (files and folders
// alike) whose names match its format, except hidden ones, those with control characters (see config.HasControl) and
// links leading outside the playbook folder (or that would, for broken links), sorted by name. A playbook without a
// folder for the kind (or with something else than a folder there) provides none. A folder, or a link among its
// entries, that cannot be read is an error, not something missing, so that its links are not taken for gone.
func Items(e Entry, kind string) ([]Item, error) {
	dir := e.SourceDir(kind)
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("playbook %s: cannot read its subfolder for %s: %w", e.Label(), kind, err)
	case !info.IsDir():
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("playbook %s: cannot read its subfolder for %s: %w", e.Label(), kind, err)
	}
	top, err := fsutil.Resolve(e.Dir)
	if err != nil {
		return nil, fmt.Errorf("playbook %s: %w", e.Label(), err)
	}
	format := e.Format(kind)
	var items []Item
	for _, entry := range entries {
		name := entry.Name()
		src := filepath.Join(dir, name)
		if !config.MatchFormat(format, name) || config.HasControl(name) {
			continue
		}
		resolved, err := fsutil.Resolve(src)
		if err != nil {
			return nil, fmt.Errorf("playbook %s: %w", e.Label(), err)
		}
		if !fsutil.Inside(resolved, top) {
			continue
		}
		items = append(items, Item{Name: name, Source: src})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

// ActionKind is the kind of a planned change.
type ActionKind int

const (
	// Keep: the link exists and points to the right artifact.
	Keep ActionKind = iota
	// Create: the link is missing and will be created.
	Create
	// Remove: the link belongs to the playbook but must go; it will be removed.
	Remove
	// Conflict: the link cannot be created; the operation must be cancelled.
	Conflict
	// Skip: the link, to a file, is not created, as links to files cannot be created (on Windows, without developer
	// mode or administrator rights; see Plan.SkipFileLinks).
	Skip
)

// ConflictCause says why an action is a Conflict.
type ConflictCause int

const (
	// NotLink: something that is not a link exists where the link must go.
	NotLink ConflictCause = iota + 1
	// OtherLink: a link to another artifact (Action.Current) exists where the link must go.
	OtherLink
	// Exists: a link to the same artifact exists where the link must go, but it does not belong to the playbook (it
	// was made by another playbook or profile, or by hand).
	Exists
	// Duplicate: other playbooks (Action.Others) would link an artifact at the same place.
	Duplicate
	// SamePlaybook: the same playbook (same name and playbook folder) is registered in other profiles that would be
	// enabled together (Action.Others), and the target folders of those profiles overlap (Action.Link, one of this
	// profile's, and Action.Current, one of another's: see overlap).
	SamePlaybook
)

// Action is one planned change for one artifact in one target folder.
type Action struct {
	Kind ActionKind
	// Artifact is the kind of artifact.
	Artifact string
	// Name of the artifact (or of the playbook, for a SamePlaybook conflict).
	Name string
	// Link is the path of the link.
	Link string
	// Source is the artifact the link points (or must point) to.
	Source string
	// Stop is the folder at which removing the folders left empty stops (see Target.Stop).
	Stop string
	// Playbook describes the playbook the link belongs to (see Entry.Label); ID and Profile are its id and profile.
	Playbook    string
	ID, Profile string
	// Reason explains a Remove.
	Reason string
	// Cause explains a Conflict.
	Cause ConflictCause
	// Current is the target of the link found in the way, for an OtherLink conflict.
	Current string
	// Others describe the other playbooks of a Duplicate or SamePlaybook conflict.
	Others []string
	// madeDirs are the folders that Apply created for a Create's link, deepest first, which undoing it removes again.
	madeDirs []madeDir
	// linkKind is, for a Remove, the kind of the link removed, so that undoing it makes the same kind of link again.
	linkKind fsutil.LinkKind
	// top is, for a Create, the folder of the playbook its source must lie in (see stillInside).
	top string
	// config is, for a Create, the configuration folder its link must not be made in (see Target.Config).
	config string
}

// Plan is a set of link changes.
type Plan struct {
	Actions []Action
	// apart are the target folders that must not overlap while the plan is applied: those of each profile of the
	// state planned, and those of two of its profiles that register the same playbook, which are apart when planned
	// (see Apply).
	apart []apart
	// watched are the links of the playbooks out of scope, which the plan neither creates nor keeps, but which a link
	// it makes may lead elsewhere: as Keep actions, checked again once the links are made (see Apply).
	watched []Action
}

// apart is a pair of target folders that must not overlap: of one profile, or of two profiles that register the same
// playbook; whose describes them, for errors.
type apart struct {
	a, b  Target
	whose string
}

// Conflicts returns the conflicting actions.
func (p Plan) Conflicts() []Action { return p.filter(Conflict) }

// Skipped returns the links to files that are not created (see SkipFileLinks).
func (p Plan) Skipped() []Action { return p.filter(Skip) }

// SkipFileLinks turns the creations of links to files into Skip actions, for when links to files cannot be created.
// So does it with the conflicts with what is found where such a link must go (NotLink, OtherLink and Exists), as
// nothing will be created there; conflicts between playbooks (Duplicate and SamePlaybook) stay, as they are conflicts
// in the configuration.
func (p *Plan) SkipFileLinks() {
	for i, a := range p.Actions {
		if wantsFileLink(a) {
			p.Actions[i].Kind, p.Actions[i].Cause, p.Actions[i].Current = Skip, 0, ""
		}
	}
}

// WantsFileLinks reports whether the plan would create a link to a file, or is in conflict with what is found where
// one must go: whether SkipFileLinks would change it.
func (p Plan) WantsFileLinks() bool {
	for _, a := range p.Actions {
		if wantsFileLink(a) {
			return true
		}
	}
	return false
}

// wantsFileLink reports whether an action creates a link to a file, or is a conflict with what is found where one
// must go (see SkipFileLinks).
func wantsFileLink(a Action) bool {
	inTheWay := a.Kind == Conflict && (a.Cause == NotLink || a.Cause == OtherLink || a.Cause == Exists)
	return (a.Kind == Create || inTheWay) && !fsutil.IsDir(a.Source)
}

// Changes returns the actions that would change something (removals, then creations).
func (p Plan) Changes() []Action {
	var out []Action
	for _, i := range p.changes() {
		out = append(out, p.Actions[i])
	}
	return out
}

// changes returns the indexes of the actions that would change something, in the order of Changes.
func (p Plan) changes() []int {
	var out []int
	for i, a := range p.Actions {
		if a.Kind == Remove {
			out = append(out, i)
		}
	}
	// The deepest links first: one may be reached through a link to a folder that is removed too.
	depth := func(i int) int { return strings.Count(p.Actions[i].Link, string(filepath.Separator)) }
	slices.SortStableFunc(out, func(i, j int) int { return depth(j) - depth(i) })
	for i, a := range p.Actions {
		if a.Kind == Create {
			out = append(out, i)
		}
	}
	return out
}

func (p Plan) filter(kind ActionKind) []Action {
	var out []Action
	for _, a := range p.Actions {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

// want is a link that a playbook wants.
type want struct {
	source string
	kind   string
	entry  Entry
}

// Transition plans the link changes of the playbooks in scope when the linked state goes from the groups in from (the
// enabled profiles now) to those in to (the enabled profiles afterwards). The links of playbooks out of scope are
// never touched. For the playbooks in scope:
//   - their links in from that to does not want any more (with the same artifact) are removed;
//   - their links in to are created, or kept when they already belong to them in from (a link that a playbook
//     leaving wants to keep for a playbook arriving, with the same artifact, is kept too, when that playbook
//     owns it, see Owns);
//   - every link belongs to exactly one playbook of one profile, so a link that to wants more than once, or that
//     already exists without belonging to the playbook (whatever it points to), is a conflict, as is the same playbook
//     in two profiles of to whose target folders overlap (see overlap); with target folders apart, each profile links
//     it in its own folders.
func Transition(from, to []Group, scope map[Key]bool) (Plan, error) {
	var plan Plan
	type entryKind struct {
		key  Key
		kind string
	}
	cache := map[entryKind][]Item{}
	items := func(e Entry, kind string) ([]Item, error) {
		k := entryKind{e.Key(), kind}
		if its, ok := cache[k]; ok {
			return its, nil
		}
		its, err := Items(e, kind)
		cache[k] = its
		return its, err
	}

	// Links are told apart by where they are, as the system sees them (see places.key), so that target folders that
	// are the same folder (through a link, or in another case on a disk that ignores it) collide.
	keys := newPlaces()
	key := func(dir, name string) string { return keys.key(dir, name) }

	// What every playbook of to wants linked, by link.
	wants := map[string][]want{}
	for _, g := range to {
		for _, e := range g.Entries {
			for _, t := range g.Targets {
				its, err := items(e, t.Kind)
				if err != nil {
					return plan, err
				}
				for _, it := range its {
					k := key(t.Dir, it.Name)
					wants[k] = append(wants[k], want{source: it.Source, kind: t.Kind, entry: e})
					if !scope[e.Key()] {
						plan.watched = append(plan.watched, Action{Kind: Keep, Artifact: t.Kind, Name: it.Name,
							Link: filepath.Join(t.Dir, it.Name), Source: it.Source, Stop: t.Stop, Playbook: e.Label(),
							ID: e.ID, Profile: e.Profile, top: e.Dir, config: t.Config})
					}
				}
			}
		}
	}

	// The target folders of each profile of to, which must not overlap (which loading the profile checks too): every
	// link is made in one of them, for one kind. Those of every profile are kept apart while the plan is applied, as a
	// link it makes may lead one of them into another, whether the profile is in scope or not.
	for _, g := range to {
		if a, b, ok, err := Overlapping(g.Targets); err != nil || ok {
			if !slices.ContainsFunc(g.Entries, func(e Entry) bool { return scope[e.Key()] }) {
				continue // not made worse by this plan (status reports it)
			}
			if err == nil {
				err = fmt.Errorf("target folders '%s' and '%s' are the same folder, or one is inside the other", a.Dir,
					b.Dir)
			}
			return plan, fmt.Errorf("profile '%s': %w", g.Profile, err)
		}
		for i, a := range g.Targets {
			for _, b := range g.Targets[i+1:] {
				plan.apart = append(plan.apart, apart{a: a, b: b, whose: fmt.Sprintf("profile '%s'", g.Profile)})
			}
		}
	}

	// The same playbook in two profiles of to: allowed when their target folders are apart, as each profile then links
	// it in folders of its own (which Apply checks again); when they overlap, its artifacts are not planned (they would
	// only repeat the conflict), and the conflict is reported once, even when several of its registrations are in
	// scope.
	// Those of the same playbook in two profiles that are apart now are kept apart while the plan is applied, whether
	// the playbook is in scope or not.
	samePlaybook := map[Key]bool{}
	reported := map[Key]bool{}
	for i, g := range to {
		for _, e := range g.Entries {
			inScope := scope[e.Key()]
			var others []string
			var mine, theirs Target
			for j, o := range to {
				if j == i {
					continue
				}
				for _, f := range o.Entries {
					if f.Name != e.Name || !fsutil.SamePath(f.Dir, e.Dir) {
						continue
					}
					a, b, ok, err := overlap(keys, g.Targets, o.Targets)
					if (err != nil || ok) && !inScope && !scope[f.Key()] {
						continue // not made worse by this plan (status reports it)
					}
					if err != nil {
						return plan, fmt.Errorf("playbook %s, also in %s: %w", e.Label(), f.Label(), err)
					}
					if ok {
						if !inScope {
							continue // reported from the registration in scope
						}
						if len(others) == 0 {
							mine, theirs = a, b
						}
						others = append(others, f.Label())
						continue
					}
					if j > i { // each pair once
						for _, a := range g.Targets {
							for _, b := range o.Targets {
								plan.apart = append(plan.apart, apart{a: a, b: b,
									whose: fmt.Sprintf("playbook %s, also in %s", e.Label(), f.Label())})
							}
						}
					}
				}
			}
			if len(others) > 0 {
				samePlaybook[e.Key()] = true
				if pair := (Key{Name: e.Name, Dir: e.Dir}); !reported[pair] {
					reported[pair] = true
					plan.Actions = append(plan.Actions, Action{Kind: Conflict, Cause: SamePlaybook, Name: e.Name,
						Playbook: e.Label(), ID: e.ID, Profile: e.Profile, Source: e.Dir, Others: others,
						Link: mine.Dir, Current: theirs.Dir})
				}
			}
		}
	}

	// Removals.
	removed := map[string]bool{}
	transferred := map[string]bool{}
	inTo := map[Key]bool{}
	// redefined reports whether a playbook of to no longer links, for kind, what it did from in dir: its profile was
	// enabled again with another definition.
	redefined := func(e Entry, t Target) bool {
		for _, g := range to {
			for _, f := range g.Entries {
				if f.Key() != e.Key() {
					continue
				}
				for _, o := range g.Targets {
					if o.Kind == t.Kind && fsutil.SamePath(o.Dir, t.Dir) {
						return f.Format(t.Kind) != e.Format(t.Kind) || f.SourceDir(t.Kind) != e.SourceDir(t.Kind)
					}
				}
			}
		}
		return true
	}
	profilesTo := map[string]bool{}
	for _, g := range to {
		profilesTo[g.Profile] = true
		for _, e := range g.Entries {
			inTo[e.Key()] = true
		}
	}
	for _, g := range from {
		for _, e := range g.Entries {
			if !scope[e.Key()] {
				continue
			}
			for _, t := range g.Targets {
				dirEntries, err := os.ReadDir(t.Dir)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return plan, err
				}
				for _, de := range dirEntries {
					name := de.Name()
					link, k := filepath.Join(t.Dir, name), key(t.Dir, name)
					if removed[k] || transferred[k] || !config.MatchFormat(e.Format(t.Kind), name) {
						continue // a name the playbook's links cannot have: not inspected, whatever it is
					}
					state, current, err := fsutil.Inspect(link)
					if err != nil && state != fsutil.Link {
						return plan, err
					}
					// A link whose target cannot be resolved (or whose target's folder cannot, when it holds no '..')
					// may still be the playbook's, when its folder cannot be read for now: then it can be neither kept
					// nor removed. When even its target as written leads elsewhere, it is not the playbook's, and is
					// left as it is (status reports it).
					if err == nil && state == fsutil.Link && !e.Owns(t.Kind, name, current) {
						_, err = fsutil.Resolve(filepath.Dir(current))
					}
					if err != nil && e.MayOwn(t.Kind, name, current) {
						return plan, fmt.Errorf("cannot tell whether %s is a link of playbook %s, as its target cannot be "+
							"resolved (%w): check that the playbook folder can be read", link, e.Label(), err)
					}
					if err != nil || state != fsutil.Link || !e.Owns(t.Kind, name, current) {
						continue
					}
					// A link that cannot be followed, although its artifact is there, is made again: written by hand
					// with a final '/' after a file, for example, it leads nowhere, but looks like the right link.
					followable := true
					if _, err := os.Stat(link); err != nil {
						_, err = os.Stat(current)
						followable = err != nil
					}
					keep := false
					for _, w := range wants[k] {
						// Only if that playbook would take the link for its own: another link to the same artifact is
						// replaced, or it would be left behind by that playbook's removal.
						if followable && sameFolder(w.source, current) && w.entry.Owns(w.kind, name, current) {
							keep = true
							if scope[w.entry.Key()] {
								transferred[k] = true
							}
						}
					}
					if keep {
						continue
					}
					reason := "no longer in the playbook"
					switch {
					case !profilesTo[g.Profile]:
						reason = "profile disabled"
					case !inTo[e.Key()]:
						reason = "playbook removed"
					case redefined(e, t):
						reason = "profile changed"
					default:
						if _, err := os.Stat(current); err != nil {
							reason = "broken link: its artifact no longer exists"
						} else if !followable {
							reason = "broken link: it cannot be followed as it is written"
						}
					}
					removed[k] = true
					plan.Actions = append(plan.Actions, Action{Kind: Remove, Artifact: t.Kind, Name: name, Link: link,
						Source: current, Stop: t.Stop, Playbook: e.Label(), ID: e.ID, Profile: e.Profile, Reason: reason,
						linkKind: fsutil.KindOf(link)})
				}
			}
		}
	}

	// Creations.
	duplicates := map[string]bool{}
	for _, g := range to {
		for _, e := range g.Entries {
			if !scope[e.Key()] || samePlaybook[e.Key()] {
				continue
			}
			for _, t := range g.Targets {
				its, _ := items(e, t.Kind)
				for _, it := range its {
					link, k := filepath.Join(t.Dir, it.Name), key(t.Dir, it.Name)
					act := Action{Artifact: t.Kind, Name: it.Name, Link: link, Source: it.Source, Stop: t.Stop,
						Playbook: e.Label(), ID: e.ID, Profile: e.Profile, top: e.Dir, config: t.Config}
					// Every other want of the same place: other playbooks, or this one through another target folder
					// that is the same folder.
					var others []string
					self := false
					for _, w := range wants[k] {
						if !self && w.entry.Key() == e.Key() && w.source == it.Source {
							self = true
							continue
						}
						others = append(others, w.entry.Label())
					}
					if len(others) > 0 {
						if !duplicates[k] {
							duplicates[k] = true
							act.Kind, act.Cause, act.Others = Conflict, Duplicate, others
							plan.Actions = append(plan.Actions, act)
						}
						continue
					}
					if transferred[k] {
						act.Kind = Keep
						plan.Actions = append(plan.Actions, act)
						continue
					}
					state, current := fsutil.Missing, ""
					unresolved := false
					if !removed[k] {
						var err error
						// A link whose target cannot be resolved is in the way like any other (current is its
						// target as written), and never the link to the same artifact.
						if state, current, err = fsutil.Inspect(link); err != nil && state != fsutil.Link {
							return plan, err
						}
						unresolved = err != nil
					}
					switch {
					case state == fsutil.Missing:
						act.Kind = Create
					case state == fsutil.Link && !unresolved && sameFolder(current, it.Source):
						act.Kind, act.Cause = Conflict, Exists
					case state == fsutil.Link:
						act.Kind, act.Cause, act.Current = Conflict, OtherLink, current
					default:
						act.Kind, act.Cause = Conflict, NotLink
					}
					plan.Actions = append(plan.Actions, act)
				}
			}
		}
	}
	return plan, nil
}

// Overlapping returns the first two of targets that overlap: that are the same folder, or one of which lies inside
// the other, as the system sees them (see places.inside). It fails when that cannot be told.
func Overlapping(targets []Target) (Target, Target, bool, error) {
	keys := newPlaces()
	for i := range targets {
		for j := i + 1; j < len(targets); j++ {
			if a, b, ok, err := overlap(keys, targets[i:i+1], targets[j:j+1]); err != nil || ok {
				return a, b, ok, err
			}
		}
	}
	return Target{}, Target{}, false, nil
}

// overlap returns the first target folders of a and of b that overlap: that are the same folder, or one of which lies
// inside the other, as the system sees them (see places.inside). It fails when that cannot be told.
func overlap(p *places, a, b []Target) (Target, Target, bool, error) {
	for _, x := range a {
		for _, y := range b {
			in, err := p.inside(x.Dir, y.Dir)
			if err == nil && !in {
				in, err = p.inside(y.Dir, x.Dir)
			}
			if err != nil {
				return x, y, false, fmt.Errorf("cannot tell whether target folders '%s' and '%s' overlap: %w", x.Dir,
					y.Dir, err)
			}
			if in {
				return x, y, true, nil
			}
		}
	}
	return Target{}, Target{}, false, nil
}

// places tells links apart by where they are, as the system sees them: two paths to one place have the same key.
type places struct {
	resolved map[string]string // target folders, with links resolved
	seen     []seenDir         // existing folders, by the first spelling seen of each
	folds    map[string]bool   // whether the disk of an existing folder ignores case
}

type seenDir struct {
	path string
	info os.FileInfo
}

func newPlaces() *places {
	return &places{resolved: map[string]string{}, folds: map[string]bool{}}
}

// inside reports whether path is dir, or lies inside it, as the system sees them: whether path (with its links
// resolved), or one of its parents, is dir itself (the same folder, when dir exists: see fsutil.Inside; which also
// tells apart the same folder mounted at two places), or is at the same place as dir (see key), however each is
// spelled, through links, or in another case on a disk that ignores it, existing or not. It fails when either cannot
// be resolved (a loop of links, a folder it cannot read...), as where it leads is then unknown.
func (p *places) inside(path, dir string) (bool, error) {
	resolvedDir, err := fsutil.Resolve(dir)
	if err != nil {
		return false, err
	}
	resolved, err := fsutil.Resolve(path)
	if err != nil {
		return false, err
	}
	if fsutil.IsDir(resolvedDir) && fsutil.Inside(resolved, resolvedDir) {
		return true, nil
	}
	top := p.key(resolvedDir, "")
	for q := resolved; ; q = filepath.Dir(q) {
		if p.key(q, "") == top {
			return true, nil
		}
		if filepath.Dir(q) == q {
			return false, nil
		}
	}
}

// key returns the key of the link name in the target folder dir: its path with links resolved, in which the deepest
// folder that exists is spelled as the first path seen to the same folder (so that two spellings of one folder, such
// as another case on a disk that ignores it, count as one), and what follows it is in lower case when names in that
// folder are compared ignoring case (see ignoresCase).
func (p *places) key(dir, name string) string {
	r, ok := p.resolved[dir]
	if !ok {
		r = dir
		if res, err := fsutil.Resolve(dir); err == nil {
			r = res
		}
		p.resolved[dir] = r
	}
	full := filepath.Join(r, name)
	existing := filepath.Dir(full)
	var info os.FileInfo
	for {
		var err error
		if info, err = os.Stat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return full
		}
		existing = parent
	}
	rest, _ := filepath.Rel(existing, full)
	same := false
	for _, s := range p.seen {
		if os.SameFile(s.info, info) {
			existing, same = s.path, true
			break
		}
	}
	if !same {
		p.seen = append(p.seen, seenDir{existing, info})
	}
	folds, ok := p.folds[existing]
	if !ok {
		folds = ignoresCase(existing)
		p.folds[existing] = folds
	}
	if folds {
		rest = strings.ToLower(rest)
	}
	return filepath.Join(existing, rest)
}

// ignoresCase reports whether names in dir (which exists) are compared ignoring case: not when two of its entries have
// names that differ only in case; else, whether an entry of dir with letters in its name is found again with their
// case swapped, as the same entry (two names of one file, hard links, are told apart by the listing first). That
// depends on the disk of dir itself (dir may be where another disk is mounted), and on Windows, on the folder. With
// no such entry, it asks the same of dir, and then of its parents, in their own parent; when no name has letters, it
// answers what the system usually does (on Windows and macOS, ignore case). Those answers can be wrong for an empty
// folder whose case rules differ from its parent's: links that then collide fail when made, and are undone.
func ignoresCase(dir string) bool {
	if items, err := os.ReadDir(dir); err == nil {
		seen := map[string]bool{}
		for _, item := range items {
			lower := strings.ToLower(item.Name())
			if seen[lower] {
				return false // two entries whose names differ only in case: the folder tells them apart
			}
			seen[lower] = true
		}
		for _, item := range items {
			if folds, ok := foundSwapped(dir, item.Name()); ok {
				return folds
			}
		}
	}
	for d := dir; filepath.Dir(d) != d; d = filepath.Dir(d) {
		if folds, ok := foundSwapped(filepath.Dir(d), filepath.Base(d)); ok {
			return folds
		}
	}
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// foundSwapped reports whether the entry name of dir is found again with the case of its letters swapped, as the same
// entry; ok is false when its name has no letters.
func foundSwapped(dir, name string) (found, ok bool) {
	swapped := strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, name)
	if swapped == name {
		return false, false
	}
	a, errA := os.Lstat(filepath.Join(dir, name))
	b, errB := os.Lstat(filepath.Join(dir, swapped))
	return errA == nil && errB == nil && os.SameFile(a, b), true
}

// sameLink reports whether a link's target, current (as Inspect returns it), is source: the same name in the same
// folder, as ownership is decided (see Owns); not merely a path to the same place in the end.
func sameLink(current, source string) bool {
	return fsutil.SameName(filepath.Base(current), filepath.Base(source)) &&
		fsutil.SamePath(fsutil.Canonical(filepath.Dir(current)), fsutil.Canonical(filepath.Dir(source)))
}

// sameFolder reports whether two paths lead to the same place once links are resolved, so that a link made through
// a path that has since become a link (for example, a playbook moved and linked from its old location) still counts.
func sameFolder(a, b string) bool {
	return fsutil.SamePath(fsutil.Canonical(a), fsutil.Canonical(b))
}

// Apply performs the removals and then the creations of a plan that has no conflicts, creating the folders of the
// links when needed (it records them in the plan's actions, so that Revert removes them too). It is all-or-nothing:
// when a change fails, the changes already made are undone (and report has been called for them) before returning
// the error.
func Apply(plan Plan, report func(Action)) error {
	if len(plan.Conflicts()) > 0 {
		return errors.New("the plan has conflicts")
	}
	if len(plan.changes()) == 0 {
		return nil
	}
	// Target folders that must stay apart, checked before changing anything: they may have changed since planning.
	if err := stillApart(plan.apart); err != nil {
		return err
	}
	// The links that stay and are there now: none may be lost with a link that is removed.
	var there []*Action
	if len(plan.filter(Remove)) > 0 {
		for i := range plan.Actions {
			if a := &plan.Actions[i]; a.Kind == Keep && reached(a) {
				there = append(there, a)
			}
		}
		for i := range plan.watched {
			if w := &plan.watched[i]; reached(w) {
				there = append(there, w)
			}
		}
	}
	var done []Action
	for _, i := range plan.changes() {
		a := &plan.Actions[i]
		var err error
		switch a.Kind {
		case Create:
			// Checked again now: a link made earlier by the same plan may have changed where this one would go.
			if err = stillInside(a); err != nil {
				break
			}
			missing := missingDirs(filepath.Dir(a.Link), a.Stop)
			err = os.MkdirAll(filepath.Dir(a.Link), 0o755)
			var merr error
			a.madeDirs, merr = made(missing) // also those made before failing
			if merr != nil {
				err = errors.Join(err, merr) // both, when making the folders failed too
			}
			if err == nil {
				err = fsutil.CreateLink(a.Link, a.Source)
			}
		case Remove:
			err = fsutil.RemoveLink(a.Link)
		}
		if err != nil {
			rerr := removeDirs(a.madeDirs)
			a.madeDirs = nil
			rerr = errors.Join(rerr, Revert(done)) // both, when both failed
			if rerr != nil {
				return fmt.Errorf("%w; undoing the changes already made also failed: %v", err, rerr)
			}
			if len(done) > 0 {
				return fmt.Errorf("%w; the changes already made were undone", err)
			}
			return err
		}
		done = append(done, *a)
		if report != nil {
			report(*a)
		}
	}
	for _, a := range there {
		if reached(a) {
			continue
		}
		err := fmt.Errorf("%s, a link of playbook %s, would no longer be there: it is reached through a link that this "+
			"command removes", a.Link, a.Playbook)
		if rerr := Revert(done); rerr != nil {
			return fmt.Errorf("%w; undoing the changes already made also failed: %v", err, rerr)
		}
		return fmt.Errorf("%w; the changes already made were undone (disable the profile of that playbook, or remove "+
			"it, first or at the same time)", err)
	}
	// Once all are made, each link made, and each one kept, is checked again: a link made may have changed where
	// another one leads.
	var check []*Action
	for i := range done {
		if done[i].Kind == Create {
			check = append(check, &done[i])
		}
	}
	if len(check) > 0 {
		for i := range plan.Actions {
			if plan.Actions[i].Kind == Keep {
				check = append(check, &plan.Actions[i])
			}
		}
		// And so is each link of the playbooks out of scope that is there.
		for i := range plan.watched {
			w := &plan.watched[i]
			if state, current, err := fsutil.Inspect(w.Link); err == nil && state == fsutil.Link &&
				sameLink(current, w.Source) {
				check = append(check, w)
			}
		}
	}
	for _, a := range check {
		if err := stillInside(a); err != nil {
			if rerr := Revert(done); rerr != nil {
				return fmt.Errorf("%w; undoing the changes already made also failed: %v", err, rerr)
			}
			return fmt.Errorf("%w; the changes already made were undone", err)
		}
	}
	// And so are the target folders that must stay apart: a link made may have changed where one of them leads.
	if err := stillApart(plan.apart); err != nil {
		if rerr := Revert(done); rerr != nil {
			return fmt.Errorf("%w; undoing the changes already made also failed: %v", err, rerr)
		}
		return fmt.Errorf("%w; the changes already made were undone", err)
	}
	return nil
}

// reached reports whether the link of a (Keep) action is there, leading to its source.
func reached(a *Action) bool {
	state, current, err := fsutil.Inspect(a.Link)
	return err == nil && state == fsutil.Link && sameLink(current, a.Source)
}

// stillApart fails when two target folders that must stay apart (of one profile, or of two profiles that register the
// same playbook) overlap, as the system sees them now, or when that cannot be told any more.
func stillApart(pairs []apart) error {
	keys := newPlaces()
	checked := map[[2]string]bool{} // the same two folders can be in several pairs (one per playbook shared)
	for _, pair := range pairs {
		if checked[[2]string{pair.a.Dir, pair.b.Dir}] {
			continue
		}
		checked[[2]string{pair.a.Dir, pair.b.Dir}] = true
		_, _, ok, err := overlap(keys, []Target{pair.a}, []Target{pair.b})
		if err != nil {
			return fmt.Errorf("%s: %w", pair.whose, err)
		}
		if ok {
			return fmt.Errorf("%s: target folders '%s' and '%s' now overlap (they are the same folder, or one is "+
				"inside the other), and links must go to separate folders", pair.whose, pair.a.Dir, pair.b.Dir)
		}
	}
	return nil
}

// stillInside fails when the folder of a Create's link no longer leads inside its Stop folder (the managed folder, or
// %APPDATA%), or its source no longer inside its playbook folder, once links are resolved (or cannot be resolved any
// more, as through a loop): a link made by the plan may lead elsewhere.
func stillInside(a *Action) error {
	if a.Stop != "" {
		dir := filepath.Dir(a.Link)
		if err := leadsInside(dir, a.Stop, "makes links inside it"); err != nil {
			return err
		}
		if err := leadsApart(dir, a.Stop, a.config); err != nil {
			return err
		}
	}
	if a.top != "" {
		if err := leadsInside(a.Source, a.top, "links artifacts inside it"); err != nil {
			return err
		}
	}
	return nil
}

// leadsApart fails when dir, a folder where a link is made, once links are resolved, is stop itself (the managed
// folder, or %APPDATA%) or the managed folder (the parent of config), or lies inside config (its .aiplam folder), as
// target folders never can, however they are written: a link made by the plan may lead one there.
func leadsApart(dir, stop, config string) error {
	resolved, err := fsutil.Resolve(dir)
	if err != nil {
		return err
	}
	tops := []string{stop}
	if config != "" {
		tops = append(tops, filepath.Dir(config))
	}
	for _, top := range tops {
		resolvedTop, err := fsutil.Resolve(top)
		if err != nil {
			return err
		}
		if fsutil.Inside(resolved, resolvedTop) && fsutil.Inside(resolvedTop, resolved) {
			return fmt.Errorf("'%s' now leads to '%s' itself, through a link made by this command: aiplam never makes "+
				"links there", dir, top)
		}
	}
	if config != "" {
		resolvedConfig, err := fsutil.Resolve(config)
		if err != nil {
			return err
		}
		if fsutil.Inside(resolved, resolvedConfig) {
			return fmt.Errorf("'%s' now leads inside '%s', through a link made by this command: aiplam never makes "+
				"links there", dir, config)
		}
	}
	return nil
}

// leadsInside fails when path, once links are resolved, does not lead inside top; does says what aiplam does inside
// top, for the error.
func leadsInside(path, top, does string) error {
	resolved, err := fsutil.Resolve(path)
	if err != nil {
		return err
	}
	resolvedTop, err := fsutil.Resolve(top)
	if err != nil {
		return err
	}
	if !fsutil.Inside(resolved, resolvedTop) {
		return fmt.Errorf("'%s' now leads outside '%s', to '%s', through a link made by this command: aiplam only %s",
			path, top, resolved, does)
	}
	return nil
}

// missingDirs returns dir and its parents that do not exist, deepest first, up to (and never including) stop.
func missingDirs(dir, stop string) []string {
	var dirs []string
	for ; fsutil.Within(dir, stop) && !fsutil.SamePath(dir, stop); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// madeDir is a folder that Apply made, as it found it then, so that only that folder is ever removed.
type madeDir struct {
	path string
	info os.FileInfo
}

// made returns the folders of dirs that exist now, as madeDirs, and the first error finding out whether one does.
func made(dirs []string) ([]madeDir, error) {
	var out []madeDir
	var first error
	for _, dir := range dirs {
		info, err := os.Lstat(dir)
		switch {
		case err == nil && info.IsDir():
			// On Windows, os.SameFile reads a file's identity the first time it is asked, from its path, and keeps it:
			// asking now keeps the identity of the folder made, not of whatever is at its path when it is compared.
			// When it cannot be read (it then reports false), the folder is not recorded: it is never removed.
			if os.SameFile(info, info) {
				out = append(out, madeDir{dir, info})
			}
		case err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil:
			first = err
		}
	}
	return out, first
}

// removeDirs removes the folders of dirs (deepest first) that are empty, and returns the first error removing one of
// them, or finding out whether it can. Folders with something in them are kept, and so is anything found in the place
// of one that is not that same folder (a link, or another folder): that is no error.
func removeDirs(dirs []madeDir) error {
	var first error
	for _, d := range dirs {
		dir := d.path
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil && (!info.IsDir() || !os.SameFile(info, d.info)) {
			continue
		}
		var entries []os.DirEntry
		if err == nil {
			entries, err = os.ReadDir(dir)
		}
		if errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) > 0) {
			continue
		}
		if err == nil {
			err = os.Remove(dir)
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Revert undoes creations and removals applied by Apply, last first: it removes the created links (only if they are
// still links to their source) and the folders Apply created for them (only if empty), and recreates the removed ones
// (only if nothing has taken their place). It tries every action and returns the first error.
func Revert(actions []Action) error {
	var first error
	for i := len(actions) - 1; i >= 0; i-- {
		a := actions[i]
		var err error
		switch a.Kind {
		case Create:
			// A link that cannot be resolved where the link was made: it cannot be told whether it is that link.
			if state, current, ierr := fsutil.Inspect(a.Link); ierr != nil {
				err = ierr
			} else if state == fsutil.Link && sameLink(current, a.Source) {
				err = fsutil.RemoveLink(a.Link)
			}
			if err == nil {
				err = removeDirs(a.madeDirs)
			}
		case Remove:
			// Something else in the place of the link removed is left as it is, but the link was not put back.
			state, current, ierr := fsutil.Inspect(a.Link)
			switch {
			case ierr != nil && state != fsutil.Link:
				err = ierr
			case state == fsutil.Missing:
				if err = os.MkdirAll(filepath.Dir(a.Link), 0o755); err == nil {
					err = fsutil.RestoreLink(a.Link, a.Source, a.linkKind)
				}
			case ierr == nil && state == fsutil.Link && sameLink(current, a.Source):
				// the same link is back
			default:
				err = fmt.Errorf("%s was not put back, as something else is there now", a.Link)
			}
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Cleanup removes the folders that the removals of an applied plan left empty: the folder of each removed link and,
// as they become empty too, its parents, up to (and never including) the action's Stop folder. Folders holding
// anything else (such as artifacts added by hand) are kept, and so are links to folders. It reports each folder
// removed.
func Cleanup(plan Plan, report func(dir string)) {
	for _, a := range plan.Actions {
		if a.Kind != Remove || a.Stop == "" {
			continue
		}
		for dir := filepath.Dir(a.Link); !fsutil.SamePath(dir, a.Stop) && fsutil.Within(dir, a.Stop); {
			info, err := os.Lstat(dir)
			if err != nil || !info.IsDir() {
				break
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
				break
			}
			if os.Remove(dir) != nil {
				break
			}
			if report != nil {
				report(dir)
			}
			dir = filepath.Dir(dir)
		}
	}
}
