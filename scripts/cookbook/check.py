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
# Checks that the cookbook's pages still show what aiplam prints: runs each recipe's script
# (scripts/cookbook/<recipe>.sh, the one its page names) with the aiplam given, and fails if a line of the page's
# sessions is not in the script's output, in the same order. A session is a text block whose first line is a command
# ("$ ..."); "[...]" in it marks lines left out. Other blocks (results drawn as trees, comparisons) are not output, and
# are not checked.
#
# It only reads: when it fails, run the recipe's script, and copy its new output into the page by hand.
#
# Usage: python3 scripts/cookbook/check.py <path/to/aiplam> [<recipe>...]     (default: every recipe)

import pathlib
import re
import subprocess
import sys

FENCE = re.compile(r"^```text\n(.*?)^```$", re.M | re.S)
GAP = "[...]"


def sessions(page_text):
    """The lines of the page's sessions, in order, with their line numbers in the page."""
    lines = []
    for match in FENCE.finditer(page_text):
        body = match.group(1).splitlines()
        if not body or not body[0].startswith("$ "):
            continue
        first = page_text.count("\n", 0, match.start(1)) + 1
        lines.extend((first + i, line) for i, line in enumerate(body))
    return lines


def check(cookbook, recipe, aiplam):
    """The problems of one recipe's page: none when every line of its sessions is in its script's output, in order."""
    page = cookbook.parent.parent / "docs" / "cookbook" / f"{recipe}.md"
    script = cookbook / f"{recipe}.sh"
    run = subprocess.run([str(script), aiplam], capture_output=True, text=True)
    if run.returncode != 0:
        return [f"{script.name} failed (exit {run.returncode}):\n{run.stderr}"]
    output = run.stdout.splitlines()
    position = 0
    for number, line in sessions(page.read_text(encoding="utf-8")):
        if line == GAP:
            continue
        try:
            position = output.index(line, position) + 1
        except ValueError:
            return [f"docs/cookbook/{recipe}.md:{number}: not in the output of {script.name} (in this order): {line}"]
    return []


def main():
    if len(sys.argv) < 2:
        sys.exit("usage: python3 scripts/cookbook/check.py <path/to/aiplam> [<recipe>...]")
    aiplam = sys.argv[1]
    cookbook = pathlib.Path(__file__).resolve().parent
    recipes = sys.argv[2:] or sorted(p.stem for p in cookbook.glob("*.sh") if p.stem != "lib")
    failed = False
    for recipe in recipes:
        problems = check(cookbook, recipe, aiplam)
        print(f"{recipe}: {'ok' if not problems else 'FAILED'}")
        for problem in problems:
            print(f"  {problem}", file=sys.stderr)
        failed = failed or bool(problems)
    if failed:
        sys.exit("The pages above no longer show what aiplam prints: run their scripts, and update them by hand.")


main()
