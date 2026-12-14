# Switching between clients

You are a consultant. Each client has its own skills for its agents: how Vandrel deploys, how Vandrel writes
tickets, how Quorvane deploys. You also have skills of your own that you use for all of them. On Monday you work for
Vandrel, on Tuesday for Quorvane, and you don't want Vandrel's deploy skill offered while you work on Quorvane's code.

With aiplam, each client is a profile, your own skills are another, and one command switches between them.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    claude(["Claude Code"]) -- reads --> skills["<code>~/.claude/skills</code><br><i>(on Tuesday)</i>"]
    skills -- links --> common["<b>profile</b> <code>common</code>: playbook <code>my</code><br><i>(your own skills, always enabled)</i>"]
    skills -- links --> quorvane["<b>profile</b> <code>quorvane</code>: playbook <code>quorvane</code><br><i>(enabled on Tuesday)</i>"]
    skills -. "on Monday, after<br><code>profile switch common,vandrel</code>" .-> vandrel["<b>profile</b> <code>vandrel</code>: playbook <code>vandrel</code><br><i>(not enabled: nothing linked)</i>"]
```

## The result

On Tuesday, with the profiles `common` and `quorvane` enabled:

```text
~/
├── .aiplam/                     the profiles: common, vandrel, quorvane
├── Work/
│   ├── my-ai-playbook/          your own skills
│   ├── vandrel-ai-playbook/
│   └── quorvane-ai-playbook/
└── .claude/skills/
    ├── my-commit-messages  ──►  ~/Work/my-ai-playbook/skills/my-commit-messages
    └── quorvane-deploy     ──►  ~/Work/quorvane-ai-playbook/skills/quorvane-deploy
```

Vandrel's skills are not linked at all, so no agent session can load them.

## Steps

The three playbooks are clones in `~/Work`, each named after its owner: `my`, `vandrel`, `quorvane`.

**1. A profile for every client, and one for all of them.** The home folder becomes a managed folder with a
profile `common`, for Claude Code, with your own playbook:

```text
$ aiplam init --user --agent claude --profile common
Managed folder: ~ (user managed folder)
Created profile 'common' (~/.aiplam/common.yaml), with agent claude, enabled
[...]
$ aiplam add my ~/Work/my-ai-playbook
Managed folder: ~ (user managed folder)
Adding playbook my (v1.0.0) from ~/Work/my-ai-playbook to profile(s) 'common'
[...]
  + ~/.claude/skills/my-commit-messages -> ~/Work/my-ai-playbook/skills/my-commit-messages
Proceed? [y/N] y
Added my (profile 'common').
```

Then a profile for each client, with the client's playbook. New profiles are not enabled, so nothing is linked yet:

```text
$ aiplam profile add vandrel --agent claude
Managed folder: ~ (user managed folder)
Created profile 'vandrel' (~/.aiplam/vandrel.yaml), with agent claude, not enabled. Target folders:
[...]
$ aiplam add vandrel ~/Work/vandrel-ai-playbook --profile vandrel --yes
Managed folder: ~ (user managed folder)
Adding playbook vandrel (v1.0.0) from ~/Work/vandrel-ai-playbook to profile(s) 'vandrel'
[...]
Nothing was linked in profile 'vandrel': profile 'vandrel' is not enabled (its playbooks are linked when it is enabled with 'aiplam profile enable vandrel').
Added vandrel (profile 'vandrel').
```

The same for `quorvane`. The profiles, with `*` on the enabled one:

```text
$ aiplam profile list
Managed folder: ~ (user managed folder)
* common               claude             1 playbook(s)
  quorvane             claude             1 playbook(s)
  vandrel              claude             1 playbook(s)
```

**2. Monday: Vandrel.** `switch` enables exactly the profiles given, and disables the others:

```text
$ aiplam profile switch common,vandrel --yes
Managed folder: ~ (user managed folder)
Enabling 'vandrel'
  + ~/.claude/skills/vandrel-deploy -> ~/Work/vandrel-ai-playbook/skills/vandrel-deploy
  + ~/.claude/skills/vandrel-tickets -> ~/Work/vandrel-ai-playbook/skills/vandrel-tickets
Enabled profiles: 'common', 'vandrel'.
```

**3. Tuesday: Quorvane.** One command removes Vandrel's links and makes Quorvane's; your own skills stay:

```text
$ aiplam profile switch common,quorvane --yes
Managed folder: ~ (user managed folder)
Disabling 'vandrel'; enabling 'quorvane'
  - ~/.claude/skills/vandrel-deploy (profile disabled)
  - ~/.claude/skills/vandrel-tickets (profile disabled)
  + ~/.claude/skills/quorvane-deploy -> ~/Work/quorvane-ai-playbook/skills/quorvane-deploy
Enabled profiles: 'common', 'quorvane'.
$ aiplam list
[...]
Profile common (agent claude)
  skills (~/.claude/skills):
    my-commit-messages  playbook my (v1.0.0), skill version 1.0

Profile quorvane (agent claude)
  skills (~/.claude/skills):
    quorvane-deploy  playbook quorvane (v1.0.0), skill version 1.0
```

## Day to day

- Changing client: `aiplam profile switch common,<client>`, before starting the agent session.
- A new client: `aiplam profile add <client> --agent claude`, and `aiplam add <client> <playbook> --profile
  <client>`.

## Good to know

- **The home folder is one for the whole machine.** Switching changes what every agent session finds in
  `~/.claude/skills`: two clients cannot be worked on in parallel sessions this way.
- **Skills about a client's code belong in that client's projects.** Registered in each project (see
  [Sharing a project's configuration](sharing-configuration.md)), they are there whenever you work on
  that project, in any session, with nothing to switch. Profiles in the home folder suit what is about the client
  as a whole, rather than about one repository.
- `common` must be named in every `switch`, as `switch` disables every profile it is not given.
- Each profile here is for Claude Code; for other agents, see
  [Using several agents with one playbook](using-several-agents.md).

## Undo

```text
$ aiplam profile disable common,quorvane --yes
Managed folder: ~ (user managed folder)
Disabling 'common', 'quorvane'
  - ~/.claude/skills/my-commit-messages (profile disabled)
  - ~/.claude/skills/quorvane-deploy (profile disabled)
  - ~/.claude/skills (empty folder removed)
  - ~/.claude (empty folder removed)
No profile is enabled now.
$ rm -r ~/.aiplam
```

---

The commands and outputs on this page come from
[`scripts/cookbook/switching-clients.sh`](../../scripts/cookbook/switching-clients.sh), run with aiplam 1.3.0.
