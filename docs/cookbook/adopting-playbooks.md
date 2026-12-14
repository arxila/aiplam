# Adopting playbooks instead of copied skills

Your company's skills were copied by hand into each repository that uses them: `.claude/skills/acme-security` in
the webshop, again in the back office, and in a few more. Each copy is a little different by now, and nobody knows
which is current. The company has started a playbook with those skills; you want the webshop to use it instead of
its copies, without losing anything.

aiplam never replaces what it did not make: it refuses, says which copies are identical to the playbook's, and
leaves the decision to you. Once the copies are gone, the links take their place.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    before["<b>before</b>: <code>webshop/.claude/skills/</code><br><code>acme-security/</code> <i>(a copy)</i><br><code>acme-style/</code> <i>(a copy, edited)</i><br><code>webshop-build/</code> <i>(the project's own)</i>"]
    before -- "<code>aiplam add</code>: refused<br><i>(it says which copies are identical)</i>" --> decide{"keep what differs,<br>remove the copies"}
    decide -- "<code>aiplam add</code> again" --> after["<b>after</b>: <code>webshop/.claude/skills/</code><br><code>acme-security</code> <i>(a link to the playbook)</i><br><code>acme-style</code> <i>(a link to the playbook)</i><br><code>webshop-build/</code> <i>(untouched)</i>"]
```

## The result

```text
~/Workspace/webshop/.claude/skills/
├── acme-security  ──►  ~/Workspace/acme-ai-playbook/skills/acme-security     was a copy
├── acme-style     ──►  ~/Workspace/acme-ai-playbook/skills/acme-style        was a copy, edited
└── webshop-build/                                                            the project's own: untouched
```

## Steps

The webshop has copies of two of the playbook's skills, committed, and one skill of its own:

```text
$ cd ~/Workspace/webshop
$ ls .claude/skills
acme-security
acme-style
webshop-build
```

**1. Try to add the playbook.** The copies are in the way, so aiplam refuses, and says what each one is:

```text
$ aiplam init . --agent claude
[...]
$ aiplam add acme ../acme-ai-playbook --yes
Managed folder: ~/Workspace/webshop
ERROR: acme-security (skills) of playbook acme (profile 'default'): '~/Workspace/webshop/.claude/skills/acme-security' already exists and is not a link (an identical copy of the artifact: it can be removed)
ERROR: acme-style (skills) of playbook acme (profile 'default'): '~/Workspace/webshop/.claude/skills/acme-style' already exists and is not a link (it differs from the artifact)
ERROR: playbook 'acme' was not added: remove or rename what is in the way (a link to the same artifact that aiplam did not make for this playbook is in the way too: every link belongs to a single playbook of a single profile); then try again.
```

Nothing was changed: a refused `add` makes no link at all, and registers nothing.

**2. Keep what differs.** `acme-security` is identical, and can go. `acme-style` was edited in the webshop:

```text
$ diff .claude/skills/acme-style/SKILL.md ../acme-ai-playbook/skills/acme-style/SKILL.md
11,12d10
< 
< Use tabs, not spaces.
```

That line is worth keeping: propose it to the playbook, so that every project gets it, or keep it in a skill of the
webshop's own (`webshop-style`).

**3. Remove the copies, and add again.** With the copies removed (and `/.claude/skills/acme-*` in `.gitignore`, as
the links must not be committed):

```text
$ git rm -rq .claude/skills/acme-security .claude/skills/acme-style
$ aiplam add acme ../acme-ai-playbook
Managed folder: ~/Workspace/webshop
Adding playbook acme (v1.0.0) from ~/Workspace/acme-ai-playbook to profile(s) 'default'
[...]
  + ~/Workspace/webshop/.claude/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/Workspace/webshop/.claude/skills/acme-style -> ~/Workspace/acme-ai-playbook/skills/acme-style
Proceed? [y/N] y
Added acme (profile 'default').
$ git status --short
D  .claude/skills/acme-security/SKILL.md
D  .claude/skills/acme-style/SKILL.md
?? .aiplam/
?? .gitignore
```

To git, the copies are deleted, and the configuration is new: commit them together, so that the team moves to the
playbook at once ([Sharing a project's configuration](sharing-configuration.md)).

## Day to day

- The skills change in the playbook, once, for every project that uses it; a new version is a `git checkout` and
  an `aiplam update` ([Updating playbooks](updating-playbooks.md)).
- Fixes found in a project go to the playbook, not to the project.

## Good to know

- **aiplam never removes or overwrites a file it did not make.** Removing a copy is always your act.
- **"Identical" compares contents**, file by file. On Windows, git may change line endings in a copy
  (`core.autocrlf`), so an unchanged copy can show as differing: check with `git diff` before removing it.
- **The project's own skills are untouched.** `webshop-build` is not named `acme-*`, so it is not the playbook's.
- **Moving several repositories?** The same three steps in each; the refusal tells you, in each, which copies were
  edited there.

## Undo

Remove the playbook, and get the copies back from git:

```text
$ aiplam remove acme --yes
Managed folder: ~/Workspace/webshop
Removing playbook acme of profile 'default' (~/Workspace/acme-ai-playbook)
  - ~/Workspace/webshop/.claude/skills/acme-security (playbook removed)
  - ~/Workspace/webshop/.claude/skills/acme-style (playbook removed)
Removed acme (profile 'default').
$ git restore --staged --worktree .claude/skills
$ ls .claude/skills
acme-security
acme-style
webshop-build
```

---

The commands and outputs on this page come from
[`scripts/cookbook/adopting-playbooks.sh`](../../scripts/cookbook/adopting-playbooks.sh), run with aiplam 1.3.0.
