# Using several agents with one playbook

You use Claude Code and Codex, and you have skills of your own: how you like commit messages written, how you
review a change before pushing it. Today they are copied into `~/.claude/skills` and `~/.agents/skills`, and the
copies drift apart: you fix one, and forget the other.

With aiplam, your skills live once, in a git repository of your own (your **playbook**), and both agents read them
through links. You edit a skill in one place, and add new ones with one command.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    claude(["Claude Code"]) -- reads --> cs["<code>~/.claude/skills/my-*</code><br><code>~/.claude/rules/my-style.md</code>"]
    codex(["Codex"]) -- reads --> as["<code>~/.agents/skills/my-*</code>"]
    cs -- links --> playbook["<b>your playbook</b><br><code>~/Workspace/my-playbook</code><br><i>(each skill once)</i>"]
    as -- links --> playbook
```

## The result

```text
~/
├── Workspace/my-playbook/              your playbook: a git repository
│   ├── skills/
│   │   ├── my-commit/SKILL.md
│   │   └── my-review/SKILL.md
│   └── rules/my-style.md
├── .claude/
│   ├── skills/
│   │   ├── my-commit  ──►  ~/Workspace/my-playbook/skills/my-commit
│   │   └── my-review  ──►  ~/Workspace/my-playbook/skills/my-review
│   └── rules/
│       └── my-style.md  ──►  ~/Workspace/my-playbook/rules/my-style.md
└── .agents/skills/                     where Codex reads skills
    ├── my-commit  ──►  ~/Workspace/my-playbook/skills/my-commit
    └── my-review  ──►  ~/Workspace/my-playbook/skills/my-review
```

Every artifact of the playbook is named `my-*`, after the playbook: that is how aiplam tells your artifacts from
anything else in those folders, which it leaves alone.

## Steps

The playbook is a clone at `~/Workspace/my-playbook`, with two skills and a rule (Claude Code's rules are
instructions it always loads).

**1. Make the home folder a managed folder, for both agents.** Links in the home folder reach every session,
whatever the project. One profile with two target folders for skills, one per agent, and Claude Code's rules folder:

```text
$ aiplam init --user --folder skills:.claude/skills,skills:.agents/skills,rules:.claude/rules
Managed folder: ~ (user managed folder)
Created profile 'default' (~/.aiplam/default.yaml), with agent custom, enabled
Target folders (where the artifacts of each kind are linked, relative to the managed folder):
  skills: .claude/skills, .agents/skills
  rules: .claude/rules
Next: register a playbook with 'aiplam add <name> <playbookfolder> --user'.
```

Nothing is linked yet: `~/.aiplam` holds the configuration, and that is all.

**2. Register the playbook.** aiplam shows what it found and the links it would make, and asks first:

```text
$ aiplam add my ~/Workspace/my-playbook
Managed folder: ~ (user managed folder)
Adding playbook my (v1.0.0) from ~/Workspace/my-playbook to profile(s) 'default'
  profile 'default':
    skills: ~/Workspace/my-playbook/skills, format 'my-*': 2 artifact(s)
    rules: ~/Workspace/my-playbook/rules, format 'my-*': 1 artifact(s)
  + ~/.claude/skills/my-commit -> ~/Workspace/my-playbook/skills/my-commit
  + ~/.claude/skills/my-review -> ~/Workspace/my-playbook/skills/my-review
  + ~/.agents/skills/my-commit -> ~/Workspace/my-playbook/skills/my-commit
  + ~/.agents/skills/my-review -> ~/Workspace/my-playbook/skills/my-review
  + ~/.claude/rules/my-style.md -> ~/Workspace/my-playbook/rules/my-style.md
Proceed? [y/N] y
Added my (profile 'default').
```

One registration, and each skill is linked twice: once for each agent. `v1.0.0` is the playbook's checked-out tag.

**3. Check what is linked.**

```text
$ aiplam list
Managed folder: ~
  user managed folder (the home folder): yes
  git repository: none
  enabled profiles:
    default: agent custom (~/.aiplam/default.yaml)

