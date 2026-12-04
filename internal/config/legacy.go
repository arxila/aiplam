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

// TODO(2.0): remove this file, and what uses it (Config.Migrate and Config.Dropped; in the app package, what loadConfig
// and status do with them and with ProfileError, brokenLegacy and droppedText; and 'aiplam-config' as a name that profiles
// cannot have), once nobody upgrades from 1.0 or 1.1.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LegacyName is the name (without extension) of the configuration file of versions 1.0 and 1.1, which held the names of
// the enabled profiles. It cannot be a profile name.
const LegacyName = "aiplam-config"

// LegacyFile returns the path of the configuration file of versions 1.0 and 1.1.
func LegacyFile(managed string) string {
	return filepath.Join(Dir(managed), LegacyName+FileExt)
}

// ProfileError is the error of an enabled profile whose file cannot be used to move the configuration of versions 1.0 and
// 1.1.
type ProfileError struct {
	Name string
	Err  error
}

func (e *ProfileError) Error() string { return fmt.Sprintf("profile '%s': %v", e.Name, e.Err) }
func (e *ProfileError) Unwrap() error { return e.Err }

// loadLegacy reads the enabled profiles from the configuration file of versions 1.0 and 1.1: each profile is as its
// file says now. Those whose file is missing are left out (see Config.Dropped), as it is not known what is linked for
// them. It fails with a ProfileError when the file of one cannot be read, or is not valid: what is linked for it is known
// once that is fixed. It returns nil when there is no such file.
func loadLegacy(managed string, user bool) (*Config, error) {
	data, err := readFile(LegacyFile(managed))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var content struct {
		Enabled []string `yaml:"enabled"`
	}
	if err := parse(data, &content); err != nil && !errors.Is(err, errEmpty) {
		return nil, err
	}
	conf := &Config{Migrate: true}
	for i, name := range content.Enabled {
		if !ValidProfileName(name) {
			return nil, fmt.Errorf("enabled profile '%s' is not a valid profile name", name)
		}
		for _, other := range content.Enabled[:i] {
			if strings.EqualFold(name, other) {
				return nil, fmt.Errorf("profile '%s' is listed more than once under 'enabled'", name)
			}
		}
		name = ProfileName(managed, name)
		s, err := LoadProfile(managed, name)
		if err == nil {
			if errs := s.Validate(managed, name, user); len(errs) > 0 {
				err = errs[0]
			}
		}
		if errors.Is(err, ErrNoProfile) {
			conf.Dropped = append(conf.Dropped, name)
			continue
		}
		if err != nil {
			return nil, &ProfileError{Name: name, Err: err}
		}
		conf.Enabled = append(conf.Enabled, s)
	}
	return conf, nil
}

// removeLegacy removes the configuration file of versions 1.0 and 1.1, if it is there: the file or, when it is a link,
// the link only.
func removeLegacy(managed string) {
	if info, err := os.Lstat(LegacyFile(managed)); err == nil && !info.IsDir() {
		_ = os.Remove(LegacyFile(managed))
	}
}
