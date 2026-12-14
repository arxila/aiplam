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
# Recipe: focused sessions in a monorepo (docs/cookbook/monorepo.md).
# Usage: scripts/cookbook/monorepo.sh <path/to/aiplam>

. "$(dirname "$0")/lib.sh"

# A monorepo on a git server, each module with skills of its own, named after the module.
quiet 'git init -q --bare -b main --template= ~/git-server/shop.git'
quiet 'git clone -q --template= ~/git-server/shop.git ~/Work/shop'
M=$HOME/Work/shop
skill "$M/billing/.agents/skills/billing-invoices" "How invoices are numbered and stored"
skill "$M/billing-libs/.agents/skills/billing-libs-pay" "How payment amounts and currencies are handled"
skill "$M/search/.agents/skills/search-index" "How the product index is rebuilt"
skill "$M/common-utils/.agents/skills/common-utils-logging" "How every module logs"
printf '# Shop\n' >"$M/README.md"
commit "$M" "Shop"
quiet 'git -C ~/Work/shop push -q origin main'
cd "$M"

step "One profile per area, each module a playbook"
run 'aiplam init . --folder skills:.agents/skills,skills:.claude/skills --profile finance'
run 'aiplam profile add discovery --folder skills:.agents/skills,skills:.claude/skills'
ask 'aiplam add billing billing --profile finance --folder skills:.agents/skills'
run 'aiplam add billing-libs billing-libs --profile finance --folder skills:.agents/skills --yes'
run 'aiplam add search search --profile discovery --folder skills:.agents/skills --yes'
run 'aiplam add common-utils common-utils --profile finance,discovery --folder skills:.agents/skills --yes'

step "Keep the links out of git, share the profiles"
run 'aiplam status'
printf '%s\n' '/.agents/skills/billing-*' '/.claude/skills/billing-*' '/.agents/skills/billing-libs-*' \
  '/.claude/skills/billing-libs-*' '/.agents/skills/search-*' '/.claude/skills/search-*' \
  '/.agents/skills/common-utils-*' '/.claude/skills/common-utils-*' >.gitignore
run 'cat .gitignore'
run 'git status --short'
commit "$M" "Share the aiplam profiles"
quiet 'git push -q origin main'

step "Work on one area"
run 'aiplam profile switch discovery --yes'
run 'aiplam profile switch finance --yes'

step "Keep the links current after every pull"
mkdir -p .git/hooks
printf '#!/bin/sh\naiplam update --all --yes\n' >.git/hooks/post-merge
chmod +x .git/hooks/post-merge
run 'cat .git/hooks/post-merge'
# A colleague adds a skill to the billing module.
quiet 'git clone -q --template= ~/git-server/shop.git ~/colleague-shop'
skill "$HOME/colleague-shop/billing/.agents/skills/billing-refunds" "How refunds are issued and booked"
commit "$HOME/colleague-shop" "Billing: refunds"
quiet 'git -C ~/colleague-shop push -q origin main'
run 'git pull -q'
run 'aiplam list'

step "A colleague's clone"
quiet 'rm -rf ~/colleague-shop'
quiet 'git clone -q --template= ~/git-server/shop.git ~/Work/shop-2'
cd "$HOME/Work/shop-2"
run 'aiplam status'
run 'aiplam profile enable finance --yes'

step "Undo"
run 'aiplam profile disable finance --yes'
run 'rm -r .aiplam'
