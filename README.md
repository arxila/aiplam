# aiplam: AI Playbook Manager

`aiplam` makes coding agents (Claude Code, GitHub Copilot, Cursor, Codex, Gemini CLI, ...) use the skills, subagents,
commands and rules of **AI playbooks**: git repositories of such artifacts, shared by a team or by a family of related
projects.

- Each developer keeps a local clone of each playbook, checked out at the tag (or commit) they want to use.
- `aiplam` links the artifacts of those clones into the folders that agents read them from (`.claude/skills`,
  `.github/agents`, ...).
- Agents follow the links, so they read the files straight from the clones.
- Updating a playbook is switching its clone to another tag and running `aiplam update`.

```text
   playbook folder (a git clone,                managed folder (here, the
   checked out at tag v1.2.0)                   home folder, ~)
  ┌────────────────────────────────┐           ┌─────────────────────────────────────┐
  │ ~/Workspace/acme-ai-playbook/  │           │  ~/.aiplam/  aiplam's configuration │
  │ ├── skills/                    │           │                                     │
  │ │   ├── acme-deploy/     ◄─────┼───────────┼─ ~/.claude/skills/acme-deploy       │
  │ │   └── acme-review/     ◄─────┼───────────┼─ ~/.claude/skills/acme-review       │
  │ └── subagents/                 │   links   │                                     │
  │     └── acme-reviewer.md ◄─────┼─ made by ─┼─ ~/.claude/agents/acme-reviewer.md  │
  │                                │  aiplam   │                                     │
  └────────────────────────────────┘           └─────────────────────────────────────┘
                                                                  ▲
                                                                  │ reads its skills
                                                                  │ and subagents
                                                           ┌──────┴──────┐
                                                           │ Claude Code │
                                                           └─────────────┘
```

