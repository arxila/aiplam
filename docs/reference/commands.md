# Commands

```bash
aiplam init <folder>|--user (--agent A | --folder K:F...) [--profile P...]   # make a managed folder, and profiles
aiplam status [<folder>|--user]                                   # managed folder, profiles, what needs attention
aiplam list [<folder>|--user]                                     # the links of the enabled profiles, by kind
aiplam add <name> <playbookfolder> [--folder K:S[:F]...]          # register a playbook and link its artifacts
aiplam update [<name|id|playbookfolder>] [<playbookfolder>]       # link new artifacts, unlink deleted ones
aiplam update --all                                               # the same, for every playbook
aiplam remove <name|id|playbookfolder> [<playbookfolder>]         # remove a playbook's links and unregister it
aiplam profile list|show|remove [<profile>]                       # manage profiles (working scopes)
aiplam profile add <profile> (--agent A | --folder K:F...)        # create a profile, with its target folders
aiplam profile enable|disable|switch <profile>[,<profile>...]     # choose the profiles linked
```

Run `aiplam <command> --help` for the full details of each command, and `aiplam` (or `aiplam --help`) for this
overview.

## Common options

- `-u`, `--user`: Use the user managed folder, wherever the command is run.
- `-p`, `--profile P,...`: For `add`, `update` and `remove`, the profiles to act on, enabled or not. It can be left out
  when exactly one profile is enabled (and always with `update --all`). For `init`, the names of the first profiles.
- `-y`, `--yes`: For `add`, `update`, `remove` and `profile`, make the changes to links without asking (see [Confirming
  the changes](../how-it-works.md#confirming-the-changes)); needed without a terminal, or with the output redirected.
- `-h`, `--help`: The command's help.
- Options that take lists accept repeated options or comma-separated values; quote values holding commas or colons
  (`--folder 'skills:"my, folder"'`). `--` ends the options.

## `aiplam init`

`aiplam init <folder> | --user` makes a folder a managed folder:

- Creates its `.aiplam` folder, and its first profiles (`default`, or those given with `--profile`), all with the same
  target folders, enabled;
- `-a`, `--agent A`: Take the target folders from an agent template (`claude`, `junie:standard`, ...);
- `-f`, `--folder K:F,...`: Or give them by hand, as `<kind>:<target folder>` (`skills:.agents/skills`). A kind given
  more than once gets several target folders, and its artifacts are linked into each (`-f
  skills:.claude/skills,skills:.agents/skills`: see [Several agents at once](../concepts.md#several-agents-at-once)). No
  two target folders can be the same folder, or one inside the other, even through a link;
- When the folder is in a git repository, it notes that the links must be ignored by git (see [Sharing a project's
  configuration](../how-it-works.md#sharing-a-projects-configuration)).

## `aiplam status`

`aiplam status [<folder> | --user]` shows the managed folder and its enabled profiles, and reports everything
that needs attention, exiting with 1 if there is anything:

- Problems in the configuration files, and missing playbook folders;
- Enabled profiles whose files have changed since they were enabled (`profile enable` brings their links up to date);
- The links `update` would create or remove, or why it would refuse to;
- In a project, links that would duplicate those of the user managed folder (see [One owner per
  link](../how-it-works.md#one-owner-per-link));
- Links left behind (see [Editing the configuration by hand](../how-it-works.md#editing-the-configuration-by-hand)), and
  links or target folders that cannot be read;
- Target folders, or playbook subfolders, that are files instead of folders;
- Without counting them, the artifacts that cannot be linked on Windows without developer mode, and the links that
  git does not ignore (with the lines to add to `.gitignore`).

## `aiplam list`

`aiplam list [<folder> | --user]` lists the links of the enabled profiles, by profile and kind, with the playbook
and version of each, the version a skill declares, and broken links:

```text
Profile default (agent claude)
  skills (~/.claude/skills):
    acme-deploy  playbook acme (v1.2.0), skill version 2.1
    acme-review  playbook acme (v1.2.0)
  subagents (~/.claude/agents):
    acme-reviewer.md  playbook acme (v1.2.0)
```

## `aiplam add`

`aiplam add <name> <playbookfolder>` registers a playbook in profiles and, in those that are enabled, links its
artifacts:

- `-f`, `--folder K:S[:F],...`: The subfolder `S` and format `F` of kind `K` (defaults: `K` and `<name>-*`). `S` is
  `.` for the playbook folder itself; `K` must be a kind of every profile given. When `K` has several target folders,
  its artifacts are linked into all of them;
- `-p`, `--profile P,...`: The profiles to register it in.

## `aiplam update`

`aiplam update [<selector>]` links a playbook's new artifacts and unlinks those that no longer exist, in each
profile given (or the only enabled one). Without a selector, it updates the playbook registered for the current folder.
With `-A`, `--all`, it updates every playbook of every enabled profile (or of the profiles given with `--profile`).

## `aiplam remove`

`aiplam remove <selector>` removes a playbook's links (in enabled profiles) and unregisters it. Only links are
removed: the playbook folder is left in place.

## Selectors

A **selector** designates a playbook in a profile, as:

- An id (`acme@acme-ai-playbook`);
- A name, when only one playbook has it;
- A playbook folder, when only one playbook is registered there;
- A name and a playbook folder.

## `aiplam profile`

`aiplam profile <subcommand>` manages profiles:

| Subcommand | What it does |
|---|---|
| `list` | lists the profiles and their agents; `*` marks the enabled ones |
| `show <profile>` | shows its agent, target folders and playbooks (versions, subfolders, formats, artifacts) |
| `add <profile>` | creates a profile, not enabled, with `--agent` or `--folder` as in `init` |
| `remove <profile>` | deletes it, with its registrations, removing its links first (after asking) if it is enabled |
| `enable <profile>,...` | enables profiles besides those already enabled, linking their playbooks; or again, after their files changed |
| `disable <profile>,...` | disables profiles, unlinking their playbooks |
| `switch <profile>,...` | enables exactly the given profiles: disables the others and enables these |

`enable`, `disable`, `switch`, and `remove` of an enabled profile show the links they would make and remove, and ask
before changing them, as `add`, `update` and `remove` do (see [Confirming the
changes](../how-it-works.md#confirming-the-changes)).

Profile names use letters, digits, `_` and `-`, starting with a letter or digit; `aiplam-config` is reserved. A
profile's file repeats its name exactly (`name: acme` in `acme.yaml`).
