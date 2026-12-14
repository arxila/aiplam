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
# Recipe: adopting playbooks instead of copied skills (docs/cookbook/adopting-playbooks.md).
# Usage: scripts/cookbook/adopting-playbooks.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# The company's playbook, and a project with copies of two of its skills, one of them edited since, and one of its own.
A=$HOME/Workspace/acme-ai-playbook
playbook "$A"
skill "$A/skills/acme-security" "Acme's security guidelines"
skill "$A/skills/acme-style" "Acme's code style"
commit "$A" "Acme playbook 1.0.0" v1.0.0
P=$HOME/Workspace/webshop
playbook "$P"
mkdir -p "$P/.claude/skills"
cp -R "$A/skills/acme-security" "$A/skills/acme-style" "$P/.claude/skills/"
printf '\nUse tabs, not spaces.\n' >>"$P/.claude/skills/acme-style/SKILL.md"
skill "$P/.claude/skills/webshop-build" "How the webshop is built"
commit "$P" "Webshop"
cd "$P"

step "The copies"
run 'ls .claude/skills'

step "aiplam refuses to replace them"
run 'aiplam init . --agent claude'
run 'aiplam add acme ../acme-ai-playbook --yes'

step "Keep what differs, remove the copies"
run 'diff .claude/skills/acme-style/SKILL.md ../acme-ai-playbook/skills/acme-style/SKILL.md'
run 'git rm -rq .claude/skills/acme-security .claude/skills/acme-style'
printf '/.claude/skills/acme-*\n' >.gitignore
ask 'aiplam add acme ../acme-ai-playbook'
run 'git status --short'

step "Undo"
run 'aiplam remove acme --yes'
run 'git restore --staged --worktree .claude/skills'
run 'ls .claude/skills'
