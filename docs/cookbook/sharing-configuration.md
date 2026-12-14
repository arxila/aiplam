# Sharing a project's configuration

Your project, a webshop, uses the company's playbook. Every developer should get the same skills in it, without
each one working out which playbooks to register, where, and with which options. And when the project starts using
another playbook, everyone should find out.

With aiplam, the project's configuration (`.aiplam`) is committed with the project. A colleague clones the project
and the playbooks it names, enables the profile, and has the same skills. A configuration change arrives with
`git pull`, and `aiplam status` says what to do.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    you["<b>your clone</b> of the project<br><code>aiplam init</code><br><code>aiplam add acme ../acme-ai-playbook</code>"] -- "commit and push<br><code>.aiplam/</code> and <code>.gitignore</code>" --> repo[("<b>the project's repository</b>")]
    repo -- "clone or pull" --> colleague["<b>a colleague's clone</b><br><code>aiplam profile enable default</code>"]
    colleague -- links --> playbook["<code>../acme-ai-playbook</code><br><i>(cloned next to the project)</i>"]
```

## The result

On every developer's machine, the project and its playbooks are cloned side by side, at the same relative places:

```text
~/src/                                  (any folder: only the relative places matter)
├── acme-ai-playbook/
└── webshop/
    ├── .aiplam/default.yaml            committed: names ../acme-ai-playbook
    ├── .gitignore                      committed: ignores the links
    └── .claude/skills/
        ├── acme-security  ──►  ~/src/acme-ai-playbook/skills/acme-security
        └── acme-style     ──►  ~/src/acme-ai-playbook/skills/acme-style
```

## Steps

**1. Configure the project, next to its playbook.** In your clone of the project, with the playbook cloned next to
it:

```text
$ cd ~/Workspace/webshop
$ aiplam init . --agent claude
[...]
$ aiplam add acme ../acme-ai-playbook
Managed folder: ~/Workspace/webshop
Adding playbook acme (v1.0.0) from ~/Workspace/acme-ai-playbook to profile(s) 'default'
[...]
  + ~/Workspace/webshop/.claude/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/Workspace/webshop/.claude/skills/acme-style -> ~/Workspace/acme-ai-playbook/skills/acme-style
Proceed? [y/N] y
WARNING: 2 links that aiplam made are not ignored by git, so they could be committed; but links belong to each machine (they lead to where each one keeps its playbooks, and a Windows clone cannot use them). Add these lines to '~/Workspace/webshop/.gitignore' (aiplam never changes it):
  /.claude/skills/acme-*
Added acme (profile 'default').
```

With that line in `.gitignore`, git sees only the configuration. The profile stores the playbook's folder relative
to the project:

```text
$ git status --short
?? .aiplam/
?? .gitignore
$ cat .aiplam/default.yaml
[...]
name: default
agent: claude
targets:
  skills: .claude/skills
  subagents: .claude/agents
  commands: .claude/commands
  rules: .claude/rules
playbooks:
  - name: acme
    folder: ../acme-ai-playbook
```

Commit both, and push.

**2. A colleague clones the project.** A new clone has the profile, not enabled: which profiles are enabled belongs
to each clone. `aiplam status` says so:

```text
$ cd ~/src
$ git clone -q ~/git-server/webshop.git
$ cd ~/src/webshop
$ aiplam status
Managed folder: ~/src/webshop
  user managed folder (the home folder): no
  git repository: yes, the managed folder is its root
  enabled profiles: none

Everything is up to date.
No profile is enabled: enable one with 'aiplam profile enable <profile>' ('aiplam profile list' lists them).
$ aiplam profile enable default --yes
Managed folder: ~/src/webshop
ERROR: playbook acme (profile 'default'): playbook folder '~/src/acme-ai-playbook' does not exist; restore it, or unregister the playbook; profile 'default' cannot be enabled, so nothing was changed
```

The playbook is not there yet, and the error names the folder where the project expects it. Nothing was changed.

**3. The playbook, where the project expects it.** Cloned next to the project, the profile can be enabled:

```text
$ cd ~/src
$ git clone -q ~/git-server/acme-ai-playbook.git
$ cd ~/src/webshop
$ aiplam profile enable default --yes
Managed folder: ~/src/webshop
Enabling 'default'
  + ~/src/webshop/.claude/skills/acme-security -> ~/src/acme-ai-playbook/skills/acme-security
  + ~/src/webshop/.claude/skills/acme-style -> ~/src/acme-ai-playbook/skills/acme-style
Enabled profiles: 'default'.
```

**4. The configuration changes.** You add the payments team's playbook to the project (`aiplam add payments
../payments-ai-playbook`, its `.gitignore` line) and push. Your colleague clones that playbook next to the others,
and pulls. `status` says the profile changed:

```text
$ git pull -q
$ aiplam status
Managed folder: ~/src/webshop
  user managed folder (the home folder): no
  git repository: yes, the managed folder is its root
WARNING: profile 'default' has changed (~/src/webshop/.aiplam/default.yaml) since it was enabled, so it has to be enabled again: run 'aiplam profile enable default'
  enabled profiles:
    default: agent claude (~/src/webshop/.aiplam/default.yaml)

1 item(s) need attention; see the warnings above.
$ aiplam profile enable default --yes
Managed folder: ~/src/webshop
Enabling again 'default'
  + ~/src/webshop/.claude/skills/payments-refunds -> ~/src/payments-ai-playbook/skills/payments-refunds
Enabled profiles: 'default'.
```

## Day to day

- After a `git pull` of the project: `aiplam status`; if a profile changed, `aiplam profile enable <profile>`.
- New releases of the playbooks: each developer checks them out, as in
  [Updating playbooks](updating-playbooks.md).

## Good to know

- **Playbooks at fixed places.** The configuration holds each playbook's folder relative to the project, so every
  clone needs the playbooks at the same relative places: next to the project, as here, or inside it (a playbook kept
  in the project's own repository). Say in the project's README which playbooks to clone, from where, and where.
- **Each clone chooses its playbooks' versions.** The configuration does not hold a version: a colleague whose clone
  of the playbook is at an older tag gets that tag's skills. `aiplam list` shows each one's version.
- **Enabled profiles are not shared.** They are kept in `.aiplam/.local`, which git ignores, so enabling or
  switching never leaves the repository modified ([Sharing a project's
  configuration](../how-it-works.md#sharing-a-projects-configuration)).
- **Not in the home folder as well.** A playbook a project registers should not also be registered in your home
  folder (see [A company playbook and a team playbook](company-and-team.md)).

## Undo

In a clone, disabling the profile removes its links, and the folders left empty:

```text
$ aiplam profile disable default --yes
Managed folder: ~/src/webshop
Disabling 'default'
[...]
  - ~/src/webshop/.claude (empty folder removed)
No profile is enabled now.
```

For the whole team, remove `.aiplam` and its `.gitignore` lines from the project, and commit that.

---

The commands and outputs on this page come from
[`scripts/cookbook/sharing-configuration.sh`](../../scripts/cookbook/sharing-configuration.sh), run with aiplam 1.3.0.
