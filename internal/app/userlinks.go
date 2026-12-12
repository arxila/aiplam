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
	"io"
	"os"
	"path"
	"path/filepath"

	"arxila.io/aiplam/internal/config"
	"arxila.io/aiplam/internal/fsutil"
	"arxila.io/aiplam/internal/playbook"
)

// A project's links must not duplicate those of the user managed folder: agents read both the user-level folders and
// the project's, so an artifact linked in both (another clone of the same playbook, the same playbook at another
// version, or another playbook with an artifact of the same name) would be read twice. Only the user managed folder is
// checked, from projects: it knows nothing of its projects, and two projects never share their folders.

// userLink is a link in a target folder of the user managed folder that belongs to one of its enabled profiles.
type userLink struct {
	path     string // the link
	playbook string // its playbook (see playbook.Entry.Label)
}

// duplicate is a link of the managed folder (made, or to be made) with the same name as a userLink, in a counterpart
// folder (see counterparts).
type duplicate struct {
	link string
	user userLink
}

// text describes the duplicate.
func (a *App) duplicateText(d duplicate) string {
	return fmt.Sprintf("'%s' would duplicate '%s', linked by playbook %s of the user managed folder: agents would read "+
		"it twice", a.pretty(d.link), a.pretty(d.user.path), d.user.playbook)
}

// userLinks returns the links that belong to the enabled profiles of the user managed folder, by their folders (as
// resolved by config.TargetDir), or nil when the managed folder is the user managed folder itself, or the home folder
// is not managed. Profiles that cannot be loaded are left out, with a warning.
func (a *App) userLinks() map[string][]userLink {
	home := fsutil.Canonical(a.Home)
	if a.isUser() || !config.IsManaged(home) {
		return nil
	}
	conf, err := config.LoadConfig(home, true)
	if errors.Is(err, config.ErrNotInitialized) {
		return nil
	}
	if err != nil {
		a.warnf("the configuration of the user managed folder cannot be read (%v), so the links of this managed folder "+
			"were not checked against its links; 'aiplam status --user' tells more.", err)
		return nil
	}
	// The same App, acting on the user managed folder, quietly: only to build the states of its profiles.
	u := *a
	u.Managed, u.user, u.locked, u.managedShown = home, true, false, true
	u.Stdout, u.Stderr = io.Discard, io.Discard
	links := map[string][]userLink{}
	for _, linked := range conf.Enabled {
		s, err := u.linkedState(linked)
		var overlap *overlapError
		if err != nil && !(errors.As(err, &overlap) && s != nil) {
			a.warnf("profile '%s' of the user managed folder cannot be loaded (%v), so the links of this managed folder "+
				"were not checked against its links.", linked.Name, err)
			continue
		}
		for _, t := range s.targets {
			items, err := os.ReadDir(t.Dir)
			if err != nil {
				continue
			}
			for _, item := range items {
				link := filepath.Join(t.Dir, item.Name())
				state, current, err := fsutil.Inspect(link)
				if err != nil || state != fsutil.Link {
					continue
				}
				if e := playbook.Owner(s.entries, t.Kind, item.Name(), current); e != nil {
					links[t.Dir] = append(links[t.Dir], userLink{path: link, playbook: e.Label()})
				}
			}
		}
	}
	return links
}

// counterparts returns the folders of the user managed folder where agents read what they read in target folder (as
// written in a profile of the managed folder): the same folder under the home folder, and the user folders of the
// agent templates that read the kind in that folder in projects (.github/skills: ~/.copilot/skills).
func (a *App) counterparts(folder string) []string {
	home := fsutil.Canonical(a.Home)
	folder = path.Clean(filepath.ToSlash(folder))
	folders := []string{folder}
	for _, t := range config.TemplateTable {
		for _, tt := range t.Targets {
			user := tt.User
			if a.GOOS == "windows" && tt.UserWindows != "" {
				user = tt.UserWindows
			}
			if tt.Project == folder && user != "" && user != folder {
				folders = append(folders, user)
			}
		}
	}
	var dirs []string
	for _, f := range folders {
		if dir, _, err := config.TargetDir(home, f, a.AppData); err == nil {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// sameDir reports whether two folders are the same: the same path, or the same folder on disk, however it is reached
// (through a folder link, or in another case where the file system ignores it).
func sameDir(a, b string) bool {
	if fsutil.SamePath(a, b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// duplicates returns, for each of links (links of the managed folder, made or to be made, in target folders of
// profiles), the links of the user managed folder (see userLinks) with the same name in a counterpart folder.
func (a *App) duplicates(links []string, profiles []*profileState) []duplicate {
	if len(links) == 0 {
		return nil
	}
	user := a.userLinks()
	if len(user) == 0 {
		return nil
	}
	var dups []duplicate
	for _, link := range links {
		folder := ""
		for _, s := range profiles {
			for _, t := range s.targets {
				if fsutil.SamePath(t.Dir, filepath.Dir(link)) {
					folder = t.Folder
				}
			}
		}
		if folder == "" {
			continue
		}
		seen := map[string]bool{}
		for _, dir := range a.counterparts(folder) {
			for userDir, uls := range user {
				if !sameDir(userDir, dir) {
					continue
				}
				for _, ul := range uls {
					if fsutil.SameName(filepath.Base(ul.path), filepath.Base(link)) && !seen[ul.path] {
						seen[ul.path] = true
						dups = append(dups, duplicate{link: link, user: ul})
					}
				}
			}
		}
	}
	return dups
}

// createdLinks returns the links that a plan creates.
func createdLinks(plan playbook.Plan) []string {
	var links []string
	for _, act := range plan.Changes() {
		if act.Kind == playbook.Create {
			links = append(links, act.Link)
		}
	}
	return links
}

// warnDuplicates warns about the links that a plan creates and that duplicate links of the user managed folder.
func (a *App) warnDuplicates(plan playbook.Plan, profiles []*profileState) {
	for _, d := range a.duplicates(createdLinks(plan), profiles) {
		a.warnf("%s; remove the playbook from one of the two managed folders.", a.duplicateText(d))
	}
}
