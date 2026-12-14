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
quiet 'git clone -q --template= ~/git-server/shop.git ~/Workspace/shop'
M=$HOME/Workspace/shop
skill "$M/billing/.agents/skills/billing-invoices" "How invoices are numbered and stored"
skill "$M/checkout/.agents/skills/checkout-cart" "How the cart keeps prices and stock"
skill "$M/search/.agents/skills/search-index" "How the product index is rebuilt"
printf '# Shop\n' >"$M/README.md"
commit "$M" "Shop"
quiet 'git -C ~/Workspace/shop push -q origin main'
cd "$M"

step "One profile per area, each module a playbook"
run 'aiplam init . --folder skills:.agents/skills,skills:.claude/skills --profile checkout,discovery'
ask 'aiplam add billing billing --profile checkout --folder skills:.agents/skills'
run 'aiplam add checkout checkout --profile checkout --folder skills:.agents/skills --yes'
run 'aiplam add search search --profile discovery --folder skills:.agents/skills --yes'

step "Keep the links out of git, share the profiles"
run 'aiplam status'
printf '%s\n' '/.agents/skills/billing-*' '/.claude/skills/billing-*' '/.agents/skills/checkout-*' \
  '/.claude/skills/checkout-*' '/.agents/skills/search-*' '/.claude/skills/search-*' >.gitignore
run 'cat .gitignore'
run 'git status --short'
commit "$M" "Share the aiplam profiles"
quiet 'git push -q origin main'

step "Work on one area"
run 'aiplam profile switch checkout --yes'
run 'aiplam profile switch discovery --yes'

step "Keep the links current after every pull"
mkdir -p .git/hooks
printf '#!/bin/sh\naiplam update --all --yes\n' >.git/hooks/post-merge
chmod +x .git/hooks/post-merge
run 'cat .git/hooks/post-merge'
# A colleague adds a skill to the search module.
quiet 'git clone -q --template= ~/git-server/shop.git ~/colleague-shop'
skill "$HOME/colleague-shop/search/.agents/skills/search-ranking" "How search results are ranked"
commit "$HOME/colleague-shop" "Search: ranking"
quiet 'git -C ~/colleague-shop push -q origin main'
run 'git pull -q'
run 'aiplam list'

step "A colleague's clone"
quiet 'rm -rf ~/colleague-shop'
quiet 'git clone -q --template= ~/git-server/shop.git ~/Workspace/shop-2'
cd "$HOME/Workspace/shop-2"
run 'aiplam status'
run 'aiplam profile enable checkout --yes'

step "Undo"
run 'aiplam profile disable checkout --yes'
run 'rm -r .aiplam'
