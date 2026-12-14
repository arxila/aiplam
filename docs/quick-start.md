# Quick start

To try aiplam without a playbook of your own, use the example playbooks of this repository, in a new folder that
works as a project (everything stays in `~/aiplam-try`; remove it when done):

```bash
# aiplam's repository, for its example playbooks, and a project folder
git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam
mkdir ~/aiplam-try/project
cd ~/aiplam-try/project

# make this folder a managed folder, for Claude Code
aiplam init . --agent claude

# add an example playbook: its skills, command and rule, linked into .claude
aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook
aiplam list
# anything that needs attention
aiplam status

# remove it: its links are removed, and the empty folders
aiplam remove aiplam-lettuce
```

[testdata/README.md](../testdata/README.md) describes the other example playbooks, and what each one shows.

With a real playbook, for every session of Claude Code (in the home folder):

```bash
# make ~ a managed folder, with a profile for Claude Code
aiplam init --user --agent claude

# choose the playbook's version
cd ~/Workspace/acme-ai-playbook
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
Adding playbook acme (v1.2.0) from ~/Workspace/acme-ai-playbook to profile(s) 'default'
  profile 'default':
    skills: ~/Workspace/acme-ai-playbook/skills, format 'acme-*': 2 artifact(s)
    subagents: ~/Workspace/acme-ai-playbook/subagents, format 'acme-*': 1 artifact(s)
    commands: ~/Workspace/acme-ai-playbook/commands, format 'acme-*': not found
    rules: ~/Workspace/acme-ai-playbook/rules, format 'acme-*': 1 artifact(s)
  + ~/.claude/skills/acme-deploy -> ~/Workspace/acme-ai-playbook/skills/acme-deploy
  + ~/.claude/skills/acme-review -> ~/Workspace/acme-ai-playbook/skills/acme-review
  + ~/.claude/agents/acme-reviewer.md -> ~/Workspace/acme-ai-playbook/subagents/acme-reviewer.md
  + ~/.claude/rules/acme-style.md -> ~/Workspace/acme-ai-playbook/rules/acme-style.md
Proceed? [y/N] y
Added acme (profile 'default').
```
