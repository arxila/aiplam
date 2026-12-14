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
# Recipe: using several agents with one playbook (docs/cookbook/using-several-agents.md).
# Usage: scripts/cookbook/using-several-agents.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# The developer's own playbook, a git clone at v1.0.0: two skills and a rule, no AGENTS.md (playbooks ship none).
P=$HOME/Work/my-playbook
playbook "$P"
skill "$P/skills/my-commit-messages" "Write commit messages the way I like them"
skill "$P/skills/my-code-review" "Review a change before I push it"
mkdir -p "$P/rules"
printf '# My style\n\nShort functions, no abbreviations in names.\n' >"$P/rules/my-code-style.md"
commit "$P" "My playbook" v1.0.0

step "Make the home folder a managed folder, for both agents"
run 'aiplam init --user --folder skills:.claude/skills,skills:.agents/skills,rules:.claude/rules'

step "Register the playbook"
ask 'aiplam add my ~/Work/my-playbook'

step "What is linked"
run 'aiplam list'

step "Edit a skill once: both agents read the same file"
run 'readlink ~/.claude/skills/my-commit-messages ~/.agents/skills/my-commit-messages'

step "A new skill"
skill "$P/skills/my-tests-first" "Write the tests first"
commit "$P" "Add my-tests-first" v1.1.0
run 'git -C ~/Work/my-playbook log --oneline -1'
run 'aiplam status'
run 'aiplam update my --yes'

step "Undo"
run 'aiplam remove my --yes'
run 'rm -r ~/.aiplam'
