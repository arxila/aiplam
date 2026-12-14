#!/bin/sh
# =========================================================================
#
#   Copyright (c) 2026 Arxila OSS (https://arxila.io)
#
#   Licensed under the Apache License, Version 2.0 (the "License");
#   you may not use this file except in compliance with the License.
#   You may obtain a copy of the License at
#
#       http://www.apache.org/licenses/LICENSE-2.0
#
#   Unless required by applicable law or agreed to in writing, software
#   distributed under the License is distributed on an "AS IS" BASIS,
#   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
#   implied. See the License for the specific language governing
#   permissions and limitations under the License.
#
# =========================================================================
#
# Trying aiplam with the example playbooks of its repository: the first block of README.md and docs/quick-start.md
# (and of the website's home page).
# Usage: scripts/cookbook/quick-start.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# aiplam's repository on GitHub, as a clone of its default branch gets it: the example playbooks of this checkout, on
# the branch of its version line (vX.Y/main, from sourceVersion), which is the default branch once X.Y is released.
repository=$(cd "$cookbook/../.." && pwd)
line=$(sed -n 's/^const sourceVersion = "\([0-9]*\.[0-9]*\)\..*/\1/p' "$repository/internal/app/app.go")
[ -n "$line" ] || { echo "cannot read sourceVersion from internal/app/app.go" >&2; exit 1; }
G=$sandbox/github/aiplam
mkdir -p "$G/testdata"
cp -R "$repository/testdata/playbooks" "$G/testdata/"
quiet "git -C '$G' init -q -b 'v$line/main' --template="
commit "$G" "aiplam"

step "Try it"
run_as 'git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam' \
  "git clone --depth 1 --template= 'file://$G' ~/aiplam-try/aiplam"
run 'mkdir ~/aiplam-try/project'
cd "$HOME/aiplam-try/project"
run 'aiplam init . --agent claude'
ask 'aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook'
run 'aiplam list'
run 'aiplam status'
ask 'aiplam remove aiplam-lettuce'
