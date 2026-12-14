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
# Shared by the cookbook's scripts (scripts/cookbook/<recipe>.sh, one per page of docs/cookbook/): each builds its
# recipe's playbooks and projects in a new temporary home folder, runs the recipe's commands with the aiplam it is
# given, and prints every step's commands and their real output, as the recipe's page shows them. Nothing outside the
# temporary folder is touched: HOME is that folder, and AIPLAM_SANDBOX makes aiplam refuse any managed folder outside
# it. The folder is deleted at the end.
#
# Usage: scripts/cookbook/<recipe>.sh <path/to/aiplam>     (the released executable that the pages show)
#
# In a recipe script:
#   step <title>         starts a step: the page's block for it follows, whose first command comes after a 'cd' line
#                        when not in ~
#   run '<command>'      shows the command ($ ...) and its output, the home folder written as ~, after a 'cd' line
#                        when the current folder changed, and '(exit N)' when it fails. The command is a shell string,
#                        shown as written (quotes included)
#   ask '<command>'      the same, in a terminal, answering y when aiplam asks before changing links
#   run_as '<shown>' '<command>'   shows one command and runs another, which must print what the shown one would:
#                        for a command that needs the network (a clone from GitHub), run from a local copy
#   quiet '<command>'    a command of the setup, not shown (the script stops if it fails)
#   playbook <folder>    a new git repository, on branch main
#   skill <folder> <description> [<version>]   a skill: the folder, with a SKILL.md
#   commit <repository> <message> [<tag>]      commits everything in the repository, and tags the commit

set -eu

# Nothing from the caller's environment that changes what git does (as in scripts/sandbox.sh).
for variable in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do
  unset "$variable"
done

[ $# -eq 1 ] || { echo "usage: $0 <path/to/aiplam>" >&2; exit 2; }
case $1 in
  */*) bin=$(cd "$(dirname "$1")" && pwd)/$(basename "$1") ;;
  *) bin=$(command -v "$1") || { echo "$1 not found" >&2; exit 1; } ;;
esac
[ -f "$bin" ] && [ -x "$bin" ] || { echo "not an executable: $bin" >&2; exit 1; }
cookbook=$(cd "$(dirname "$0")" && pwd)
command -v git >/dev/null || { echo "git is needed" >&2; exit 1; }
command -v python3 >/dev/null || { echo "python3 is needed (to answer aiplam's questions in a terminal)" >&2; exit 1; }

sandbox=$(mktemp -d "${TMPDIR:-/tmp}/aiplam-cookbook.XXXXXX")
trap 'rm -rf "$sandbox"' EXIT
sandbox=$(cd "$sandbox" && pwd -P)
# The home folder, and next to it (outside it, so that no step shows them) aiplam's link and the output of each step.
mkdir -p "$sandbox/home/Work" "$sandbox/bin"
ln -s "$bin" "$sandbox/bin/aiplam"
# Fixed dates for git, so that commit hashes, and the pages, are the same on every run; and the C locale, so that
# sort and ls list files in the same order on every system.
export HOME="$sandbox/home" AIPLAM_SANDBOX="$sandbox/home" PATH="$sandbox/bin:$PATH" NO_COLOR=1 LC_ALL=C \
  XDG_CONFIG_HOME="$sandbox/home/.config" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ATTR_NOSYSTEM=1 \
  GIT_AUTHOR_NAME=Developer GIT_AUTHOR_EMAIL=developer@example.com GIT_AUTHOR_DATE=2026-12-01T10:00:00Z \
  GIT_COMMITTER_NAME=Developer GIT_COMMITTER_EMAIL=developer@example.com GIT_COMMITTER_DATE=2026-12-01T10:00:00Z
unset BASH_ENV ENV
out=$sandbox/output
cd "$HOME"
printf '<!-- %s, with %s -->\n' "$(basename "$0")" "$(aiplam --version)"

shown=$HOME
show_cd() {
  if [ "$PWD" != "$shown" ]; then
    printf '$ cd %s\n' "$(printf '%s' "$PWD" | sed "s#^$HOME#~#")"
    shown=$PWD
  fi
}
show() {
  sed "s#$HOME#~#g" "$out"
  [ "$1" -eq 0 ] || printf '(exit %s)\n' "$1"
}

step() { printf '\n## %s\n\n' "$*"; shown=$HOME; }
run() {
  show_cd
  printf '$ %s\n' "$1"
  status=0
  sh -c "$1" >"$out" 2>&1 </dev/null || status=$?
  show $status
}
ask() {
  show_cd
  printf '$ %s\n' "$1"
  status=0
  python3 -I "$cookbook/answer.py" sh -c "$1" >"$out" 2>&1 </dev/null || status=$?
  show $status
}
run_as() {
  show_cd
  printf '$ %s\n' "$1"
  status=0
  sh -c "$2" >"$out" 2>&1 </dev/null || status=$?
  show $status
}
quiet() { sh -c "$1" >"$out" 2>&1 </dev/null || { cat "$out" >&2; echo "setup failed: $1" >&2; exit 1; }; }

playbook() { mkdir -p "$1" && git -C "$1" init -q -b main --template= ; }
skill() {
  mkdir -p "$1"
  printf -- '---\nname: %s\ndescription: %s\nmetadata:\n  version: "%s"\n---\n\n# %s\n\n%s.\n' \
    "$(basename "$1")" "$2" "${3:-1.0}" "$(basename "$1")" "$2" >"$1/SKILL.md"
}
commit() {
  git -C "$1" add -A
  git -C "$1" -c commit.gpgsign=false commit -q -m "$2"
  [ -z "${3:-}" ] || git -C "$1" -c tag.gpgsign=false tag "$3"
}
