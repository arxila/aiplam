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
# Recipe: a company playbook and a team playbook, side by side (docs/cookbook/company-and-team.md).
# Usage: scripts/cookbook/company-and-team.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# The company's playbook: v1.0.0, then v1.1.0 (acme-style replaced by acme-logging), fetched but not checked out.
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
# The team's playbook.
T=$HOME/Workspace/payments-ai-playbook
playbook "$T"
skill "$T/skills/payments-refunds" "How the payments team handles refunds"
commit "$T" "Payments playbook 1.0.0" v1.0.0

step "Both playbooks, in the home folder"
run 'aiplam init --user --agent claude'
ask 'aiplam add acme ~/Workspace/acme-ai-playbook'
run 'aiplam add payments ~/Workspace/payments-ai-playbook --yes'
run 'aiplam list'

step "The company releases v1.1.0"
run 'git -C ~/Workspace/acme-ai-playbook checkout -q v1.1.0'
run 'aiplam status'
run 'aiplam update acme --yes'
run 'aiplam list'

step "Not in a project as well"
quiet 'git init -q -b main --template= ~/Workspace/webshop'
cd "$HOME/Workspace/webshop"
run 'aiplam init . --agent claude'
run 'aiplam add acme ../acme-ai-playbook --yes'
cd "$HOME"

step "Undo"
run 'aiplam remove acme --yes'
run 'aiplam remove payments --yes'
run 'rm -r ~/.aiplam'
