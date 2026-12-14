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
# Checks that the documentation still shows what aiplam prints: runs each script of scripts/cookbook/ with the aiplam
# given, and fails if a line of its pages' sessions is not in the script's output, in the same order. A session is a
# text block whose first line is a command ("$ ..."); "[...]" in it marks lines left out. Other blocks (results drawn
# as trees, comparisons) are not output, and are not checked.
#
# A recipe's page (docs/cookbook/<recipe>.md, for <recipe>.sh) is all the script's: every session of it is checked.
# The other pages (OTHER_PAGES) have sessions of their own too: only those starting with one of the script's commands
# are checked, and there must be one.
#
# It only reads: when it fails, run the script, and copy its new output into the page by hand.
#
# Usage: python3 scripts/cookbook/check.py <path/to/aiplam> [<script>...]     (default: every script, by name)

import pathlib
import re
import subprocess
import sys

FENCE = re.compile(r"^```text\n(.*?)^```$", re.M | re.S)
GAP = "[...]"
# The pages of the scripts that are not recipes.
OTHER_PAGES = {"quick-start": ["README.md", "docs/quick-start.md"]}


def sessions(page_text, commands=None):
    """The lines of the page's sessions, in order, with their line numbers in the page: of every session, or of those
    whose first line is one of the given commands."""
    lines = []
    for match in FENCE.finditer(page_text):
        body = match.group(1).splitlines()
        if not body or not body[0].startswith("$ ") or (commands is not None and body[0] not in commands):
            continue
        first = page_text.count("\n", 0, match.start(1)) + 1
        lines.extend((first + i, line) for i, line in enumerate(body))
    return lines


def check(cookbook, name, aiplam):
    """The problems of one script's pages: none when every line of their sessions is in its output, in order."""
    root = cookbook.parent.parent
    script = cookbook / f"{name}.sh"
    run = subprocess.run([str(script), aiplam], capture_output=True, text=True)
    if run.returncode != 0:
        return [f"{script.name} failed (exit {run.returncode}):\n{run.stderr}"]
    output = run.stdout.splitlines()
    commands = {line for line in output if line.startswith("$ ")}
    pages = OTHER_PAGES.get(name) or [f"docs/cookbook/{name}.md"]
    only = commands if name in OTHER_PAGES else None
    problems = []
    for page in pages:
        lines = sessions((root / page).read_text(encoding="utf-8"), only)
        if not lines:
            problems.append(f"{page}: no session starts with a command of {script.name}")
        position = 0
        for number, line in lines:
            if line == GAP:
                continue
            try:
                position = output.index(line, position) + 1
            except ValueError:
                problems.append(f"{page}:{number}: not in the output of {script.name} (in this order): {line}")
                break
    return problems


def main():
    if len(sys.argv) < 2:
        sys.exit("usage: python3 scripts/cookbook/check.py <path/to/aiplam> [<script>...]")
    aiplam = sys.argv[1]
    cookbook = pathlib.Path(__file__).resolve().parent
    names = sys.argv[2:] or sorted(p.stem for p in cookbook.glob("*.sh") if p.stem != "lib")
    failed = False
    for name in names:
        problems = check(cookbook, name, aiplam)
        print(f"{name}: {'ok' if not problems else 'FAILED'}")
        for problem in problems:
            print(f"  {problem}", file=sys.stderr)
        failed = failed or bool(problems)
    if failed:
        sys.exit("The pages above no longer show what aiplam prints: run their scripts, and update them by hand.")


main()
