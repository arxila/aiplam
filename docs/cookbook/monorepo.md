# Focused sessions in a monorepo

Your shop is one repository with many modules: `billing`, `billing-libs`, `search`, `common-utils`... Each module
keeps skills of its own, next to its code. Work on one area of the shop needs several modules: billing work touches
`billing` and `billing-libs`, search work touches `search`, and both use `common-utils`. An agent session started at
the top of the repository should load the skills of the modules your current area needs, and not the rest.

With aiplam, each module is registered as a playbook, and each area is a profile that holds the modules it needs:
`finance` holds `billing`, `billing-libs` and `common-utils`; `discovery` holds `search` and `common-utils`.
`aiplam profile switch` moves from one area to another. The configuration is committed, so the whole team shares it;
which area is enabled stays each developer's choice.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    agent(["agent session<br><i>(at the top of <code>shop/</code>)</i>"]) -- reads --> top["<code>shop/.agents/skills</code><br><code>shop/.claude/skills</code>"]
    top -- "links<br><i>(profile <code>finance</code> enabled)</i>" --> finance
    top -. "after<br><code>aiplam profile switch discovery</code>" .-> discovery
    subgraph finance ["profile finance"]
        billing["<code>billing/.agents/skills/</code>"]
        libs["<code>billing-libs/.agents/skills/</code>"]
        utils1["<code>common-utils/.agents/skills/</code>"]
        billing ~~~ libs ~~~ utils1
    end
    subgraph discovery ["profile discovery"]
        search["<code>search/.agents/skills/</code>"]
        utils2["<code>common-utils/.agents/skills/</code>"]
        search ~~~ utils2
    end
```

## The result

```text
~/Work/shop/
├── .aiplam/                       the profiles 'finance' and 'discovery': committed
├── .gitignore                     ignores the links
├── billing/.agents/skills/billing-invoices/
├── billing-libs/.agents/skills/billing-libs-pay/
├── common-utils/.agents/skills/common-utils-logging/
├── search/.agents/skills/search-index/
├── .agents/skills/                with 'finance' enabled:
│   ├── billing-invoices      ──►  billing/.agents/skills/billing-invoices
│   ├── billing-libs-pay      ──►  billing-libs/.agents/skills/billing-libs-pay
│   └── common-utils-logging  ──►  common-utils/.agents/skills/common-utils-logging
└── .claude/skills/                the same, for Claude Code
```

Each module names its skills after itself (`billing-*`, `search-*`): that is the format aiplam uses by default, and
it keeps the `.gitignore` to one line per module and target folder.

## Steps

The repository is a clone at `~/Work/shop`; every command runs in its top folder.

**1. One profile per area, each module a playbook.** The repository becomes a managed folder, linking skills for
Codex (`.agents/skills`) and Claude Code (`.claude/skills`). `init` makes the first area's profile, enabled;
`profile add` makes the second one, with the same target folders, not enabled, as only one area is worked on at a
time:

```text
$ cd ~/Work/shop
$ aiplam init . --folder skills:.agents/skills,skills:.claude/skills --profile finance
Managed folder: ~/Work/shop
Created profile 'finance' (~/Work/shop/.aiplam/finance.yaml), with agent custom, enabled
[...]
$ aiplam profile add discovery --folder skills:.agents/skills,skills:.claude/skills
Managed folder: ~/Work/shop
Created profile 'discovery' (~/Work/shop/.aiplam/discovery.yaml), with agent custom, not enabled. Target folders:
[...]
```

Each module is registered in the profiles of the areas that need it, with `--folder` saying where its skills are:

```text
$ aiplam add billing billing --profile finance --folder skills:.agents/skills
Managed folder: ~/Work/shop
Adding playbook billing (branch: main) from ~/Work/shop/billing to profile(s) 'finance'
  profile 'finance':
    skills: ~/Work/shop/billing/.agents/skills, format 'billing-*': 1 artifact(s)
  + ~/Work/shop/.agents/skills/billing-invoices -> ~/Work/shop/billing/.agents/skills/billing-invoices
  + ~/Work/shop/.claude/skills/billing-invoices -> ~/Work/shop/billing/.agents/skills/billing-invoices