Profile default (agent custom)
  skills (~/.claude/skills):
    my-commit  playbook my (v1.0.0), skill version 1.0
    my-review  playbook my (v1.0.0), skill version 1.0
  skills (~/.agents/skills):
    my-commit  playbook my (v1.0.0), skill version 1.0
    my-review  playbook my (v1.0.0), skill version 1.0
  rules (~/.claude/rules):
    my-style.md  playbook my (v1.0.0)
```

**4. Edit a skill once.** Both links lead to the same folder, so an edit in the playbook reaches both agents at
once, with nothing to run:

```text
$ readlink ~/.claude/skills/my-commit ~/.agents/skills/my-commit
../../Workspace/my-playbook/skills/my-commit
../../Workspace/my-playbook/skills/my-commit
```

**5. Add a skill.** A new skill is a new folder, and needs new links. After committing `skills/my-test` (and
tagging it `v1.1.0`), `aiplam status` says what is missing (and exits with 1, as something needs attention):

```text
$ aiplam status
Managed folder: ~
  user managed folder (the home folder): yes
  git repository: none
  enabled profiles:
    default: agent custom (~/.aiplam/default.yaml)
WARNING: 'aiplam update my' would link ~/.claude/skills/my-test -> ~/Workspace/my-playbook/skills/my-test
WARNING: 'aiplam update my' would link ~/.agents/skills/my-test -> ~/Workspace/my-playbook/skills/my-test

2 item(s) need attention; see the warnings above.
```

and `aiplam update my` makes the links (`--yes` skips the question, which you saw in step 2):

```text
$ aiplam update my --yes
Managed folder: ~ (user managed folder)
Updating playbook my of profile 'default' (v1.1.0) from ~/Workspace/my-playbook
  + ~/.claude/skills/my-test -> ~/Workspace/my-playbook/skills/my-test
  + ~/.agents/skills/my-test -> ~/Workspace/my-playbook/skills/my-test
Updated my (profile 'default').
```

Removing a skill works the same way: `aiplam update` removes the links left broken.

## Day to day

- Edit skills in `~/Workspace/my-playbook`, and commit them there: nothing to run.
- After adding or removing a skill, or checking out another version: `aiplam update` in the playbook's folder (or
  `aiplam update my --user` from any folder). `aiplam status` tells you when it is needed.

## Good to know

- **Projects keep their own skills.** A project's `.claude/skills` or `.agents/skills` is not touched, and agents
  read it together with yours. A project cannot link what your home folder already links, as agents would read it
  twice ([One owner per link](../how-it-works.md#one-owner-per-link)).
- **No `AGENTS.md` or `CLAUDE.md` in the playbook.** Those files have fixed names, so they cannot be combined from
  several playbooks: keep yours where it is, and put guidelines you want linked in rules, as `my-style.md` here
  ([Guidelines](../agents-in-detail.md#guidelines-agentsmd-claudemd-and-the-like)). Codex has no rules folder, so
  `my-style.md` reaches Claude Code only.
- **Subagents** are files in a different format for each agent (`.md` for Claude Code, `.toml` for Codex): they need
  a kind for each format ([One playbook for agents with different formats](agent-formats.md)).
- **The other way to do it:** a profile for each agent, from aiplam's templates: `aiplam init --user --agent claude
  --profile claude`, then `aiplam profile add codex --agent codex` and `aiplam profile enable codex`. Registering
  the playbook then needs `--profile claude,codex`, which is why this recipe uses a single profile.

## Undo

```text
$ aiplam remove my --yes
Managed folder: ~ (user managed folder)
Removing playbook my of profile 'default' (~/Workspace/my-playbook)
  - ~/.claude/skills/my-commit (playbook removed)
[...]
  - ~/.claude/rules/my-style.md (playbook removed)
  - ~/.claude/skills (empty folder removed)
[...]
Removed my (profile 'default').
$ rm -r ~/.aiplam
```

Every link is removed, and the folders left empty by it; the playbook stays as it was.

---

The commands and outputs on this page come from
[`scripts/cookbook/using-several-agents.sh`](../../scripts/cookbook/using-several-agents.sh), run with aiplam 1.3.0.
