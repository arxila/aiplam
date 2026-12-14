# Updating playbooks, and going back

Your company has released v1.1.0 of its playbook: a new logging skill, and the style skill gone. You want to try it
before committing to it, and to go back if it doesn't work out, knowing exactly what changes each time.

With aiplam, a version is a git tag of the playbook. You check it out, aiplam tells you what it changes, and
`aiplam update` brings the links in line. Going back is the same, the other way.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    v100["<b>playbook at <code>v1.0.0</code></b><br><code>~/.claude/skills/acme-security</code><br><code>~/.claude/skills/acme-style</code>"]
    v110["<b>playbook at <code>v1.1.0</code></b><br><code>~/.claude/skills/acme-logging</code> <i>(new)</i><br><code>~/.claude/skills/acme-security</code> <i>(changed)</i>"]
    v100 -- "<code>git checkout v1.1.0</code><br><code>aiplam update</code>" --> v110
    v110 -- "<code>git checkout v1.0.0</code><br><code>aiplam update</code>" --> v100
```

## The result

```text
At v1.0.0:                     At v1.1.0:
~/.claude/skills/              ~/.claude/skills/
├── acme-security              ├── acme-logging     new in v1.1.0
└── acme-style                 └── acme-security    its v1.1.0 version
```

`git checkout` and `aiplam update` take you from one to the other, both ways.

## Steps

The playbook `acme` is registered in the home folder, from its clone at `~/Workspace/acme-ai-playbook`, checked
out at `v1.0.0`; `v1.1.0` is already fetched.

**1. Where things are.**

```text
$ aiplam list
[...]
Profile default (agent claude)
  skills (~/.claude/skills):
    acme-security  playbook acme (v1.0.0), skill version 1.0
    acme-style     playbook acme (v1.0.0), skill version 1.0
$ git -C ~/Workspace/acme-ai-playbook tag
v1.0.0
v1.1.0
```

**2. Try v1.1.0.** In the playbook's folder, check out the tag. The skills that changed are already changed, as
the links lead into the clone; `aiplam status` says what the links themselves need:

```text
$ cd ~/Workspace/acme-ai-playbook
$ git checkout -q v1.1.0
$ aiplam status
Managed folder: ~
  user managed folder (the home folder): yes
  git repository: none
  enabled profiles:
    default: agent claude (~/.aiplam/default.yaml)
WARNING: 'aiplam update acme' would remove ~/.claude/skills/acme-style (broken link: its artifact no longer exists)
WARNING: 'aiplam update acme' would link ~/.claude/skills/acme-logging -> ~/Workspace/acme-ai-playbook/skills/acme-logging

2 item(s) need attention; see the warnings above.
```

A broken link is reported, never ignored. `aiplam update`, in the playbook's folder, needs no name: it updates the
playbook registered from there. It shows the changes, and asks first:

```text
$ aiplam update
Managed folder: ~ (user managed folder)
Updating playbook acme of profile 'default' (v1.1.0) from ~/Workspace/acme-ai-playbook
  - ~/.claude/skills/acme-style (broken link: its artifact no longer exists)
  + ~/.claude/skills/acme-logging -> ~/Workspace/acme-ai-playbook/skills/acme-logging
Proceed? [y/N] y
Updated acme (profile 'default').
```

**3. Go back to v1.0.0.** The same two commands, the other way (`--yes` skips the question):

```text
$ git checkout -q v1.0.0
$ aiplam status
[...]
WARNING: 'aiplam update acme' would remove ~/.claude/skills/acme-logging (broken link: its artifact no longer exists)
WARNING: 'aiplam update acme' would link ~/.claude/skills/acme-style -> ~/Workspace/acme-ai-playbook/skills/acme-style

2 item(s) need attention; see the warnings above.
$ aiplam update --yes
Managed folder: ~ (user managed folder)
Updating playbook acme of profile 'default' (v1.0.0) from ~/Workspace/acme-ai-playbook
  - ~/.claude/skills/acme-logging (broken link: its artifact no longer exists)
  + ~/.claude/skills/acme-style -> ~/Workspace/acme-ai-playbook/skills/acme-style
Updated acme (profile 'default').
$ aiplam list
[...]
Profile default (agent claude)
  skills (~/.claude/skills):
    acme-security  playbook acme (v1.0.0), skill version 1.0
    acme-style     playbook acme (v1.0.0), skill version 1.0
```

Everything is as it was before step 2.

## Day to day

- `git fetch --tags` in the playbook, when you want to see new releases; `git checkout <tag>` to move.
- `aiplam status` after any checkout, and `aiplam update` in the playbook's folder.

## Good to know

- **Between the checkout and the update, the skills already changed.** The links lead into the clone, so agents
  read the checked-out version at once; only new and removed artifacts wait for `aiplam update`. Do both together.
- **aiplam never runs git commands that change anything.** No fetch, no pull, no checkout. The version is whatever
  the clone has checked out, shown by `aiplam list`.
- **A branch works too.** A playbook checked out on a branch shows as `branch: main`, and `git pull` there is a new
  version, followed by `aiplam update`.
- More on how links follow the checkout: [Keeping links in step](../how-it-works.md#keeping-links-in-step).

## Undo

Going back is step 3: check out the tag you had, and run `aiplam update`.

---

The commands and outputs on this page come from
[`scripts/cookbook/updating-playbooks.sh`](../../scripts/cookbook/updating-playbooks.sh), run with aiplam 1.3.0.