Proceed? [y/N] y
[...]
Added billing (profile 'finance').
```

`billing-libs` goes to `finance` and `search` to `discovery` the same way (with `--yes`, which skips the question).
`common-utils` goes to both:

```text
$ aiplam add common-utils common-utils --profile finance,discovery --folder skills:.agents/skills --yes
Managed folder: ~/Work/shop
Adding playbook common-utils (branch: main) from ~/Work/shop/common-utils to profile(s) 'finance', 'discovery'
[...]
  + ~/Work/shop/.agents/skills/common-utils-logging -> ~/Work/shop/common-utils/.agents/skills/common-utils-logging
  + ~/Work/shop/.claude/skills/common-utils-logging -> ~/Work/shop/common-utils/.agents/skills/common-utils-logging
Nothing was linked in profile 'discovery': profile 'discovery' is not enabled (its playbooks are linked when it is enabled with 'aiplam profile enable discovery').
[...]
Added common-utils (profile 'finance'), common-utils (profile 'discovery').
```

**2. Keep the links out of git, share the profiles.** Links belong to each machine. aiplam never changes
`.gitignore`, but it says which lines the links it made need:

```text
$ aiplam status
[...]
WARNING: 6 links that aiplam made are not ignored by git, so they could be committed; but links belong to each machine (they lead to where each one keeps its playbooks, and a Windows clone cannot use them). Add these lines to '~/Work/shop/.gitignore' (aiplam never changes it):
  /.agents/skills/billing-*
  /.agents/skills/billing-libs-*
  /.agents/skills/common-utils-*
  /.claude/skills/billing-*
  /.claude/skills/billing-libs-*
  /.claude/skills/common-utils-*

Everything else is up to date.
```

Those lines, and the same two for `search`, whose profile is not enabled yet, go in `.gitignore`. Then git sees only
the configuration, which you commit and push:

```text
$ git status --short
?? .aiplam/
?? .gitignore
```

**3. Move to another area, and back.** `switch` enables exactly the profiles given, and unlinks the rest. The
skills both areas need stay linked:

```text
$ aiplam profile switch discovery --yes
Managed folder: ~/Work/shop
Disabling 'finance'; enabling 'discovery'
  - ~/Work/shop/.agents/skills/billing-invoices (profile disabled)
  - ~/Work/shop/.claude/skills/billing-invoices (profile disabled)
  - ~/Work/shop/.agents/skills/billing-libs-pay (profile disabled)
  - ~/Work/shop/.claude/skills/billing-libs-pay (profile disabled)
  + ~/Work/shop/.agents/skills/search-index -> ~/Work/shop/search/.agents/skills/search-index
  + ~/Work/shop/.claude/skills/search-index -> ~/Work/shop/search/.agents/skills/search-index
Enabled profiles: 'discovery'.
$ aiplam profile switch finance --yes
Managed folder: ~/Work/shop
Disabling 'discovery'; enabling 'finance'
  - ~/Work/shop/.agents/skills/search-index (profile disabled)
  - ~/Work/shop/.claude/skills/search-index (profile disabled)
  + ~/Work/shop/.agents/skills/billing-invoices -> ~/Work/shop/billing/.agents/skills/billing-invoices
  + ~/Work/shop/.claude/skills/billing-invoices -> ~/Work/shop/billing/.agents/skills/billing-invoices
  + ~/Work/shop/.agents/skills/billing-libs-pay -> ~/Work/shop/billing-libs/.agents/skills/billing-libs-pay
  + ~/Work/shop/.claude/skills/billing-libs-pay -> ~/Work/shop/billing-libs/.agents/skills/billing-libs-pay
Enabled profiles: 'finance'.
```

Which profile is enabled is kept in `.aiplam/.local`, which git ignores: switching never leaves the repository
modified.

**4. Keep the links current after every pull.** A pull can bring new skills to any module. A git hook runs
`aiplam update --all`, which updates every playbook of the enabled profile (`--yes`, as a hook cannot answer a
question):

```text
$ cat .git/hooks/post-merge
#!/bin/sh
aiplam update --all --yes
$ git pull -q
Managed folder: ~/Work/shop
Updating playbook billing of profile 'finance' (branch: main) from ~/Work/shop/billing
Updating playbook billing-libs of profile 'finance' (branch: main) from ~/Work/shop/billing-libs
Updating playbook common-utils of profile 'finance' (branch: main) from ~/Work/shop/common-utils
  + ~/Work/shop/.agents/skills/billing-refunds -> ~/Work/shop/billing/.agents/skills/billing-refunds
  + ~/Work/shop/.claude/skills/billing-refunds -> ~/Work/shop/billing/.agents/skills/billing-refunds
