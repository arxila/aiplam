# Switching between clients

You are a consultant. Each client has its own skills for its agents: how Initech deploys, how Initech writes
tickets, how Globex deploys. You also have skills of your own that you use for all of them. On Monday you work for
Initech, on Tuesday for Globex, and you don't want Initech's deploy skill offered while you work on Globex's code.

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
    skills -- links --> globex["<b>profile</b> <code>globex</code>: playbook <code>globex</code><br><i>(enabled on Tuesday)</i>"]
    skills -. "on Monday, after<br><code>profile switch common,initech</code>" .-> initech["<b>profile</b> <code>initech</code>: playbook <code>initech</code><br><i>(not enabled: nothing linked)</i>"]
```

## The result

On Tuesday, with the profiles `common` and `globex` enabled:

```text
~/
├── .aiplam/                     the profiles: common, initech, globex
├── Workspace/
│   ├── my-ai-playbook/          your own skills
│   ├── initech-ai-playbook/
│   └── globex-ai-playbook/
└── .claude/skills/
    ├── my-commit      ──►  ~/Workspace/my-ai-playbook/skills/my-commit
    └── globex-deploy  ──►  ~/Workspace/globex-ai-playbook/skills/globex-deploy
```

Initech's skills are not linked at all, so no agent session can load them.

## Steps

The three playbooks are clones in `~/Workspace`, each named after its owner: `my`, `initech`, `globex`.

**1. A profile for every client, and one for all of them.** The home folder becomes a managed folder with a
profile `common`, for Claude Code, with your own playbook:

```text
$ aiplam init --user --agent claude --profile common
Managed folder: ~ (user managed folder)
Created profile 'common' (~/.aiplam/common.yaml), with agent claude, enabled
[...]
$ aiplam add my ~/Workspace/my-ai-playbook
Managed folder: ~ (user managed folder)
Adding playbook my (v1.0.0) from ~/Workspace/my-ai-playbook to profile(s) 'common'
[...]
  + ~/.claude/skills/my-commit -> ~/Workspace/my-ai-playbook/skills/my-commit
Proceed? [y/N] y
Added my (profile 'common').
```

Then a profile for each client, with the client's playbook. New profiles are not enabled, so nothing is linked yet:

```text
$ aiplam profile add initech --agent claude
Managed folder: ~ (user managed folder)
Created profile 'initech' (~/.aiplam/initech.yaml), with agent claude, not enabled. Target folders:
[...]
$ aiplam add initech ~/Workspace/initech-ai-playbook --profile initech --yes
Managed folder: ~ (user managed folder)
Adding playbook initech (v1.0.0) from ~/Workspace/initech-ai-playbook to profile(s) 'initech'
[...]
Nothing was linked in profile 'initech': profile 'initech' is not enabled (its playbooks are linked when it is enabled with 'aiplam profile enable initech').
Added initech (profile 'initech').
```

The same for `globex`. The profiles, with `*` on the enabled one:

```text
$ aiplam profile list
Managed folder: ~ (user managed folder)
* common               claude             1 playbook(s)
  globex               claude             1 playbook(s)
  initech              claude             1 playbook(s)
```

**2. Monday: Initech.** `switch` enables exactly the profiles given, and disables the others:

```text
$ aiplam profile switch common,initech --yes
Managed folder: ~ (user managed folder)
Enabling 'initech'
  + ~/.claude/skills/initech-deploy -> ~/Workspace/initech-ai-playbook/skills/initech-deploy
  + ~/.claude/skills/initech-tickets -> ~/Workspace/initech-ai-playbook/skills/initech-tickets
Enabled profiles: 'common', 'initech'.
```

**3. Tuesday: Globex.** One command removes Initech's links and makes Globex's; your own skills stay:

```text
$ aiplam profile switch common,globex --yes
Managed folder: ~ (user managed folder)
Disabling 'initech'; enabling 'globex'
  - ~/.claude/skills/initech-deploy (profile disabled)
  - ~/.claude/skills/initech-tickets (profile disabled)
  + ~/.claude/skills/globex-deploy -> ~/Workspace/globex-ai-playbook/skills/globex-deploy
Enabled profiles: 'common', 'globex'.
$ aiplam list
[...]
Profile common (agent claude)
  skills (~/.claude/skills):
    my-commit  playbook my (v1.0.0), skill version 1.0

Profile globex (agent claude)
  skills (~/.claude/skills):
    globex-deploy  playbook globex (v1.0.0), skill version 1.0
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
$ aiplam profile disable common,globex --yes
Managed folder: ~ (user managed folder)
Disabling 'common', 'globex'
  - ~/.claude/skills/my-commit (profile disabled)
  - ~/.claude/skills/globex-deploy (profile disabled)
  - ~/.claude/skills (empty folder removed)
  - ~/.claude (empty folder removed)
No profile is enabled now.
$ rm -r ~/.aiplam
```

---

The commands and outputs on this page come from
[`scripts/cookbook/switching-clients.sh`](../../scripts/cookbook/switching-clients.sh), run with aiplam 1.3.0.
