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
# Recipe: sharing a project's configuration (docs/cookbook/sharing-configuration.md).
# Usage: scripts/cookbook/sharing-configuration.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# A git server with the project and the company's playbook; the developer's clones, side by side.
quiet 'git init -q --bare -b main --template= ~/git-server/webshop.git'
quiet 'git init -q --bare -b main --template= ~/git-server/acme-ai-playbook.git'
quiet 'git clone -q --template= ~/git-server/acme-ai-playbook.git ~/Workspace/acme-ai-playbook'
A=$HOME/Workspace/acme-ai-playbook
skill "$A/skills/acme-security" "Acme's security guidelines"
skill "$A/skills/acme-style" "Acme's code style"
commit "$A" "Acme playbook 1.0.0" v1.0.0
quiet 'git -C ~/Workspace/acme-ai-playbook push -q origin main v1.0.0'
quiet 'git clone -q --template= ~/git-server/webshop.git ~/Workspace/webshop'
P=$HOME/Workspace/webshop
printf '# Webshop\n' >"$P/README.md"
commit "$P" "Webshop"
cd "$P"

step "Configure the project, next to its playbook"
run 'aiplam init . --agent claude'
ask 'aiplam add acme ../acme-ai-playbook'
run 'aiplam status'
printf '/.claude/skills/acme-*\n' >.gitignore
run 'git status --short'
run 'cat .aiplam/default.yaml'
commit "$P" "Configure the aiplam profile"
quiet 'git push -q origin main'

step "A colleague clones the project"
cd "$HOME"
quiet 'mkdir src'
cd "$HOME/src"
run 'git clone -q ~/git-server/webshop.git'
cd "$HOME/src/webshop"
run 'aiplam status'
run 'aiplam profile enable default --yes'

step "The playbook, where the project expects it"
cd "$HOME/src"
run 'git clone -q ~/git-server/acme-ai-playbook.git'
cd "$HOME/src/webshop"
run 'aiplam profile enable default --yes'
run 'aiplam list'

step "The configuration changes"
# The first developer adds the team's playbook to the project.
quiet 'git init -q --bare -b main --template= ~/git-server/payments-ai-playbook.git'
quiet 'git clone -q --template= ~/git-server/payments-ai-playbook.git ~/Workspace/payments-ai-playbook'
skill "$HOME/Workspace/payments-ai-playbook/skills/payments-refunds" "How the payments team handles refunds"
commit "$HOME/Workspace/payments-ai-playbook" "Payments playbook 1.0.0" v1.0.0
quiet 'git -C ~/Workspace/payments-ai-playbook push -q origin main v1.0.0'
quiet 'cd ~/Workspace/webshop && aiplam add payments ../payments-ai-playbook --yes'
printf '/.claude/skills/payments-*\n' >>"$P/.gitignore"
commit "$P" "Add the payments playbook"
quiet 'git -C ~/Workspace/webshop push -q origin main'
cd "$HOME/src"
quiet 'git clone -q ~/git-server/payments-ai-playbook.git'
cd "$HOME/src/webshop"
run 'git pull -q'
run 'aiplam status'
run 'aiplam profile enable default --yes'

step "Undo"
run 'aiplam profile disable default --yes'