Playbooks do not replace the artifacts that each repository brings itself, in its own agent folders: those stay
where they are, for what is specific to the repository (or to each of its modules). A playbook holds what is shared
beyond a single repository: across an organization, a team, or a family of related projects kept in separate
repositories. `aiplam` links its artifacts next to the repository's own, which it never touches, so that agent
sessions in the repository get both. (In a monorepo, the modules' own artifacts can be linked too: see
[Monorepos](#monorepos).)

`aiplam` never clones, fetches, pulls or switches a playbook's checkout: choosing versions is the developer's job. It
only creates and removes links, and the folders that hold them (see [Clean by design](#clean-by-design)).

**Contents:**

- [Install](#install) and [Quick start](#quick-start)
- [Concepts](#concepts): artifacts, playbooks, target folders, agents, profiles, managed folders
- [How it works](#how-it-works): linking, Windows, keeping links in step (and confirming changes), collisions, finding
  the managed folder, sharing, monorepos, editing by hand
- [Agents in detail](#agents-in-detail): the formats each agent reads, and guidelines (`AGENTS.md` and the like)
- [Clean by design](#clean-by-design)
- [Reference](#reference): commands, configuration files, colors, exit codes

## Install

`aiplam` is a single executable with no dependencies, for macOS, Linux and Windows. `git` is optional: without it,
playbook versions are shown as `unknown`.

**macOS and Linux**, with [Homebrew](https://brew.sh):

```bash
brew install arxila/tap/aiplam
```

**Windows**, with the install script, in PowerShell (no administrator rights needed):

```powershell
irm https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1 | iex
```

- It installs `aiplam.exe` in `%LOCALAPPDATA%\Programs\aiplam`, adds that folder to your `PATH`, and lists aiplam in
  Settings > Apps > Installed apps, from where it can be uninstalled.
- Before installing anything, it checks the release's signature with the Arxila release key, and the archive's
  checksum (see [Verifying downloads](SECURITY.md#verifying-downloads)). That needs `gpg`, which
  [Git for Windows](https://gitforwindows.org) includes, as does [Gpg4win](https://gpg4win.org): without it, the
  script refuses, unless it is given `-SkipSignature` (then it checks only the checksum, and says so).
- Run again, it upgrades aiplam to the latest release, or says it is up to date.
- It never touches a copy of aiplam outside its folder. If aiplam is also installed with
  [winget](https://learn.microsoft.com/windows/package-manager/winget/) (a package is on its way), it says so, with
  that copy's version and folder, and recommends keeping only winget's when that is the same version or newer. It
  also says which copy `aiplam` runs when another one comes first in your `PATH`.

With options, the script runs as a script block:

```powershell
$url = 'https://github.com/arxila/aiplam/releases/latest/download/aiplam-install.ps1'
& ([scriptblock]::Create((irm $url))) -Uninstall
```

- `-Version X.Y.Z` installs that version instead of the latest (also an older one).
- `-From <folder>` installs from a folder holding a release's zip, `SHA256SUMS` and `SHA256SUMS.asc`, without the
  network.
- `-Uninstall` removes what the script installed: `aiplam.exe`, the `PATH` entry and the entry in Installed apps.
- `-SkipSignature` checks only the archive's checksum, when `gpg` is not available.

Where `irm | iex` is not allowed, download `aiplam-install.ps1` from the
[releases](https://github.com/arxila/aiplam/releases) (it is listed in the signed `SHA256SUMS`, like the archives),
and run it as a file: `powershell -ExecutionPolicy Bypass -File .\aiplam-install.ps1`.

Check that it works (new terminal):

```bash
aiplam --version
```

To upgrade it later: `brew upgrade aiplam`; on Windows, run the install command again.

**Important**: on Windows, skills (folders) are linked without any special rights, but subagents, commands and rules
(usually files) need developer mode or administrator rights: see [Windows without developer
mode](#windows-without-developer-mode).

Other ways to install it:

- **From the [releases](https://github.com/arxila/aiplam/releases):** download the archive for your system, and put
  `aiplam` (or `aiplam.exe`) in your `PATH`; on Windows, the script's folder, `%LOCALAPPDATA%\Programs\aiplam`, needs
  no administrator rights; add it to your `PATH` in Settings > System > About > Advanced system settings >
  Environment Variables. `SHA256SUMS` holds the archives' checksums, signed in `SHA256SUMS.asc`
  (see [Verifying downloads](SECURITY.md#verifying-downloads)). On macOS, the executable is not signed with an Apple
  certificate, so a copy downloaded with a browser is blocked: remove the mark from the archive before extracting it,
  with `xattr -d com.apple.quarantine aiplam-*.tar.gz`.
- **With Go 1.26 or later:** `go install arxila.io/aiplam/cmd/aiplam@latest` builds it into `$(go env GOPATH)/bin`.
- **From a clone of this repository:**

  ```bash
  make build      # ./aiplam for this machine
  make dist       # in dist/: aiplam-<version>-<os>-<arch>.tar.gz (.zip for Windows), SHA256SUMS and its signature
  ```

  Signing `SHA256SUMS` needs the Arxila release key: without it, run `make SIGN_KEY= dist` for an unsigned build.
  `make dist` also needs `tar`, `gzip`, `zip`, `unzip` and `python3` (to check the archives' headers), and checks
  that they are there before deleting an earlier build.

## Quick start

To try aiplam without a playbook of your own, use the example playbooks of this repository, in a new folder that
works as a project (everything stays in `~/aiplam-try`; remove it when done):

```bash
git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam      # for its example playbooks
mkdir ~/aiplam-try/project
cd ~/aiplam-try/project
aiplam init . --agent claude                        # make this folder a managed folder, for Claude Code
aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook
aiplam list                                         # its skills, command and rule, linked into .claude
aiplam status                                       # anything that needs attention
aiplam remove aiplam-lettuce                        # its links are removed, and the empty folders
```

[testdata/README.md](testdata/README.md) describes the other example playbooks, and what each one shows.

With a real playbook, for every session of Claude Code (in the home folder):

```bash
aiplam init --user --agent claude                   # make ~ a managed folder, with a profile for Claude Code
cd ~/Workspace/acme-ai-playbook
git checkout v1.2.0                                 # choose the playbook's version
aiplam add acme .                                   # register it as 'acme', and link its acme-* artifacts
aiplam list                                         # what is linked, and from where
git checkout v1.3.0                                 # later: another version...
aiplam update                                       # ...and its new or removed artifacts are linked or unlinked
```

In a project that is a git repository, the links aiplam makes must not be committed: aiplam warns about any that
git does not ignore, with the lines to add to `.gitignore` (see [Sharing a project's
configuration](#sharing-a-projects-configuration)).

`aiplam add` shows what it finds and the links it would make, and asks before making them:

```text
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

## Concepts

At a glance:

- **Artifact**: a file or folder an agent reads: a skill (a folder with a `SKILL.md`), a subagent, a command, a rule...
- **Artifact kind** (or just **kind**): a type of artifact, by name: `skills`, `subagents`, `commands`, `rules`, or
  any other name.
- **Playbook**: a folder (usually a git clone) holding artifacts, usually in one subfolder per kind.
- **Target folder**: a folder where an agent reads the artifacts of a kind, such as `.claude/skills`; aiplam links
  the artifacts there.
- **Agent template**: the set of target folders of a known agent, ready to be used as a template for a profile's
  target folders (`--agent claude`).
- **Profile**: a working scope: a set of target folders and the playbooks to link into them. Only the playbooks of
  **enabled** profiles are linked.
- **Managed folder**: a folder whose target folders aiplam manages: the home folder, or a folder where agent sessions
  start (such as a project's top folder). Its `.aiplam` folder holds the profiles.

```text
 managed folder ── holds ──► profiles ── each has ──► target folders, one per kind (where to link)
                                 │
                                 └────── each has ──► playbooks (what to link): their artifacts, by kind
```

### Artifacts and kinds

- An **artifact** is an entry, a file or a folder, that an agent reads. aiplam links it as is, under its own name: a
  skill's whole folder is linked, with every file in it.
- Artifacts are grouped by **kind**. A kind is only a name, which joins two things:
  - the playbook's subfolder holding the artifacts of the kind (by default, named like the kind: `skills/`);
  - the target folder they are linked into (such as `.claude/skills`).
- Kinds are any names (`skills`, `subagents`, `my-prompts`, ...). aiplam only treats `skills` specially, to show the
  versions skills declare.

### Playbooks

A **playbook** is a folder, usually a git clone, holding agent artifacts. It has no manifest: it is given a **name**
when it is registered (`aiplam add acme <folder>`), and, for each kind, its artifacts are the files and folders
directly inside its **subfolder** for the kind whose names match the kind's **format**. A matching file is linked; a
matching folder is linked as a whole, with everything inside it:

- by default, the subfolder is named like the kind (`skills/`, `subagents/`, ...), and the format is `<name>-*`;
- `aiplam add --folder <kind>:<subfolder>[:<format>]` (`-f`) sets another subfolder (`.` for the playbook folder
  itself) and format, in which `*` matches any characters (`-f subagents:agents:*.agent.md`, `-f 'skills:.:*'`);
- hidden entries (named `.*`) are never artifacts, whatever the format, and neither are entries whose names have
  control characters (such as line breaks);
- aiplam does not check what an entry holds: a folder without a `SKILL.md` that matches the format is linked too.

```text
acme-ai-playbook/                    registered with: aiplam add acme ~/Workspace/acme-ai-playbook
├── README.md                        not in a kind's subfolder: not an artifact
├── skills/                          kind skills: entries named acme-*
│   ├── acme-review/                 an artifact: the whole folder is linked
│   │   ├── SKILL.md
│   │   └── checklist.md
│   ├── acme-deploy/                 an artifact
│   │   └── SKILL.md
│   ├── .acme-draft/                 hidden: never an artifact
│   └── other-tool/                  not named acme-*: not an artifact of this playbook
├── subagents/                       kind subagents: entries named acme-*
│   └── acme-reviewer.md             an artifact
└── rules/                           kind rules: entries named acme-*
    └── acme-style.md                an artifact
```

- **Why a prefix.** The default format, `<name>-*`, lets several playbooks be linked side by side into the same target
  folders without clashing: `acme-*` next to `tools-*`.
- **Missing subfolders are fine.** A playbook does not need a subfolder for every kind: once a subfolder appears, what
  it holds is linked the next time the playbook is updated or its profile enabled.
- **Several formats side by side.** A playbook meant for several agents can hold the same artifact in several formats
  (`acme-reviewer.md` and `acme-reviewer.agent.md`); each registration picks its own with a format (see [Formats agents
  read](#formats-agents-read)).
- **Ids.** The same name can be registered from several playbook folders, as long as the last segments of their paths
  differ. Their **ids** are then `<name>@<last folder segment>` (`acme@acme-ai-playbook`); otherwise the id is the name.

**Versions.** A playbook's version is whatever is checked out: the tags of its current commit, or else its branch.

- Changes to existing artifacts are seen at once, as the links point into the clone.
- `aiplam update` is only needed to link the artifacts a version adds, and unlink those it removes.
- Skills can also declare their own version, in the frontmatter of their `SKILL.md`, as the Agent Skills specification
  suggests (`metadata.version: "2.1"`). `aiplam list` shows it, for information only: agents ignore it.

### Target folders

A **target folder** is a folder where aiplam links the artifacts of a kind, and where agents read them:

- it is relative to the managed folder: `.claude/skills` in the home folder is `~/.claude/skills`;
- it never leaves the managed folder: `..` is never allowed, nor a link on its way that leads elsewhere (see [Clean by
  design](#clean-by-design)). The only exception is `%APPDATA%`, which a target folder of the user managed folder can
  start with, on Windows;
- aiplam only manages the links in it that belong to its playbooks: anything else there (settings, artifacts added by
  hand) is left alone;
- it is created when the first artifact is linked there, and removed again when unlinking leaves it empty (with its
  empty parents, such as `.claude`, up to the managed folder);
- it is a folder of its own: no two target folders of a profile can be the same folder, or one inside the other,
  however they are written (through links, or in another case on disks that ignore it);
- a custom profile can have several target folders for a kind, and links each of its artifacts into all of them (see
  [Several agents at once](#several-agents-at-once)).

### Supported agents

Each agent reads its artifacts from a set of folders, some of its own (`.claude/skills`) and some shared with other
agents (`.agents/skills`), which can differ between a project and the home folder. **Agent templates** hold them, so
that `--agent <template>` fills in a profile's target folders:

| Template | Agent | Kinds, in a project (and in the home folder) |
|---|---|---|
| `standard` | any agent reading `.agents` | skills in `.agents/skills` |
| `claude` | Claude Code | skills, subagents, commands, rules in `.claude/...` |
| `copilot` | GitHub Copilot | skills, subagents, instructions in `.github/...` (`~/.copilot/...`); prompts |
| `cursor` | Cursor | skills, subagents, commands in `.cursor/...`; rules |
| `codex` | OpenAI Codex | skills in `.agents/skills`; subagents in `.codex/agents` |
| `gemini` | Gemini CLI | skills, subagents, commands in `.gemini/...` |
| `junie` | JetBrains Junie | skills, subagents, commands in `.junie/...`; rules |
| `opencode` | OpenCode | skills, subagents, commands in `.opencode/...` (`~/.config/opencode/...`) |
| `devin` | Devin (formerly Windsurf) | skills, subagents in `.devin/...` (`~/.config/devin/...`); rules in `.devin/rules` |

- Copilot's prompts and the rules of Cursor and Junie are read in projects only, so these templates have no target
  folder for them in the home folder.
- In the home folder on Windows, Devin's skills and subagents are in `%APPDATA%\devin\...`.
- Every template but `standard` and `claude` has a `:standard` variant (`junie:standard`, ...) that links skills into
  the cross-agent `.agents/skills` instead, which these agents read too.
- `aiplam profile --help` lists every template with its exact target folders.
- A template only fills in the target folders when a profile is created: the profile then works as if they had been
  given by hand (`--folder skills:.agents/skills,...`).

### Profiles

A **profile** is a working scope: the playbooks used together, such as those of a client, a team or a kind of work.
Each is kept in its own file, `.aiplam/<profile>.yaml`, with:

- its **target folders**: for each kind, where its artifacts are linked;
- its **agent**: the template its target folders were taken from, or `custom` when they were given by hand. aiplam
  only uses it to warn when the target folders no longer match the template;
- its registered **playbooks**, with the subfolders and formats given for them.

Only the playbooks of the **enabled** profiles are linked, so moving from one scope to another is enabling and
disabling profiles. Any number of profiles can be enabled at once, combining their scopes:

```text
 .aiplam/
 ├── .local/              enabled-profiles.yaml: default and acme (git ignores this folder)
 ├── default.yaml         agent: claude   playbooks: team-common, arxila     enabled: always needed
 ├── acme.yaml            agent: claude   playbooks: acme                    enabled: working for client Acme now
 └── initech.yaml         agent: custom   playbooks: initech, initech-data   disabled: back to it next month
```

```bash
aiplam profile switch default,initech    # next month: unlink acme's playbooks, link initech's
```

- `init` creates the first profiles (`default`, unless others are named with `--profile`) and enables them;
  `profile add` creates more, not enabled.
- No command changes a profile's target folders or agent: edit its file and enable the profile again (see
  [Editing the configuration by hand](#editing-the-configuration-by-hand)), or remove it and create it again.
- Which profiles are enabled belongs to each copy of the managed folder: git ignores it, even when the profiles are
  committed.

#### Several agents at once

To use several agents in the same managed folder, give each its own profile, from its template, and register the
playbooks in all of them: the same playbook can be in several enabled profiles, as long as their target folders do not
overlap (two templates that share a folder, such as `junie:standard` and `codex` with `.agents/skills`, cannot hold the
same playbook enabled together).

```bash
aiplam init . --agent claude --profile claude                # Claude Code: .claude/skills, .claude/agents...
aiplam profile add junie --agent junie:standard              # Junie: .agents/skills, .junie/agents...
aiplam profile enable junie
aiplam add acme ../acme-ai-playbook --profile claude,junie   # linked for both
aiplam update acme --profile claude,junie
```

With more than one profile enabled, `add`, `update` and `remove` need `--profile` (`update --all` does not).

When the agents read the same files, a single custom profile can serve them all instead, with several target folders
for a kind: each artifact is linked into all of them, and playbooks are registered once. For Claude Code and Junie,
which read skills, subagents, commands and rules in the same formats:

```bash
aiplam init . --folder skills:.claude/skills,skills:.agents/skills,subagents:.claude/agents,subagents:.junie/agents \
  --folder commands:.claude/commands,commands:.junie/commands,rules:.claude/rules,rules:.junie/rules
aiplam add acme ../acme-ai-playbook                          # linked for both
```

```yaml
targets:
  skills: [.claude/skills, .agents/skills]
  subagents: [.claude/agents, .junie/agents]
  commands: [.claude/commands, .junie/commands]
  rules: [.claude/rules, .junie/rules]
```

Agents that read another format for a kind (such as Copilot's `*.agent.md` subagents, or Codex's `*.toml`) need a
profile of their own, with the formats given for its playbooks (see [Formats agents read](#formats-agents-read)). Or,
in the same custom profile, a kind of their own: kinds are only names, so `claude-agents` and `codex-agents` can take
their artifacts from the same playbook subfolder, each with its format. Only custom profiles can have several folders
for a kind: a profile made from a template keeps that template's folders.

```bash
aiplam init --user --folder skills:.claude/skills,skills:.agents/skills \
  --folder claude-agents:.claude/agents,codex-agents:.codex/agents
aiplam add my ~/Workspace/my-playbook -f 'claude-agents:subagents:my-*.md' -f 'codex-agents:subagents:my-*.toml'
```

### Managed folders

A **managed folder** is a folder with a `.aiplam` folder (the **aiplam configuration folder**):

- the **user managed folder** is the home folder, once it has a `.aiplam` folder: its target folders are those that
  agents read in every session, whatever the project (`~/.claude/skills`, ...);
- a project's managed folder is usually its top folder, where agent sessions start: its target folders are those that
  agents read in that project only (`<project>/.claude/skills`, ...);
- each managed folder is independent: it has its own profiles, playbooks and links. But agents read the user-level
  folders and the project's together, so a project cannot link what the user managed folder already links for the
  same agent (see [One owner per link](#one-owner-per-link)).

This is a home folder after `aiplam init --user --agent claude` and `aiplam add acme ~/Workspace/acme-ai-playbook`:

```text
~/                                         the user managed folder
├── .aiplam/                               aiplam's configuration (agents never read it)
│   ├── .local/enabled-profiles.yaml       the enabled profiles: default
│   └── default.yaml                       agent: claude; targets: skills: .claude/skills, ...; playbooks: acme
├── .claude/                               Claude Code reads it
│   ├── settings.json                      not aiplam's: left alone
│   ├── skills/                            target folder of kind skills
│   │   ├── acme-deploy   ─── link ───►    ~/Workspace/acme-ai-playbook/skills/acme-deploy/
│   │   ├── acme-review   ─── link ───►    ~/Workspace/acme-ai-playbook/skills/acme-review/
│   │   └── my-own-skill/                  added by hand: left alone
│   ├── agents/                            target folder of kind subagents
│   │   └── acme-reviewer.md ── link ──►   ~/Workspace/acme-ai-playbook/subagents/acme-reviewer.md
│   └── rules/                             target folder of kind rules
│       └── acme-style.md ─── link ───►    ~/Workspace/acme-ai-playbook/rules/acme-style.md
└── Workspace/
    └── acme-ai-playbook/                  the playbook folder (a git clone)
```

## How it works

### Linking artifacts

For each playbook of each enabled profile, and for each kind of the profile's target folders, aiplam links every
artifact into the target folder:

```text
           profile 'default'                       playbook 'acme'
  ┌──────────────────────────────────┐   ┌──────────────────────────────────┐
  │ kind skills:                     │   │ subfolder for skills:  skills/   │
  │   target folder: .claude/skills  │   │ format for skills:     acme-*    │
  └─────────────────┬────────────────┘   └─────────────────┬────────────────┘
                    │                                      │
                    ▼                                      ▼
 <managed folder>/.claude/skills/<entry>  ── link ──►  <playbook folder>/skills/<entry>
                              (for each <entry> matching acme-*)
```

- A link has the artifact's own name: `.claude/skills/acme-deploy` leads to `skills/acme-deploy`.
- Links are relative symbolic links on Linux and macOS. On Windows, links to folders (skills) are directory junctions,
  and links to files (subagents, rules) are symbolic links, which need developer mode or administrator rights (see
  [Windows without developer mode](#windows-without-developer-mode)). Junctions cannot lead to network shares, so
  links to folders on a network share (a `\\server\share` path, or a mapped network drive) are symbolic links too,
  and need the same rights.
- Artifacts never come from outside the playbook folder, not even through links inside it.
- Playbooks of profiles that are not enabled are registered, but not linked.

### Windows without developer mode

On Windows, links to files need developer mode or administrator rights, which many users do not have. Without them,
aiplam links what it can and skips the rest:

- folders (skills) are always linked: directory junctions need no rights (except folders on a network share, whose
  links are symbolic links: those fail without the rights, and the command changes nothing);
- files (subagents, commands, rules, instructions) are **skipped**, with a warning listing them, and everything else
  is linked: `add` still registers the playbook, and `profile enable` still enables the profile;
- `aiplam status` lists them too, but does not count them as problems, so it can still succeed;
- `aiplam list` ends by saying how many artifacts are not linked for this reason;
- links to files made earlier, when the rights were available, are still removed when needed (that needs no rights);
- once developer mode is turned on (or administrator rights are available), `aiplam status` shows which
  `aiplam update` commands link what was skipped.

```text
WARNING: 2 artifact(s) were not linked, as they are files and, on Windows, links to files need developer mode or
administrator rights; once you have either, 'aiplam status' shows what to update to link them:
  acme-ship.md (commands) of playbook acme (profile 'default') -> ~/Workspace/acme-ai-playbook/commands/acme-ship.md
  acme-style.md (rules) of playbook acme (profile 'default') -> ~/Workspace/acme-ai-playbook/rules/acme-style.md
```

Agents do not see the skipped artifacts. Collisions between playbooks over a skipped artifact are still refused (they
are in the configuration), but a file that is already where a skipped link would go is left alone, as nothing is
created there.

### Keeping links in step

aiplam does not watch anything: links change only when an aiplam command runs. Each command that changes links
computes the links that should exist afterwards, compares them with the links on disk, and creates and removes the
difference:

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
$ git checkout v1.3.0              # v1.3.0 adds skills/acme-audit/ and deletes skills/acme-review/
$ aiplam update acme
Managed folder: ~ (user managed folder)
Updating playbook acme of profile 'default' (v1.3.0) from ~/Workspace/acme-ai-playbook
  - ~/.claude/skills/acme-review (broken link: its artifact no longer exists)
  + ~/.claude/skills/acme-audit -> ~/Workspace/acme-ai-playbook/skills/acme-audit
Proceed? [y/N] y
Updated acme (profile 'default').
```

- Links that stay the same are left alone: `profile switch` from one profile to another that registers the same
  playbook does not touch its links.
- Removing a link removes the folders this leaves empty, up to the managed folder.
- `aiplam status` shows what `update` would change, without changing anything.
- `aiplam update --all` updates every playbook at once: after a `git pull` that changed several playbooks, or in a git
  hook (see [Monorepos](#monorepos)).

#### Confirming the changes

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

### One owner per link

Every link belongs to a single playbook of a single profile, so that removing a playbook, or disabling a profile, never
removes a link that something else still needs. A command refuses to run, and changes nothing, when, afterwards:

- two playbooks would link something at the same place, in the same profile or in profiles enabled together, even if
  both would link the same artifact;
- the same playbook (same name and playbook folder) would be registered in two enabled profiles whose target folders
  overlap: the same folder (however it is reached, through links or in another case), or one inside the other. With
  target folders apart, each profile links the playbook in its own (see
  [Several agents at once](#several-agents-at-once));
- something is already where a link must go: a file, a folder, or even a link to the same artifact that aiplam did not
  make for that playbook. The one exception is a link to a file that is skipped on Windows without developer mode
  (see [Windows without developer mode](#windows-without-developer-mode)): what is there is left alone, as nothing is
  created there. When a file or folder is in the way, the message says whether it is an identical copy of the
  artifact, which can be removed (as when moving from copied skills to aiplam), or differs from it. Comparing a folder
  ignores the files that file managers create in it (`.DS_Store`, `Thumbs.db`, `desktop.ini`).

```text
  profile 'default' (enabled)        playbook tools:  skills/tools-git/  ─┐
                                                                          ├─► .claude/skills/tools-git  refused
  profile 'acme' (being enabled)     playbook extras: skills/tools-git/  ─┘
```

`add`, `update`, `profile enable` and `profile switch` check this for everything that would be linked afterwards, and
report every collision at once.

Agents read a project's folders and the user-level folders together, so in a project, aiplam also compares the links
it would make with those of the enabled profiles of the user managed folder (when the home folder is managed):

- a link whose name is already linked in the matching user-level folder would make agents read the artifact twice:
  another clone of the same playbook, the same playbook at another version, or another playbook with an artifact of the
  same name. The matching folder is the same folder under the home folder (`.claude/skills` and `~/.claude/skills`),
  or, for agents that use other folders there, the user folder of their template (`.github/skills` and
  `~/.copilot/skills`), however the user managed folder's profiles reach it (through folder links, or in another case);
- `add` refuses such a playbook, and changes nothing: use it only in the user managed folder, or only in the project;
- `update`, `profile enable` and `profile switch` warn about it, but go ahead (the user managed folder can get the
  playbook after the project, and the project's links must still be kept in step), and `status` reports it;
- folders that agents do not read together are not compared (a skill in `.agents/skills` for Codex and in
  `~/.claude/skills` for Claude Code), and two projects can use the same playbook: each has its own folders.

### Finding the managed folder

Every command acts on one managed folder, found from the folder it starts from (the current folder, or the folder
given to `status` and `list`):

```text
          start folder
               │
               ▼
  ┌──────────────────────────┐   yes
  │ has a .aiplam folder?    ├────────►  use it
  └────────────┬─────────────┘
               │ no
               ▼
  ┌──────────────────────────┐   yes
  │ is it the home folder,   ├────────►  use the home folder, if it is managed (if not, fail)
  │ or the file system root? │
  └────────────┬─────────────┘
               │ no
               ▼
      go up to its parent folder, and check again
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
└── Workspace/
    ├── big-project/                       a project's managed folder: agent sessions start here
    │   ├── .aiplam/
    │   ├── .claude/skills/...
    │   └── module-a/                      commands run here use big-project's configuration
    └── small-project/                     not managed: commands run here use ~'s configuration
```

aiplam does not check what other managed folders link, nor which of them an agent reads: an agent started in
`big-project` usually reads both `big-project/.claude/skills` and `~/.claude/skills`.

### Sharing a project's configuration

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
  '~/Workspace/acme/webshop/.gitignore' (aiplam never changes it):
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

### Monorepos

In a repository with many modules, each module may have agent folders of its own (such as
`billing-backend/.agents/skills`), used when an agent is started in that module. With the repository's top folder as
the managed folder, aiplam can link the skills of the modules being worked on into the top folder's target folders,
registering each module as a playbook, and grouping related modules in profiles:

```bash
# all run from the monorepo's top folder, ~/Workspace/shop
aiplam init . --folder skills:.agents/skills --profile finance --profile discovery

# aiplam add <playbook name> <module folder> -p <profile> --folder <kind>:<module's subfolder>:<format>
aiplam add billing billing-backend -p finance --folder 'skills:.agents/skills:*'
aiplam add payments payments-gateway -p finance --folder 'skills:.agents/skills:*'
aiplam add search search-engine -p discovery --folder 'skills:.agents/skills:*'

aiplam profile switch finance      # agents started at the top get the billing and payments skills
aiplam profile enable discovery    # and now the search skills too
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

### Editing the configuration by hand

The profile files are plain YAML (see [Configuration files](#configuration-files)), and can be edited. Editing a file
does not move any link: aiplam remembers each enabled profile as it was when it was enabled, or last changed by a
command. So, after editing the file of an enabled profile (or after a `git pull` that changes it):

```bash
aiplam profile enable default     # enable it again: only the links that differ are created or removed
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

## Agents in detail

### Formats agents read

Templates only give target folders: which entries of a playbook are linked is decided by the formats it is registered
with. When a playbook holds artifacts for several agents side by side, or files an agent would misread, give each kind
a format matching the files the agent reads:

| Agent | Subagents | Commands | Prompts | Rules | Instructions |
|---|---|---|---|---|---|
| Claude Code | `*.md` | `*.md` | | `*.md` | |
| GitHub Copilot | `*.agent.md` | | `*.prompt.md` | | `*.instructions.md` |
| Cursor | `*.md` | `*.md` | | `*.mdc` | |
| OpenAI Codex | `*.toml` | | | | |
| Gemini CLI | `*.md` | `*.toml` | | | |
| JetBrains Junie | `*.md` | `*.md` | | `*.md` | |
| OpenCode | `*.md` | `*.md` | | | |
| Devin | `*.md` | | | `*.md` | |

- Skills are folders holding a `SKILL.md`, for every agent.
- Formats are plain patterns: `*.md` also matches `acme-reviewer.agent.md`. A playbook that holds both should keep them
  in different subfolders, or name its files so that one format cannot match the other's (`acme-*.claude.md` and
  `acme-*.agent.md`).

```text
acme-ai-playbook/subagents/
├── acme-reviewer.md             Claude Code, Cursor, Gemini CLI, Junie, OpenCode, Devin
├── acme-reviewer.agent.md       GitHub Copilot
└── acme-reviewer.toml           OpenAI Codex
```

For example, for Copilot:

```bash
aiplam add acme ~/Workspace/acme-ai-playbook -f 'subagents:subagents:acme-*.agent.md' \
    -f 'instructions:instructions:acme-*.instructions.md'
```

### Guidelines: `AGENTS.md`, `CLAUDE.md` and the like

Agents also read a main instructions file: `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`...
aiplam does not link or edit those files:

- each has a fixed name, so there can be only one per folder: several playbooks could not each provide one;
- it would collide with the one the user (or the project) already has.

Instead, a playbook provides its guidelines as **rules** or **instructions**: files named after the playbook like any
other artifact (`acme-guidelines.md`), which agents load besides the main instructions file:

```text
 .claude/
 ├── CLAUDE.md                     the user's own: aiplam never touches it
 └── rules/                        Claude Code reads the files here, besides CLAUDE.md
     ├── acme-guidelines.md   ──►  ~/Workspace/acme-ai-playbook/rules/acme-guidelines.md
     ├── tools-guidelines.md  ──►  ~/Workspace/tools-ai-playbook/rules/tools-guidelines.md
     └── my-rules.md               the user's own: left alone
```

Where each agent's template links such files, and what they need to be loaded always (rather than only for some files
or when the agent finds them relevant), according to each agent's documentation:

| Agent | Format | Target folder | Loaded always when |
|---|---|---|---|
| Claude Code | `*.md` | `.claude/rules`, `~/.claude/rules` | its frontmatter has no `paths:` |
| Copilot | `*.instructions.md` | `.github/instructions`, `~/.copilot/instructions` | frontmatter `applyTo: "**"` |
| Cursor | `*.mdc` | `.cursor/rules` | its frontmatter has `alwaysApply: true` |
| Junie | `*.md` | `.junie/rules` | the project has no `.junie/AGENTS.md` |
| Devin | `*.md` | `.devin/rules`, `~/.devin/rules` | its frontmatter has `trigger: always_on` |

- Codex, Gemini CLI and OpenCode read guidelines only from their main instructions file, so aiplam cannot link
  guidelines for them, nor for profiles made with the `standard` template, which has no rules folder.
- Nor can it in the home folder for Cursor and Junie, which read such files in projects only.
- A later version may manage a marked block of its own inside the main instructions files, leaving the rest of them
  untouched.

## Clean by design

- **Only links.** aiplam only creates and removes links. It never deletes a real file, nor a folder that holds
  anything: it only removes the folders its unlinking leaves empty, up to the managed folder (or `%APPDATA%`). It never
  touches a playbook's content.
- **Only its own links.** It only removes links that belong to a registered playbook: they lead into its subfolder for
  the kind, and their names match its format.
- **All or nothing.** Commands that change links check everything first: if anything collides (see [One owner per
  link](#one-owner-per-link)), nothing is changed and every problem is reported. If creating or removing a link fails
  midway, the changes already made are undone. The one exception is decided before anything changes: links to files
  that Windows does not allow (see [Windows without developer mode](#windows-without-developer-mode)) are skipped.
- **Only inside the managed folder.** Target folders, and the `.aiplam` folder, must lead inside the managed folder (or
  `%APPDATA%`), also when a folder on their way is a link: one linked elsewhere, such as `~/.claude` linked to a
  dotfiles folder outside the home folder, is refused, naming where it leads. Links leading inside it work as usual.
- **Repeatable.** Every command can be run again. `status` and `list` change nothing.
- **One at a time.** Commands that change a managed folder run one at a time: while one runs, others on the same
  managed folder fail (`status` and `list` still work). Interrupting one (Ctrl+C) takes effect once it has finished its
  changes, which takes milliseconds, so that links and configuration never disagree; at the question before the
  changes, it cancels at once.

aiplam is not a security tool: it does not check what a playbook contains, and agents act on the skills, subagents
and rules it links. Link only playbooks you trust.

## Reference

### Commands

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

**Common options:**

- `-u`, `--user`: use the user managed folder, wherever the command is run.
- `-p`, `--profile P,...`: for `add`, `update` and `remove`, the profiles to act on, enabled or not. It can be left out
  when exactly one profile is enabled (and always with `update --all`). For `init`, the names of the first profiles.
- `-y`, `--yes`: for `add`, `update`, `remove` and `profile`, make the changes to links without asking (see [Confirming
  the changes](#confirming-the-changes)); needed without a terminal, or with the output redirected.
- `-h`, `--help`: the command's help.
- Options that take lists accept repeated options or comma-separated values; quote values holding commas or colons
  (`--folder 'skills:"my, folder"'`). `--` ends the options.

**`aiplam init <folder> | --user`** makes a folder a managed folder:

- creates its `.aiplam` folder, and its first profiles (`default`, or those given with `--profile`), all with the same
  target folders, enabled;
- `-a`, `--agent A`: take the target folders from an agent template (`claude`, `junie:standard`, ...);
- `-f`, `--folder K:F,...`: or give them by hand, as `<kind>:<target folder>` (`skills:.agents/skills`). A kind
  given more than once gets several target folders, and its artifacts are linked into each
  (`-f skills:.claude/skills,skills:.agents/skills`: see [Several agents at once](#several-agents-at-once)). No two
  target folders can be the same folder, or one inside the other, even through a link;
- when the folder is in a git repository, it notes that the links must be ignored by git (see [Sharing a project's
  configuration](#sharing-a-projects-configuration)).

**`aiplam status [<folder> | --user]`** shows the managed folder and its enabled profiles, and reports everything
that needs attention, exiting with 1 if there is anything:

- problems in the configuration files, and missing playbook folders;
- enabled profiles whose files have changed since they were enabled (`profile enable` brings their links up to date);
- the links `update` would create or remove, or why it would refuse to;
- in a project, links that would duplicate those of the user managed folder (see [One owner per
  link](#one-owner-per-link));
- links left behind (see [Editing the configuration by hand](#editing-the-configuration-by-hand)), and links or target
  folders that cannot be read;
- target folders, or playbook subfolders, that are files instead of folders;
- without counting them, the artifacts that cannot be linked on Windows without developer mode, and the links that
  git does not ignore (with the lines to add to `.gitignore`).

**`aiplam list [<folder> | --user]`** lists the links of the enabled profiles, by profile and kind, with the playbook
and version of each, the version a skill declares, and broken links:

```text
Profile default (agent claude)
  skills (~/.claude/skills):
    acme-deploy  playbook acme (v1.2.0), skill version 2.1
    acme-review  playbook acme (v1.2.0)
  subagents (~/.claude/agents):
    acme-reviewer.md  playbook acme (v1.2.0)
```

**`aiplam add <name> <playbookfolder>`** registers a playbook in profiles and, in those that are enabled, links its
artifacts:

- `-f`, `--folder K:S[:F],...`: the subfolder `S` and format `F` of kind `K` (defaults: `K` and `<name>-*`). `S` is
  `.` for the playbook folder itself; `K` must be a kind of every profile given. When `K` has several target folders,
  its artifacts are linked into all of them;
- `-p`, `--profile P,...`: the profiles to register it in.

**`aiplam update [<selector>]`** links a playbook's new artifacts and unlinks those that no longer exist, in each
profile given (or the only enabled one). Without a selector, it updates the playbook registered for the current folder.
With `-A`, `--all`, it updates every playbook of every enabled profile (or of the profiles given with `--profile`).

**`aiplam remove <selector>`** removes a playbook's links (in enabled profiles) and unregisters it. Only links are
removed: the playbook folder is left in place.

A **selector** designates a playbook in a profile, as:

- an id (`acme@acme-ai-playbook`);
- a name, when only one playbook has it;
- a playbook folder, when only one playbook is registered there;
- a name and a playbook folder.

**`aiplam profile <subcommand>`** manages profiles:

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
before changing them, as `add`, `update` and `remove` do (see [Confirming the changes](#confirming-the-changes)).

Profile names use letters, digits, `_` and `-`, starting with a letter or digit; `aiplam-config` is reserved. A
profile's file repeats its name exactly (`name: acme` in `acme.yaml`).

### Configuration files

A managed folder's configuration lives in its `.aiplam` folder, in YAML files that aiplam writes and `aiplam status`
validates:

- `<profile>.yaml`, one per profile: its name, agent, target folders and playbooks. Written by `init`, `profile add`,
  `add` and `remove`.

  ```yaml
  name: default
  agent: claude
  targets:
    skills: .claude/skills
    subagents: .claude/agents
    commands: .claude/commands
    rules: .claude/rules
  playbooks:
    - name: arxila
      folder: Workspace/arxila/arxila-ai-playbook
      mappings:
        subagents:
          folder: ai/agents
          format: "*.md"
  ```

- `.local/enabled-profiles.yaml`: the **enabled profiles**, each with all that its own file said when it was enabled (or
  last changed by `add` or `remove`). Written by `init`, `profile enable`, `disable`, `switch` and `remove`, and by
  `add` and `remove` for enabled profiles. Never edit or share it: it says what is linked in this copy of the managed
  folder, and the `.local` folder holds a `.gitignore` that keeps it out of git.
- `.lock`, which keeps two commands from changing the managed folder at once, and a `.gitignore` that keeps `.lock`
  (and the temporary files of interrupted saves) out of git when the `.aiplam` folder is committed.

These files can be links, as dotfiles managers (GNU Stow, dotbot, rcm...) make them, when what they lead to is inside
the managed folder (for the user managed folder, the home folder: a dotfiles repository anywhere in it): aiplam saves
the file a link leads to, and the link stays. A command that would change a file linked from outside the managed
folder fails, and changes nothing, as aiplam only writes inside it. A broken link is never taken for a missing file.
A file linked from the configuration of another managed folder that is also in use (a project's, from inside it) is
not supported: aiplam cannot tell it from a dotfiles repository, and both managed folders would then share their
enabled profiles while each keeps its own links.

aiplam 1.0 and 1.1 kept the names of the enabled profiles in `.aiplam/aiplam-config.yaml`. The first command that can
change the managed folder moves them to the new file, as their profile files define them then, and removes the old one:

- before that, do not edit the files of enabled profiles, as aiplam would take them for what is linked: after upgrading,
  run a command such as `aiplam profile list` first, in each managed folder;
- while the file of an enabled profile is not valid, nothing is moved and commands fail, until it is fixed. An enabled
  profile whose file is missing is left out, with a warning.

Earlier versions of aiplam cannot use the managed folder afterwards.

Paths in the profile files:

- target folders are relative to the managed folder: one for each kind, or, in a custom profile, a list of them
  (`skills: [.claude/skills, .agents/skills]`);
- playbook folders are relative to the managed folder too (`../playbooks/x` is fine);
- each mapping's folder is relative to the playbook folder. Only the mappings given with `--folder` are stored: other
  kinds use the subfolder named like the kind, and the format `<name>-*`.

### Colors

Warnings, errors, the links made and removed, the result of `status`, the enabled profiles in `profile list`, the hints
on what to do next and the headers of long outputs are shown in color when written to a terminal that shows colors (on
Windows, a console). Output written to a file or a pipe never has colors, and setting the
`NO_COLOR` environment variable (to any value but empty, see <https://no-color.org>) turns them off.

### Exit codes

| Code | Meaning |
|---|---|
| `0` | success |
| `1` | failure, cancelled operation (also a question not answered with `y`, or that cannot be asked) or (for `status`) something needs attention |
| `2` | invalid command line |

## License

aiplam is open-source software by [Arxila OSS](https://arxila.io), distributed under the
[Apache License 2.0](LICENSE.txt).

To contribute, see the
[Arxila contribution guidelines](https://github.com/arxila/.github/blob/main/CONTRIBUTING.md). To report a security
vulnerability, see [SECURITY.md](SECURITY.md): please do not open a public issue for it.
