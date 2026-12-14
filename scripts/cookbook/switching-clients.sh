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
for p in my vandrel quorvane; do
  playbook "$HOME/Work/$p-ai-playbook"
done
skill "$HOME/Work/my-ai-playbook/skills/my-commit-messages" "Write commit messages the way I like them"
skill "$HOME/Work/vandrel-ai-playbook/skills/vandrel-deploy" "How Vandrel deploys"
skill "$HOME/Work/vandrel-ai-playbook/skills/vandrel-tickets" "How Vandrel writes tickets"
skill "$HOME/Work/quorvane-ai-playbook/skills/quorvane-deploy" "How Quorvane deploys"
for p in my vandrel quorvane; do
  commit "$HOME/Work/$p-ai-playbook" "Playbook 1.0.0" v1.0.0
done

step "One profile for every client, one for each client"
run 'aiplam init --user --agent claude --profile common'
ask 'aiplam add my ~/Work/my-ai-playbook'
run 'aiplam profile add vandrel --agent claude'
run 'aiplam add vandrel ~/Work/vandrel-ai-playbook --profile vandrel --yes'
run 'aiplam profile add quorvane --agent claude'
run 'aiplam add quorvane ~/Work/quorvane-ai-playbook --profile quorvane --yes'
run 'aiplam profile list'

step "Monday: Vandrel"
run 'aiplam profile switch common,vandrel --yes'

step "Tuesday: Quorvane"
run 'aiplam profile switch common,quorvane --yes'
run 'aiplam list'

step "Undo"
run 'aiplam profile disable common,quorvane --yes'
run 'rm -r ~/.aiplam'
