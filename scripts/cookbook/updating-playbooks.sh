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
# Recipe: updating playbooks, and going back (docs/cookbook/updating-playbooks.md).
# Usage: scripts/cookbook/updating-playbooks.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# The company's playbook at v1.0.0, registered in the home folder; v1.1.0 adds acme-logging and drops acme-style.
A=$HOME/Workspace/acme-ai-playbook
playbook "$A"
skill "$A/skills/acme-security" "Acme's security guidelines" 1.0
skill "$A/skills/acme-style" "Acme's code style" 1.0
commit "$A" "Acme playbook 1.0.0" v1.0.0
rm -r "$A/skills/acme-style"
skill "$A/skills/acme-security" "Acme's security guidelines" 1.1
skill "$A/skills/acme-logging" "Acme's logging rules" 1.0
commit "$A" "Acme playbook 1.1.0" v1.1.0
git -C "$A" checkout -q v1.0.0
quiet 'aiplam init --user --agent claude'
quiet 'aiplam add acme ~/Workspace/acme-ai-playbook --yes'

step "Where things are"
run 'aiplam list'
run 'git -C ~/Workspace/acme-ai-playbook tag'

step "Try v1.1.0"
cd "$A"
run 'git checkout -q v1.1.0'
run 'aiplam status'
ask 'aiplam update'

step "Go back to v1.0.0"
run 'git checkout -q v1.0.0'
run 'aiplam status'
run 'aiplam update --yes'
run 'aiplam list'
