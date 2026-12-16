# How it works

## Linking artifacts

For each playbook of each enabled profile, and for each kind of the profile's target folders, aiplam links every
artifact into the target folder:

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    profile["<b>profile</b> <code>default</code><br>kind <code>skills</code>:<br>target folder: <code>.claude/skills</code>"] --> link["<code><i>#lt;managed folder#gt;</i>/.claude/skills/<i>#lt;entry#gt;</i></code>"]
    playbook["<b>playbook</b> <code>acme</code><br>subfolder for skills: <code>skills/</code><br>format for skills: <code>acme-*</code>"] --> entry["<code><i>#lt;playbook folder#gt;</i>/skills/<i>#lt;entry#gt;</i></code>"]
    link -- "link, for each <code>#lt;entry#gt;</code> matching <code>acme-*</code>" --> entry
```

- A link has the artifact's own name: `.claude/skills/acme-deploy` leads to `skills/acme-deploy`.
- Links are relative symbolic links on Linux and macOS. On Windows, links to folders (skills) are directory junctions,
  and links to files (subagents, rules) are symbolic links, which need developer mode or administrator rights (see
  [Windows without developer mode](#windows-without-developer-mode)). Junctions cannot lead to network shares, so
  links to folders on a network share (a `\\server\share` path, or a mapped network drive) are symbolic links too,
  and need the same rights.
- Artifacts never come from outside the playbook folder, not even through links inside it.
- Playbooks of profiles that are not enabled are registered, but not linked.

## Windows without developer mode

On Windows, links to files need developer mode or administrator rights, which many users do not have. Without them,
aiplam links what it can and skips the rest:

- Folders (skills) are always linked: directory junctions need no rights (except folders on a network share, whose
  links are symbolic links: those fail without the rights, and the command changes nothing);
- Files (subagents, commands, rules, instructions) are **skipped**, with a warning listing them, and everything else
  is linked: `add` still registers the playbook, and `profile enable` still enables the profile;
- `aiplam status` lists them too, but does not count them as problems, so it can still succeed;
- `aiplam list` ends by saying how many artifacts are not linked for this reason;
- Links to files made earlier, when the rights were available, are still removed when needed (that needs no rights);
- Once developer mode is turned on (or administrator rights are available), `aiplam status` shows which
  `aiplam update` commands link what was skipped.

```text
WARNING: 2 artifact(s) were not linked, as they are files and, on Windows, links to files need developer mode or
administrator rights; once you have either, 'aiplam status' shows what to update to link them:
  acme-ship.md (commands) of playbook acme (profile 'default') -> ~/Work/acme-ai-playbook/commands/acme-ship.md
  acme-style.md (rules) of playbook acme (profile 'default') -> ~/Work/acme-ai-playbook/rules/acme-style.md
```

Agents do not see the skipped artifacts. Collisions between playbooks over a skipped artifact are still refused (they
are in the configuration), but a file that is already where a skipped link would go is left alone, as nothing is
created there.

## Keeping links in step

aiplam does not watch anything: links change only when an aiplam command runs. Each command that changes links
computes the links that should exist afterwards, compares them with the links on disk, and creates and removes the
difference:

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    command["a command that changes links"] --> wanted["the links that should exist afterwards"]
    wanted --> compare{"compared with<br>the links on disk"}
    compare -- missing --> created["created"]
    compare -- no longer wanted --> removed["removed"]
    compare -- the same --> alone["left alone"]
```

| Command | What changes | Links created | Links removed |
|---|---|---|---|
| `add` | a playbook is registered | its artifacts | none |
| `update` | the playbook's checkout changed | its new artifacts | those of deleted artifacts |
| `remove` | a playbook is unregistered | none | all of its links |
| `profile enable` | profiles are enabled, or enabled again after their files changed | their playbooks' artifacts | none, or those no longer wanted |
| `profile disable` | profiles are disabled | none | their playbooks' links |
| `profile switch` | exactly the given profiles are enabled | those not already linked | those no longer wanted |
| `profile remove` | an enabled profile is deleted | none | its playbooks' links |