Updated billing (profile 'finance'), billing-libs (profile 'finance'), common-utils (profile 'finance').
```

A colleague had added `billing-refunds` to the billing module: it is linked as the pull ends.

**5. A colleague's clone.** A new clone has the profiles, and none enabled; `status` says what to do:

```text
$ cd ~/Work/shop-2
$ aiplam status
Managed folder: ~/Work/shop-2
  user managed folder (the home folder): no
  git repository: yes, the managed folder is its root
  enabled profiles: none

Everything is up to date.
No profile is enabled: enable one with 'aiplam profile enable <profile>' ('aiplam profile list' lists them).
$ aiplam profile enable finance --yes
Managed folder: ~/Work/shop-2
Enabling 'finance'
  + ~/Work/shop-2/.agents/skills/billing-invoices -> ~/Work/shop-2/billing/.agents/skills/billing-invoices
  + ~/Work/shop-2/.agents/skills/billing-refunds -> ~/Work/shop-2/billing/.agents/skills/billing-refunds
  + ~/Work/shop-2/.claude/skills/billing-invoices -> ~/Work/shop-2/billing/.agents/skills/billing-invoices
  + ~/Work/shop-2/.claude/skills/billing-refunds -> ~/Work/shop-2/billing/.agents/skills/billing-refunds
  + ~/Work/shop-2/.agents/skills/billing-libs-pay -> ~/Work/shop-2/billing-libs/.agents/skills/billing-libs-pay
  + ~/Work/shop-2/.claude/skills/billing-libs-pay -> ~/Work/shop-2/billing-libs/.agents/skills/billing-libs-pay
  + ~/Work/shop-2/.agents/skills/common-utils-logging -> ~/Work/shop-2/common-utils/.agents/skills/common-utils-logging
  + ~/Work/shop-2/.claude/skills/common-utils-logging -> ~/Work/shop-2/common-utils/.agents/skills/common-utils-logging
Enabled profiles: 'finance'.
```

## Day to day

- Changing area: `aiplam profile switch <profile>`.
- After a pull: nothing, with the hook. Without it, `aiplam status` says what is pending, and `aiplam update --all`
  does it.

## Good to know

- **It selects the skills linked at the top, not the code agents can reach.** Whether an agent also finds a
  module's own `.agents/skills` by itself, when it works inside that module, depends on the agent.
- **A module playbook is a folder, not a clone of its own.** Its version shows as the repository's branch, and
  updating it is pulling the repository.
- **Hooks are not cloned.** Each developer adds the `post-merge` hook to their own clone (or the team's hook manager
  adds it).
- **One area at a time.** A module in several areas' profiles, such as `common-utils`, keeps those profiles from
  being enabled together: the same playbook cannot be linked into the same folders by two enabled profiles
  ([One owner per link](../how-it-works.md#one-owner-per-link)). Work that spans two areas gets a profile of its own,
  with all the modules it needs.
- **A new module** needs its `add` (committed with the configuration) and its two `.gitignore` lines; a link that
  reaches a commit shows up in every other clone as something in the way. More in
  [Monorepos](../how-it-works.md#monorepos).

## Undo

In each clone, disable the enabled profile: its links are removed, and the folders left empty.

```text
$ aiplam profile disable finance --yes
Managed folder: ~/Work/shop-2
Disabling 'finance'
  - ~/Work/shop-2/.agents/skills/billing-invoices (profile disabled)
[...]
  - ~/Work/shop-2/.claude (empty folder removed)
No profile is enabled now.
```

Then remove `.aiplam` and its `.gitignore` lines, and commit that.

---

The commands and outputs on this page come from [`scripts/cookbook/monorepo.sh`](../../scripts/cookbook/monorepo.sh),
run with aiplam 1.3.0.
