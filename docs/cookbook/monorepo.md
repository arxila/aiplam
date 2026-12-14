# Focused sessions in a monorepo

Your shop is one repository with many modules: billing, checkout, search... Each module keeps skills of its own,
next to its code. An agent session started at the top of the repository should load the skills of the area you are
working on, and not the rest.

With aiplam, each module is registered as a playbook, each area is a profile, and `aiplam profile switch` changes
which skills are linked at the top. The configuration is committed, so the whole team shares it; which area is
enabled stays each developer's choice.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    agent(["agent session<br><i>(at the top of <code>shop/</code>)</i>"]) -- reads --> top["<code>shop/.agents/skills</code><br><code>shop/.claude/skills</code>"]
    top -- "links<br><i>(profile <code>checkout</code> enabled)</i>" --> checkout
    top -. "after<br><code>aiplam profile switch discovery</code>" .-> discovery
    subgraph checkout ["profile checkout"]
        billing["<code>billing/.agents/skills/</code>"]
        cart["<code>checkout/.agents/skills/</code>"]
    end
    subgraph discovery ["profile discovery"]
        search["<code>search/.agents/skills/</code>"]
    end
```

## The result

```text
~/Workspace/shop/
├── .aiplam/                       the profiles 'checkout' and 'discovery': committed
├── .gitignore                     ignores the links
├── billing/.agents/skills/billing-invoices/
├── checkout/.agents/skills/checkout-cart/
├── search/.agents/skills/search-index/
├── .agents/skills/                with 'checkout' enabled:
│   ├── billing-invoices  ──►  billing/.agents/skills/billing-invoices
│   └── checkout-cart     ──►  checkout/.agents/skills/checkout-cart
└── .claude/skills/                the same, for Claude Code
```

Each module names its skills after itself (`billing-*`, `search-*`): that is the format aiplam uses by default, and
it keeps the `.gitignore` to one line per module and target folder.

## Steps

The repository is a clone at `~/Workspace/shop`; every command runs in its top folder.

**1. One profile per area, each module a playbook.** The repository becomes a managed folder with two profiles,
linking skills for Codex (`.agents/skills`) and Claude Code (`.claude/skills`). Each module is registered in its
area's profile, with `--folder` saying where its skills are:

```text
$ cd ~/Workspace/shop
$ aiplam init . --folder skills:.agents/skills,skills:.claude/skills --profile checkout,discovery
Managed folder: ~/Workspace/shop
Created profile 'checkout' (~/Workspace/shop/.aiplam/checkout.yaml), with agent custom, enabled
Created profile 'discovery' (~/Workspace/shop/.aiplam/discovery.yaml), with agent custom, enabled
[...]
$ aiplam add billing billing --profile checkout --folder skills:.agents/skills
Managed folder: ~/Workspace/shop
Adding playbook billing (branch: main) from ~/Workspace/shop/billing to profile(s) 'checkout'
  profile 'checkout':
    skills: ~/Workspace/shop/billing/.agents/skills, format 'billing-*': 1 artifact(s)
  + ~/Workspace/shop/.agents/skills/billing-invoices -> ~/Workspace/shop/billing/.agents/skills/billing-invoices
  + ~/Workspace/shop/.claude/skills/billing-invoices -> ~/Workspace/shop/billing/.agents/skills/billing-invoices
Proceed? [y/N] y
[...]
Added billing (profile 'checkout').
```

`checkout` goes to the same profile, and `search` to `discovery`, the same way (with `--yes`, which skips the
question).

**2. Keep the links out of git, share the profiles.** Links belong to each machine. aiplam never changes
`.gitignore`, but it says which lines it needs:

```text
$ aiplam status
[...]
WARNING: 6 links that aiplam made are not ignored by git, so they could be committed; but links belong to each machine (they lead to where each one keeps its playbooks, and a Windows clone cannot use them). Add these lines to '~/Workspace/shop/.gitignore' (aiplam never changes it):
  /.agents/skills/billing-*
  /.agents/skills/checkout-*
  /.claude/skills/billing-*
  /.claude/skills/checkout-*
  /.agents/skills/search-*
  /.claude/skills/search-*

Everything else is up to date.
```

With those lines in `.gitignore`, git sees only the configuration, which you commit and push:

```text
$ git status --short
?? .aiplam/
?? .gitignore
```

**3. Work on one area.** `switch` enables exactly the profiles given, and unlinks the rest:

```text
$ aiplam profile switch checkout --yes
Managed folder: ~/Workspace/shop
Disabling 'discovery'
  - ~/Workspace/shop/.agents/skills/search-index (profile disabled)
  - ~/Workspace/shop/.claude/skills/search-index (profile disabled)