```text
$ # v1.3.0 adds skills/acme-audit/ and deletes skills/acme-review/
$ git checkout v1.3.0
$ aiplam update acme
Managed folder: ~ (user managed folder)
Updating playbook acme of profile 'default' (v1.3.0) from ~/Work/acme-ai-playbook
  - ~/.claude/skills/acme-review (broken link: its artifact no longer exists)
  + ~/.claude/skills/acme-audit -> ~/Work/acme-ai-playbook/skills/acme-audit
Proceed? [y/N] y
Updated acme (profile 'default').
```

- Links that stay the same are left alone: `profile switch` from one profile to another that registers the same
  playbook does not touch its links.
- Removing a link removes the folders this leaves empty, up to the managed folder.
- `aiplam status` shows what `update` would change, without changing anything.
- `aiplam update --all` updates every playbook at once: after a `git pull` that changed several playbooks, or in a git
  hook (see [Monorepos](#monorepos)).

### Confirming the changes

Every command in the table shows the links it would create and remove, as in the example above, and asks before
changing them:

- A single key answers, without Enter: `y` goes ahead; any other key, Enter included, or Ctrl+C cancels, and nothing
  is changed.
- `-y`, `--yes` makes the changes without asking.
- Without a terminal to ask in (scripts, git hooks, CI), or with the output redirected (where the changes and the
  question cannot be seen), the command refuses, and changes nothing, unless it is given `--yes`.
- A command with nothing to change never asks.
- On Windows, consoles ask: Windows Terminal, the old console, and Git Bash, in Windows Terminal or in its own window.
  A terminal that is not a Windows console, such as an older mintty, may not be seen as one: use `--yes` there.

## One owner per link

Every link belongs to a single playbook of a single profile, so that removing a playbook, or disabling a profile, never
removes a link that something else still needs. A command refuses to run, and changes nothing, when, afterwards:

- Two playbooks would link something at the same place, in the same profile or in profiles enabled together, even if
  both would link the same artifact;
- The same playbook (same name and playbook folder) would be registered in two enabled profiles whose target folders
  overlap: the same folder (however it is reached, through links or in another case), or one inside the other. With
  target folders apart, each profile links the playbook in its own (see
  [Several agents at once](concepts.md#several-agents-at-once));
- Something is already where a link must go: a file, a folder, or even a link to the same artifact that aiplam did not
  make for that playbook. The one exception is a link to a file that is skipped on Windows without developer mode
  (see [Windows without developer mode](#windows-without-developer-mode)): what is there is left alone, as nothing is
  created there. When a file or folder is in the way, the message says whether it is an identical copy of the
  artifact, which can be removed (as when moving from copied skills to aiplam), or differs from it. Comparing a folder
  ignores the files that file managers create in it (`.DS_Store`, `Thumbs.db`, `desktop.ini`).

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    tools["<b>profile</b> <code>default</code> <i>(enabled)</i><br>playbook <code>tools</code>: <code>skills/tools-git/</code>"] --> target["<code>.claude/skills/tools-git</code><br><b>refused</b>"]
    extras["<b>profile</b> <code>acme</code> <i>(being enabled)</i><br>playbook <code>extras</code>: <code>skills/tools-git/</code>"] --> target
```

`add`, `update`, `profile enable` and `profile switch` check this for everything that would be linked afterwards, and
report every collision at once.

Agents read a project's folders and the user-level folders together, so in a project, aiplam also compares the links
it would make with those of the enabled profiles of the user managed folder (when the home folder is managed):

- A link whose name is already linked in the matching user-level folder would make agents read the artifact twice:
  another clone of the same playbook, the same playbook at another version, or another playbook with an artifact of the
  same name. Agents differ in which of the two they use (some use the user-level one over the project's), so one
  would silently hide the other. The matching folder is the same folder under the home folder (`.claude/skills` and
  `~/.claude/skills`), or, for agents that use other folders there, the user folder of their template (`.github/skills`
  and `~/.copilot/skills`), however the user managed folder's profiles reach it (through folder links, or in another
  case);
- `add` refuses such a playbook, and changes nothing: use it only in the user managed folder, or only in the project;
- `update`, `profile enable` and `profile switch` warn about it, but go ahead (the user managed folder can get the
  playbook after the project, and the project's links must still be kept in step), and `status` reports it;
- Folders that agents do not read together are not compared (a skill in `.agents/skills` for Codex and in
  `~/.claude/skills` for Claude Code), and two projects can use the same playbook: each has its own folders.

## Finding the managed folder

Every command acts on one managed folder, found from the folder it starts from (the current folder, or the folder
given to `status` and `list`):

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TD
    start(["start folder"]) --> has{"has a <code>.aiplam</code> folder?"}
    has -- yes --> use["use it"]
    has -- no --> top{"is it the home folder,<br>or the file system root?"}
    top -- yes --> home["use the home folder, if it is managed<br>(if not, fail)"]
    top -- no --> up["go up to its parent folder,<br>and check again"]
    up --> has
```

- `--user` (`-u`) skips the search: the command uses the user managed folder, from anywhere.
- Folders above the home folder are never used from inside it.
- From a folder outside the home folder, the search goes up to the root of the file system, and then falls back to the
  home folder.
- The start folder is walked up as given, without resolving links: inside a linked artifact (such as
  `.claude/skills/acme-deploy`), the managed folder is the one above the link, not one in the playbook folder.
- Commands that change something start by naming the managed folder they act on (`Managed folder: ...`); `status` and
  `list` also say whether it is the user managed folder, and whether it is in a git repository.

```text
~/                                         user managed folder
├── .aiplam/
└── Work/
    ├── big-project/                       a project's managed folder: agent sessions start here
    │   ├── .aiplam/
    │   ├── .claude/skills/...
    │   └── module-a/                      commands run here use big-project's configuration
    └── small-project/                     not managed: commands run here use ~'s configuration
```

aiplam does not check what other managed folders link, nor which of them an agent reads: an agent started in
`big-project` usually reads both `big-project/.claude/skills` and `~/.claude/skills`.

## Sharing a project's configuration

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    subgraph shared ["committed: shared by everyone"]
        profiles["<code>.aiplam/#lt;profile#gt;.yaml</code>:<br><i>the profiles, with playbook<br>folders relative to the project</i>"]
        gitignore["<code>.gitignore</code>: <i>lines that keep<br>the links out of git</i>"]
    end
    subgraph own ["each machine's own:<br>never committed"]
        enabled["<code>.aiplam/.local/</code>:<br><i>the enabled profiles</i>"]
        links["<b>the links</b>, in the<br>target folders"]
    end
    playbooks["<b>the playbook folders</b>:<br><i>inside the project,<br>or cloned at the same<br>place next to it, at the<br>tag each one checks out</i>"]
    profiles -- name --> playbooks
    links -- lead to --> playbooks
```

- Playbook folders are stored relative to the managed folder, so a project's `.aiplam` folder can be committed and
  shared, as long as everyone keeps the playbooks at the same place relative to the project (on Windows, a playbook
  must be on the same drive as the managed folder). A shared configuration works best with playbooks inside the
  project itself (such as a monorepo's modules), or cloned at a fixed place next to it (`../acme-ai-playbook`),
  documented in the project's README with the tag to check out: the configuration does not say where to clone a
  playbook from, nor which version to use.
- **The links must never be committed.** They are specific to each machine: they lead to where each developer keeps
  the playbooks, a Windows clone cannot use links committed elsewhere, and on Windows, links to folders are junctions,
  which git does not store as links at all. Add them to the project's `.gitignore` (aiplam never changes it).
- When the managed folder is in a git repository, aiplam checks with git that its links are ignored. `status`, and
  `add`, `update`, `profile enable` and `profile switch` (for the links they create), warn about those that are not,
  with the exact lines to add, and list those already committed, to untrack with `git rm -r --cached`. These are
  warnings: `status` does not count them as problems. When git is not in the PATH (as when it only comes with an IDE),
  or fails, `status` warns that it cannot check them.

  ```text
  WARNING: 2 links that aiplam made are not ignored by git, so they could be committed; but links belong to each
  machine (they lead to where each one keeps its playbooks, and a Windows clone cannot use them). Add these lines to
  '~/Work/acme/webshop/.gitignore' (aiplam never changes it):
    /.claude/skills/acme-*
    /.claude/agents/acme-*
  ```

- Each line covers a playbook's links of one kind, present and future, through its format. But when that would also
  make git ignore something else in the target folder (the format is only `*`, or it matches something there that is
  not a playbook's link), the lines name each link instead.
- Which profiles are enabled is not shared: git ignores `.aiplam/.local`. After cloning a project with a shared
  configuration, no profile is enabled: `aiplam profile list` shows the profiles, and `aiplam profile enable` links the
  playbooks of those wanted.
- When a `git pull` changes an enabled profile, the links stay as they were and commands warn about it, until
  `aiplam profile enable <profile>` brings them in line with the change.

## Monorepos

In a repository with many modules, each module may have agent folders of its own (such as
`billing-backend/.agents/skills`), used when an agent is started in that module. With the repository's top folder as
the managed folder, aiplam can link the skills of the modules being worked on into the top folder's target folders,
registering each module as a playbook, and grouping related modules in profiles:

```bash
# all run from the monorepo's top folder, ~/Work/shop
aiplam init . --folder skills:.agents/skills --profile finance --profile discovery

# aiplam add <playbook name> <module folder> -p <profile> \
#     --folder <kind>:<module's subfolder>:<format>
aiplam add billing billing-backend -p finance --folder 'skills:.agents/skills:*'
aiplam add payments payments-gateway -p finance --folder 'skills:.agents/skills:*'
aiplam add search search-engine -p discovery --folder 'skills:.agents/skills:*'

# agents started at the top get the billing and payments skills
aiplam profile switch finance
# and now the search skills too
aiplam profile enable discovery
```

- The format `*` links every skill with its own name, so two modules with a skill of the same name cannot be enabled
  together (see [One owner per link](#one-owner-per-link)).
- Skills of the top folder's own are not touched, and the lines aiplam gives for `.gitignore` name each link, so that
  git does not ignore them either.
- Each developer enables the profiles wanted: committing `.aiplam` shares the profiles, not which ones are enabled.
- This selects which skills agents load, not which code they can reach: agents can still read and change every module.
- A `git pull` can add or remove skills in many modules at once: `aiplam update --all` brings every playbook's links in
  line. A `post-merge` and a `post-checkout` hook (`.git/hooks/post-merge`, `.git/hooks/post-checkout`) can run it
  after every pull or checkout:

  ```bash
  #!/bin/sh
  aiplam update --all --yes
  ```

## Editing the configuration by hand

The profile files are plain YAML (see [Configuration files](reference/configuration.md)), and can be edited. Editing a
file does not move any link: aiplam remembers each enabled profile as it was when it was enabled, or last changed by a
command. So, after editing the file of an enabled profile (or after a `git pull` that changes it):

```bash
# enable it again: only the links that differ are created or removed
aiplam profile enable default
```

- If the change cannot be applied (a collision, a missing playbook folder), everything stays as it was.
- Until then, every command warns that the profile has changed (`aiplam status` fails), `add`, `update` and `remove`
  refuse to act on it, and its links stay as they were. Changes in comments, in the order of things or in defaults
  written out do not count.
- The profile can be disabled (or left out by `profile switch`) all the same, even if its file is no longer valid, or
  is gone: the links removed are those it had.
- A profile renamed by hand (its file, and the name in it) is another profile: enable it and disable the old one at once
  with `aiplam profile switch`, naming every profile that must be enabled afterwards.
- `aiplam status` and `aiplam list` warn when a profile's target folders no longer match its agent template: set its
  agent to `custom` if the change is intended.

The file of the enabled profiles is not meant to be edited. If it is lost, no profile is enabled, and the links are left
in place. `aiplam status` reports such links: those in the target folders of any profile that are broken, or lead into
a registered playbook folder, but belong to no playbook of the enabled profiles. Remove them by hand: they get in the
way of the playbook's own links, even if you made them yourself.
