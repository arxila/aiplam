# A company playbook and a team playbook, side by side

Your company publishes security and style guidance for coding agents; your team, the payments team, has skills of
its own. They live in different repositories, with different owners, released on different schedules. You want both
in every session, each at the version you chose, and to know what changes before it changes.

With aiplam, both are registered in your home folder. Each clone stays at the tag you checked out, and moving to a
new release is a `git checkout` and an `aiplam update`.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    claude(["Claude Code<br><i>(in every project)</i>"]) -- reads --> skills["<code>~/.claude/skills</code><br><code>acme-*</code> and <code>payments-*</code>"]
    skills -- links --> acme["<b>company playbook</b> <code>acme</code><br><code>~/Workspace/acme-ai-playbook</code><br><i>(at the tag you chose: <code>v1.1.0</code>)</i>"]
    skills -- links --> payments["<b>team playbook</b> <code>payments</code><br><code>~/Workspace/payments-ai-playbook</code><br><i>(at the tag you chose: <code>v1.0.0</code>)</i>"]
```

## The result

```text
~/
├── Workspace/
│   ├── acme-ai-playbook/          the company's playbook, checked out at v1.1.0
│   └── payments-ai-playbook/      the team's playbook, checked out at v1.0.0
└── .claude/skills/
    ├── acme-logging      ──►  ~/Workspace/acme-ai-playbook/skills/acme-logging
    ├── acme-security     ──►  ~/Workspace/acme-ai-playbook/skills/acme-security
    └── payments-refunds  ──►  ~/Workspace/payments-ai-playbook/skills/payments-refunds
```

Each playbook names its artifacts after itself (`acme-*`, `payments-*`), so they never get in each other's way.

## Steps

Both playbooks are clones in `~/Workspace`. The company's is at `v1.0.0`, with `acme-security` and `acme-style`;
`v1.1.0` is already fetched, but not checked out.

**1. Register both, in the home folder.** A profile from the Claude Code template, then one `add` for each
playbook:

```text
$ aiplam init --user --agent claude
Managed folder: ~ (user managed folder)
Created profile 'default' (~/.aiplam/default.yaml), with agent claude, enabled
[...]
$ aiplam add acme ~/Workspace/acme-ai-playbook
Managed folder: ~ (user managed folder)
Adding playbook acme (v1.0.0) from ~/Workspace/acme-ai-playbook to profile(s) 'default'
  profile 'default':
    skills: ~/Workspace/acme-ai-playbook/skills, format 'acme-*': 2 artifact(s)
    subagents: ~/Workspace/acme-ai-playbook/subagents, format 'acme-*': not found
    commands: ~/Workspace/acme-ai-playbook/commands, format 'acme-*': not found
    rules: ~/Workspace/acme-ai-playbook/rules, format 'acme-*': not found
  + ~/.claude/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/.claude/skills/acme-style -> ~/Workspace/acme-ai-playbook/skills/acme-style
Proceed? [y/N] y
Added acme (profile 'default').
```

The team's playbook is added the same way (`aiplam add payments ~/Workspace/payments-ai-playbook --yes`; `--yes`
skips the question). Then both are listed, each with its version:

```text
$ aiplam list
Managed folder: ~
  user managed folder (the home folder): yes
  git repository: none
  enabled profiles:
    default: agent claude (~/.aiplam/default.yaml)

Profile default (agent claude)
  skills (~/.claude/skills):
    acme-security     playbook acme (v1.0.0), skill version 1.0
    acme-style        playbook acme (v1.0.0), skill version 1.0
    payments-refunds  playbook payments (v1.0.0), skill version 1.0
```

**2. The company releases v1.1.0.** You check it out when you choose to; aiplam never fetches or checks out
anything. `aiplam status` then says what the new version changes, before anything changes:

```text
$ git -C ~/Workspace/acme-ai-playbook checkout -q v1.1.0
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

`acme-style` is gone in v1.1.0, so its link is broken until you update; `acme-logging` is new.

**3. Update the company's playbook.** Only `acme` changes; the team's stays where it was:

```text
$ aiplam update acme --yes
Managed folder: ~ (user managed folder)
Updating playbook acme of profile 'default' (v1.1.0) from ~/Workspace/acme-ai-playbook
  - ~/.claude/skills/acme-style (broken link: its artifact no longer exists)
  + ~/.claude/skills/acme-logging -> ~/Workspace/acme-ai-playbook/skills/acme-logging
Updated acme (profile 'default').
$ aiplam list
[...]
Profile default (agent claude)
  skills (~/.claude/skills):
    acme-logging      playbook acme (v1.1.0), skill version 1.0
    acme-security     playbook acme (v1.1.0), skill version 1.1
    payments-refunds  playbook payments (v1.0.0), skill version 1.0
```

**4. Not in a project as well.** A playbook belongs either in your home folder or in a project, not both: agents
read the user-level folders and the project's together, and would load each skill twice. aiplam refuses it, and
changes nothing:

```text
$ cd ~/Workspace/webshop
$ aiplam init . --agent claude
[...]
$ aiplam add acme ../acme-ai-playbook --yes
Managed folder: ~/Workspace/webshop
ERROR: '~/Workspace/webshop/.claude/skills/acme-logging' would duplicate '~/.claude/skills/acme-logging', linked by playbook acme (profile 'default') of the user managed folder: agents would read it twice
ERROR: '~/Workspace/webshop/.claude/skills/acme-security' would duplicate '~/.claude/skills/acme-security', linked by playbook acme (profile 'default') of the user managed folder: agents would read it twice
ERROR: playbook 'acme' was not added: remove it from the user managed folder, or use it only there.
```

## Day to day

- A new release of either playbook: `git checkout` its tag, `aiplam status` to see what it changes, and
  `aiplam update <name>`.
- `aiplam list` shows which version of each playbook every skill comes from.

## Good to know

- **Who chooses the version is you.** aiplam reads the clone as it is: it never fetches, pulls or checks out. A
  newer tag that is already fetched changes nothing until you check it out.
- **Prefixes keep playbooks apart.** A playbook only links artifacts named after it: if the team's playbook shipped
  an `acme-security` of its own, it would not be linked. Two artifacts that would land at the same place are refused
  ([One owner per link](../how-it-works.md#one-owner-per-link)).
- **Home folder or project, not both.** If a project needs a playbook that your home folder already links, it
  already has it. To use it only in some projects, register it there, and not in `~`.
- **Skills already copied into projects?** aiplam never replaces a copy with a link, it refuses:
  [Adopting playbooks instead of copied skills](adopting-playbooks.md) moves a project from its copies to the playbook.
- Agents that read other folders (Codex, Copilot...) take a profile of their own, or a custom profile as in
  [Using several agents with one playbook](using-several-agents.md).

## Undo

```text
$ aiplam remove acme --yes
[...]
Removed acme (profile 'default').
$ aiplam remove payments --yes
[...]
Removed payments (profile 'default').
$ rm -r ~/.aiplam
```

---

The commands and outputs on this page come from
[`scripts/cookbook/company-and-team.sh`](../../scripts/cookbook/company-and-team.sh), run with aiplam 1.3.0.