Enabled profiles: 'checkout'.
$ aiplam profile switch discovery --yes
Managed folder: ~/Workspace/shop
Disabling 'checkout'; enabling 'discovery'
  - ~/Workspace/shop/.agents/skills/billing-invoices (profile disabled)
  - ~/Workspace/shop/.claude/skills/billing-invoices (profile disabled)
  - ~/Workspace/shop/.agents/skills/checkout-cart (profile disabled)
  - ~/Workspace/shop/.claude/skills/checkout-cart (profile disabled)
  + ~/Workspace/shop/.agents/skills/search-index -> ~/Workspace/shop/search/.agents/skills/search-index
  + ~/Workspace/shop/.claude/skills/search-index -> ~/Workspace/shop/search/.agents/skills/search-index
Enabled profiles: 'discovery'.
```

Which profiles are enabled is kept in `.aiplam/.local`, which git ignores: switching never leaves the repository
modified.

**4. Keep the links current after every pull.** A pull can bring new skills to any module. A git hook runs
`aiplam update --all`, which updates every playbook of the enabled profiles (`--yes`, as a hook cannot answer a
question):

```text
$ cat .git/hooks/post-merge
#!/bin/sh
aiplam update --all --yes
$ git pull -q
Managed folder: ~/Workspace/shop
Updating playbook search of profile 'discovery' (branch: main) from ~/Workspace/shop/search
  + ~/Workspace/shop/.agents/skills/search-ranking -> ~/Workspace/shop/search/.agents/skills/search-ranking
  + ~/Workspace/shop/.claude/skills/search-ranking -> ~/Workspace/shop/search/.agents/skills/search-ranking
Updated search (profile 'discovery').
```

A colleague had added `search-ranking` to the search module: it is linked as the pull ends.

**5. A colleague's clone.** A new clone has the profiles, and none enabled; `status` says what to do:

```text
$ cd ~/Workspace/shop-2
$ aiplam status
Managed folder: ~/Workspace/shop-2
  user managed folder (the home folder): no
  git repository: yes, the managed folder is its root
  enabled profiles: none

Everything is up to date.
No profile is enabled: enable one with 'aiplam profile enable <profile>' ('aiplam profile list' lists them).
$ aiplam profile enable checkout --yes
Managed folder: ~/Workspace/shop-2
Enabling 'checkout'
  + ~/Workspace/shop-2/.agents/skills/billing-invoices -> ~/Workspace/shop-2/billing/.agents/skills/billing-invoices
  + ~/Workspace/shop-2/.claude/skills/billing-invoices -> ~/Workspace/shop-2/billing/.agents/skills/billing-invoices
  + ~/Workspace/shop-2/.agents/skills/checkout-cart -> ~/Workspace/shop-2/checkout/.agents/skills/checkout-cart
  + ~/Workspace/shop-2/.claude/skills/checkout-cart -> ~/Workspace/shop-2/checkout/.agents/skills/checkout-cart
Enabled profiles: 'checkout'.
```

## Day to day

- Changing area: `aiplam profile switch <profile>`; several at once: `aiplam profile switch checkout,discovery`.
- After a pull: nothing, with the hook. Without it, `aiplam status` says what is pending, and `aiplam update --all`
  does it.

## Good to know

- **It selects the skills linked at the top, not the code agents can reach.** Whether an agent also finds a
  module's own `.agents/skills` by itself, when it works inside that module, depends on the agent.
- **A module playbook is a folder, not a clone of its own**: Its version shows as the repository's branch, and
  updating it is pulling the repository.
- **Hooks are not cloned.** Each developer adds the `post-merge` hook to their own clone (or the team's hook manager
  adds it).
- **A new module** needs its `add` (committed with the configuration) and its two `.gitignore` lines; a link that
  reaches a commit shows up in every other clone as something in the way. More in
  [Monorepos](../how-it-works.md#monorepos).

## Undo

In each clone, disable the enabled profiles: their links are removed, and the folders left empty.

```text
$ aiplam profile disable checkout --yes
Managed folder: ~/Workspace/shop-2
Disabling 'checkout'
  - ~/Workspace/shop-2/.agents/skills/billing-invoices (profile disabled)
[...]
  - ~/Workspace/shop-2/.claude (empty folder removed)
No profile is enabled now.
```

Then remove `.aiplam` and its `.gitignore` lines, and commit that.

---

The commands and outputs on this page come from [`scripts/cookbook/monorepo.sh`](../../scripts/cookbook/monorepo.sh),
run with aiplam 1.3.0.
