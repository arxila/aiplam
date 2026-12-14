# Quick start

To try aiplam without a playbook of your own, use the example playbooks of this repository, in a new folder that
works as a project (everything stays in `~/aiplam-try`; remove it when done). Clone the repository, and make the new
folder a managed folder, for Claude Code:

```text
$ git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam
Cloning into '~/aiplam-try/aiplam'...
$ mkdir ~/aiplam-try/project
$ cd ~/aiplam-try/project
$ aiplam init . --agent claude
Managed folder: ~/aiplam-try/project
Created profile 'default' (~/aiplam-try/project/.aiplam/default.yaml), with agent claude, enabled
[...]
```

Add an example playbook: its skills, command and rule are linked into `.claude`. `list` shows what is linked, and
`status` anything that needs attention:

```text
$ aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook
Managed folder: ~/aiplam-try/project
[...]
Proceed? [y/N] y
Added aiplam-lettuce (profile 'default').
$ aiplam list
[...]
Profile default (agent claude)
  skills (~/aiplam-try/project/.claude/skills):
    aiplam-lettuce-data-clean   playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-data-report  playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-deploy       playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-notes        playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-review       playbook aiplam-lettuce (branch: v1.3/main)
  commands (~/aiplam-try/project/.claude/commands):
    aiplam-lettuce-ship.md  playbook aiplam-lettuce (branch: v1.3/main)
  rules (~/aiplam-try/project/.claude/rules):
    aiplam-lettuce-style.md  playbook aiplam-lettuce (branch: v1.3/main)
$ aiplam status
[...]
Everything is up to date.
```

Remove it: its links are removed, and the folders left empty:

```text
$ aiplam remove aiplam-lettuce
Managed folder: ~/aiplam-try/project
Removing playbook aiplam-lettuce of profile 'default' (~/aiplam-try/aiplam/testdata/playbooks/aiplam-lettuce-playbook)
  - ~/aiplam-try/project/.claude/skills/aiplam-lettuce-data-clean (playbook removed)
[...]
Proceed? [y/N] y
[...]
  - ~/aiplam-try/project/.claude (empty folder removed)
Removed aiplam-lettuce (profile 'default').
```

[testdata/README.md](../testdata/README.md) describes the other example playbooks, and what each one shows.

With a real playbook, for every session of Claude Code (in the home folder):

```bash
# make ~ a managed folder, with a profile for Claude Code
aiplam init --user --agent claude

# choose the playbook's version
cd ~/Work/acme-ai-playbook
git checkout v1.2.0
# register it as 'acme', and link its acme-* artifacts
aiplam add acme .
# what is linked, and from where
aiplam list

# later: another version...
git checkout v1.3.0
# ...and its new or removed artifacts are linked or unlinked
aiplam update
```

In a project that is a git repository, the links aiplam makes must not be committed: aiplam warns about any that
git does not ignore, with the lines to add to `.gitignore` (see [Sharing a project's
configuration](how-it-works.md#sharing-a-projects-configuration)).

`aiplam add` shows what it finds and the links it would make, and asks before making them:

```text
$ aiplam add acme .
Managed folder: ~ (user managed folder)
Adding playbook acme (v1.2.0) from ~/Work/acme-ai-playbook to profile(s) 'default'
  profile 'default':
    skills: ~/Work/acme-ai-playbook/skills, format 'acme-*': 2 artifact(s)
    subagents: ~/Work/acme-ai-playbook/subagents, format 'acme-*': 1 artifact(s)
    commands: ~/Work/acme-ai-playbook/commands, format 'acme-*': not found
    rules: ~/Work/acme-ai-playbook/rules, format 'acme-*': 1 artifact(s)
  + ~/.claude/skills/acme-deploy -> ~/Work/acme-ai-playbook/skills/acme-deploy
  + ~/.claude/skills/acme-review -> ~/Work/acme-ai-playbook/skills/acme-review
  + ~/.claude/agents/acme-reviewer.md -> ~/Work/acme-ai-playbook/subagents/acme-reviewer.md
  + ~/.claude/rules/acme-style.md -> ~/Work/acme-ai-playbook/rules/acme-style.md
Proceed? [y/N] y
Added acme (profile 'default').
```
