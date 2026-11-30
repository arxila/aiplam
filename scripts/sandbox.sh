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
# Opens a shell to try aiplam by hand, with HOME set to a new temporary folder, the aiplam built from this repository
# first in the PATH, and copies of the test playbooks in testdata/playbooks under $HOME/playbooks. The real ~/.aiplam
# and target folders, such as ~/.agents or ~/.claude, are never touched: AIPLAM_SANDBOX makes aiplam
# refuse any managed folder outside the sandbox, even when run from a folder outside it (where it would otherwise find
# the real ~/.aiplam walking up) or given one. Two of the playbooks are made git repositories:
#
#   aiplam-lettuce-playbook  tags v1.0.0 (without aiplam-lettuce-data-report) and v1.1.0 (everything),
#                            checked out at v1.1.0 on main
#   aiplam-tomato-playbook   branch main, no tags
#
# Usage: scripts/sandbox.sh [path/to/aiplam]   (make sandbox builds aiplam and runs it)

set -eu

# Nothing from the caller's environment that changes what git does (another repository, templates, settings): not for
# the example repositories, nor in the sandbox's shell (which also gets no system settings, and its own XDG folder for
# global ones, see below).
# Every GIT_* variable, whichever git reads (GIT_DIR, GIT_COMMON_DIR, GIT_TEMPLATE_DIR, GIT_CONFIG_*...).
for variable in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do
  unset "$variable"
done

repo=$(cd "$(dirname "$0")/.." && pwd)
bin=${1:-$repo/aiplam}
[ -x "$bin" ] || { echo "aiplam binary not found at $bin: run 'make build' first" >&2; exit 1; }
bin=$(cd "$(dirname "$bin")" && pwd)/$(basename "$bin")

tmp=${TMPDIR:-/tmp}
sandbox=$(mktemp -d "${tmp%/}/aiplam-sandbox.XXXXXX")
# Removed if setting it up fails; kept once the shell starts, for the session.
trap 'rm -rf "$sandbox"' EXIT
sandbox=$(cd "$sandbox" && pwd -P)
mkdir -p "$sandbox/bin"
ln -s "$bin" "$sandbox/bin/aiplam"
cp -R "$repo/testdata/playbooks" "$sandbox/playbooks"
# Shell start-up files, so that the shell does not run its first-use setup and the prompt shows the sandbox.
echo "PS1='(aiplam-sandbox) %~ %# '" >"$sandbox/.zshrc"
echo "PS1='(aiplam-sandbox) \\w \\$ '" >"$sandbox/.bashrc"

# git for the example repositories, without the user's global and system settings (hooks, ignore rules, templates...)
# nor the system's attributes, which could stop it or leave files out.
# HOME and XDG_CONFIG_HOME are the sandbox's too, where git looks for its default ignore and attributes files.
g() {
  dir=$1
  shift
  HOME=$sandbox XDG_CONFIG_HOME=$sandbox/.config GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ATTR_NOSYSTEM=1 \
    git -C "$dir" -c user.name=aiplam -c user.email=aiplam@example.com -c commit.gpgsign=false -c tag.gpgsign=false \
    "$@" >/dev/null
}

if command -v git >/dev/null 2>&1; then
  lettuce=$sandbox/playbooks/aiplam-lettuce-playbook
  mv "$lettuce/skills/aiplam-lettuce-data-report" "$sandbox/aiplam-lettuce-data-report"
  g "$lettuce" init -q -b main --template=
  g "$lettuce" add -A
  g "$lettuce" commit -q -m "Lettuce playbook 1.0.0"
  g "$lettuce" tag v1.0.0
  mv "$sandbox/aiplam-lettuce-data-report" "$lettuce/skills/aiplam-lettuce-data-report"
  g "$lettuce" add -A
  g "$lettuce" commit -q -m "Lettuce playbook 1.1.0: add aiplam-lettuce-data-report"
  g "$lettuce" tag v1.1.0

  tomato=$sandbox/playbooks/aiplam-tomato-playbook
  g "$tomato" init -q -b main --template=
  g "$tomato" add -A
  g "$tomato" commit -q -m "Tomato playbook"
else
  echo "git not found: the playbooks are plain folders and their versions show as unknown" >&2
fi

# The sandbox's path, quoted for the shell, for the command printed below.
quoted="'$(printf '%s' "$sandbox" | sed "s/'/'\\\\''/g")'"

cat <<MSG

aiplam sandbox: $sandbox
HOME is the sandbox and 'aiplam' is $bin. Playbooks are in ~/playbooks (see testdata/README.md for scenarios).
aiplam refuses managed folders outside the sandbox, so run it from folders inside it.
Type 'exit' to leave; then delete the sandbox with: rm -rf $quoted

MSG

# The shell must be one that can be started, or the sandbox is removed (the cleanup is only given up for the session),
# by its absolute path, which still works once in the sandbox.
shell=$(command -v "${SHELL:-/bin/sh}" 2>/dev/null) || shell=
case $shell in
  /*) ;;
  ?*) shell=$(cd "$(dirname "$shell")" && pwd)/$(basename "$shell") ;;
esac
# Tried first (a script whose interpreter is missing is executable, yet cannot start), already in the sandbox, with its
# environment, and without the files that non-interactive shells run at start (BASH_ENV, ENV): nothing of the caller's
# runs outside the sandbox. Nor ZDOTDIR, so that zsh reads the sandbox's start-up files, not the caller's.
# And the shell keeps its history, and other data, in the sandbox: no HISTFILE of the caller's, and the sandbox's own
# XDG folders. The same for xonsh, which names its own folders, start-up files and history files.
unset BASH_ENV ENV ZDOTDIR HISTFILE XONSHRC XONSHRC_DIR XONSH_CONFIG_DIR XONSH_DATA_DIR XONSH_HISTORY_FILE \
  XONSH_HISTORY_SQLITE_FILE
cd "$sandbox"
export HOME=$sandbox PATH=$sandbox/bin:$PATH AIPLAM_SANDBOX=$sandbox XDG_CONFIG_HOME=$sandbox/.config \
  XDG_DATA_HOME=$sandbox/.local/share XDG_STATE_HOME=$sandbox/.local/state XDG_CACHE_HOME=$sandbox/.cache \
  GIT_CONFIG_NOSYSTEM=1 GIT_ATTR_NOSYSTEM=1
[ -n "$shell" ] && [ -f "$shell" ] && [ -x "$shell" ] && "$shell" -c true </dev/null >/dev/null 2>&1 ||
  { echo "cannot start the shell '${SHELL:-/bin/sh}': set SHELL to one that can be" >&2; exit 1; }
trap - EXIT
exec "$shell"
