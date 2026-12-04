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

package config

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// LocalDirName is the name of the folder, in the .aiplam folder, holding what belongs to this copy of the managed
	// folder only: it brings its own .gitignore, so that it is never committed.
	LocalDirName = ".local"
	// EnabledName is the name (without extension) of the file of the enabled profiles, in the local folder.
	EnabledName = "enabled-profiles"
)

// Config says which profiles are enabled.
type Config struct {
	// Enabled are the enabled profiles (possibly none), as they are linked: each as it was when it was enabled, or last
	// changed by a command. Its file may have changed since then (edited by hand, or by a 'git pull').
	Enabled []*Profile
	// Migrate is set when the configuration is that of an earlier version (see legacy.go), to be moved by SaveConfig.
	Migrate bool
	// Dropped are the names of the profiles enabled in the configuration of an earlier version whose files are missing.
	Dropped []string
}

// enabledFile is the content of the file of the enabled profiles.
type enabledFile struct {
	Profiles []*Profile `yaml:"profiles"`
}

// LocalDir returns the path of the local folder of a managed folder.
func LocalDir(managed string) string {
	return filepath.Join(Dir(managed), LocalDirName)
}

// CheckLocalDir returns an error when something that is not a folder is in the place of the local folder, such as a link
// that leads nowhere: the enabled profiles are then not known, unlike when nothing is there.
func CheckLocalDir(managed string) error {
	if _, err := os.Lstat(LocalDir(managed)); err != nil {
		return nil // nothing there, or an error that reading its files gives too
	}
	info, err := os.Stat(LocalDir(managed))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("'%s' is a link that leads nowhere", LocalDir(managed))
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("'%s' is not a folder", LocalDir(managed))
	}
	return nil
}

// EnabledFile returns the path of the file of the enabled profiles of a managed folder.
func EnabledFile(managed string) string {
	return filepath.Join(LocalDir(managed), EnabledName+FileExt)
}

// ConfigFile returns the path of the file LoadConfig reads: that of the enabled profiles, or that of an earlier
// version.
func ConfigFile(managed string) string {
	if CheckLocalDir(managed) != nil {
		return EnabledFile(managed)
	}
	if _, err := os.Lstat(EnabledFile(managed)); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat(LegacyFile(managed)); err == nil {
			return LegacyFile(managed)
		}
	}
	return EnabledFile(managed)
}

// LoadConfig reads and parses the enabled profiles. None is enabled when there are profiles, but no file of enabled
// profiles (as in a new clone of a project that shares its profiles). It returns ErrNotInitialized when there is no
// configuration at all. Use Validate for semantic checks.
func LoadConfig(managed string, user bool) (*Config, error) {
	if err := CheckLocalDir(managed); err != nil {
		return nil, err
	}
	data, err := readFile(EnabledFile(managed))
	if errors.Is(err, os.ErrNotExist) {
		if conf, err := loadLegacy(managed, user); conf != nil || err != nil {
			return conf, err
		}
		profiles, err := Profiles(managed)
		if err != nil {
			return nil, err
		}
		if len(profiles) == 0 {
			return nil, ErrNotInitialized
		}
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var content enabledFile
	if err := parse(data, &content); err != nil && !errors.Is(err, errEmpty) {
		return nil, err
	}
	conf := &Config{}
	for _, s := range content.Profiles {
		if s == nil { // an empty item
			s = &Profile{}
		}
		conf.Enabled = append(conf.Enabled, s)
	}
	return conf, nil
}

// SaveConfig writes the file of the enabled profiles, replacing it atomically, and removes the configuration of an
// earlier version, if any, which it replaces (and which is ignored from then on, even if it cannot be removed).
func SaveConfig(managed string, conf *Config) error {
	if err := makeLocalDir(managed); err != nil {
		return err
	}
	content := enabledFile{Profiles: []*Profile{}}
	for _, s := range conf.Enabled {
		content.Profiles = append(content.Profiles, s.writable())
	}
	err := save(managed, EnabledFile(managed), content,
		"# aiplam (AI Playbook Manager) enabled profiles of this copy of the managed folder: never share this file.\n"+
			"# profiles: the profiles whose playbooks are linked, each as it was when it was enabled. Do not edit them\n"+
			"#   here: edit their own files, and then run 'aiplam profile enable <profile>'.\n")
	if err != nil {
		return err
	}
	removeLegacy(managed)
	return nil
}

// makeLocalDir creates the local folder, and the .gitignore in it that keeps all of it out of git, if they are missing.
func makeLocalDir(managed string) error {
	dir := LocalDir(managed)
	if err := CheckLocalDir(managed); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Only when nothing is there: never through a link, which could lead outside the managed folder.
	f, err := os.OpenFile(filepath.Join(dir, ".gitignore"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return err
	}
	_, err = f.WriteString("# aiplam's files of this copy of the managed folder, never to be committed.\n*\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Validate checks the enabled profiles and returns every problem found (user is set for the user managed folder).
func (c *Config) Validate(managed string, user bool) []error {
	var errs []error
	for i, s := range c.Enabled {
		if !ValidProfileName(s.Name) {
			errs = append(errs, fmt.Errorf("enabled profile '%s' is not a valid profile name", s.Name))
			continue
		}
		for _, o := range c.Enabled[:i] {
			if strings.EqualFold(s.Name, o.Name) {
				errs = append(errs, fmt.Errorf("profile '%s' is enabled more than once", s.Name))
			}
		}
		for _, err := range s.Validate(managed, s.Name, user) {
			errs = append(errs, fmt.Errorf("profile '%s': %w", s.Name, err))
		}
	}
	return errs
}

// Profile returns the enabled profile named profile, as it is linked, or nil when it is not enabled.
func (c *Config) Profile(managed, profile string) *Profile {
	for _, s := range c.Enabled {
		if SameProfile(managed, s.Name, profile) {
			return s
		}
	}
	return nil
}

// IsEnabled reports whether profile is one of the enabled profiles.
func (c *Config) IsEnabled(managed, profile string) bool {
	return c.Profile(managed, profile) != nil
}

// Names returns the names of the enabled profiles.
func (c *Config) Names() []string {
	var names []string
	for _, s := range c.Enabled {
		names = append(names, s.Name)
	}
	return names
}

// Same reports whether two profiles say the same, however it is written: name, agent, target folders and playbooks, in
// any order.
func (s *Profile) Same(o *Profile) bool {
	if s.Name != o.Name || s.Agent != o.Agent || !s.Targets.Same(o.Targets) || len(s.Playbooks) != len(o.Playbooks) {
		return false
	}
	for _, p := range s.Playbooks {
		found := false
		for _, q := range o.Playbooks {
			found = found || p.same(q, s.Targets.Kinds())
		}
		if !found {
			return false
		}
	}
	return true
}

// same reports whether two playbooks say the same for the kinds of their profile.
func (p Playbook) same(q Playbook, kinds []string) bool {
	if p.Name != q.Name || path.Clean(toSlash(p.Folder)) != path.Clean(toSlash(q.Folder)) {
		return false
	}
	for _, kind := range kinds {
		folder, format := p.Source(kind)
		otherFolder, otherFormat := q.Source(kind)
		if path.Clean(toSlash(folder)) != path.Clean(toSlash(otherFolder)) || format != otherFormat {
			return false
		}
	}
	return true
}
