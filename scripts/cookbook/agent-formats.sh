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
# Recipe: one playbook for agents with different formats (docs/cookbook/agent-formats.md).
# Usage: scripts/cookbook/agent-formats.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# The company's playbook: skills, and a reviewer subagent in each agent's format, one subfolder per agent.
A=$HOME/Workspace/acme-ai-playbook
playbook "$A"
skill "$A/skills/acme-security" "Acme's security guidelines"
mkdir -p "$A/subagents/claude" "$A/subagents/copilot" "$A/subagents/codex"
printf -- '---\nname: acme-reviewer\ndescription: Reviews a change against Acme'"'"'s guidelines\n---\n\nReview it.\n' \
  | tee "$A/subagents/claude/acme-reviewer.md" >"$A/subagents/copilot/acme-reviewer.agent.md"
printf 'name = "acme-reviewer"\ndescription = "Reviews a change against Acme'"'"'s guidelines"\n' \
  >"$A/subagents/codex/acme-reviewer.toml"
commit "$A" "Acme playbook 1.0.0" v1.0.0
playbook "$HOME/Workspace/webshop"
cd "$HOME/Workspace/webshop"

step "The playbook"
run 'find ../acme-ai-playbook -type f -not -path "*/.git/*" | sort'

step "One kind per agent format"
run 'aiplam init . --folder skills:.agents/skills,skills:.claude/skills,skills:.github/skills \
  --folder claude-agents:.claude/agents,copilot-agents:.github/agents,codex-agents:.codex/agents'
ask "aiplam add acme ../acme-ai-playbook --folder 'claude-agents:subagents/claude:acme-*.md' \\
  --folder 'copilot-agents:subagents/copilot:acme-*.agent.md' --folder 'codex-agents:subagents/codex:acme-*.toml'"
run 'aiplam list'

step "Undo"
run 'aiplam remove acme --yes'
run 'rm -r .aiplam'
