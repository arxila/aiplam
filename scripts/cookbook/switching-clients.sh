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
# Recipe: switching between clients (docs/cookbook/switching-clients.md).
# Usage: scripts/cookbook/switching-clients.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# A consultant's playbooks: one of their own, used for every client, and one per client.
for p in my initech globex; do
  playbook "$HOME/Workspace/$p-ai-playbook"
done
skill "$HOME/Workspace/my-ai-playbook/skills/my-commit" "Write commit messages the way I like them"
skill "$HOME/Workspace/initech-ai-playbook/skills/initech-deploy" "How Initech deploys"
skill "$HOME/Workspace/initech-ai-playbook/skills/initech-tickets" "How Initech writes tickets"
skill "$HOME/Workspace/globex-ai-playbook/skills/globex-deploy" "How Globex deploys"
for p in my initech globex; do
  commit "$HOME/Workspace/$p-ai-playbook" "Playbook 1.0.0" v1.0.0
done

step "One profile for every client, one for each client"
run 'aiplam init --user --agent claude --profile common'
ask 'aiplam add my ~/Workspace/my-ai-playbook'
run 'aiplam profile add initech --agent claude'
run 'aiplam add initech ~/Workspace/initech-ai-playbook --profile initech --yes'
run 'aiplam profile add globex --agent claude'
run 'aiplam add globex ~/Workspace/globex-ai-playbook --profile globex --yes'
run 'aiplam profile list'

step "Monday: Initech"
run 'aiplam profile switch common,initech --yes'

step "Tuesday: Globex"
run 'aiplam profile switch common,globex --yes'
run 'aiplam list'

step "Undo"
run 'aiplam profile disable common,globex --yes'
run 'rm -r ~/.aiplam'
