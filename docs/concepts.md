# Concepts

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

```mermaid
flowchart LR
    managed["managed folder"] -- holds --> profiles["profiles"]
    profiles -- each has --> targets["target folders, one per kind<br>(where to link)"]
    profiles -- each has --> playbooks["playbooks (what to link):<br>their artifacts, by kind"]
```

## Artifacts and kinds

- An **artifact** is an entry, a file or a folder, that an agent reads. aiplam links it as is, under its own name: a
  skill's whole folder is linked, with every file in it.
- Artifacts are grouped by **kind**. A kind is only a name, which joins two things:
  - the playbook's subfolder holding the artifacts of the kind (by default, named like the kind: `skills/`);
  - the target folder they are linked into (such as `.claude/skills`).
- Kinds are any names (`skills`, `subagents`, `my-prompts`, ...). aiplam only treats `skills` specially, to show the
  versions skills declare.

## Playbooks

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
  read](agents-in-detail.md#formats-agents-read)).
- **Ids.** The same name can be registered from several playbook folders, as long as the last segments of their paths
  differ. Their **ids** are then `<name>@<last folder segment>` (`acme@acme-ai-playbook`); otherwise the id is the name.

**Versions.** A playbook's version is whatever is checked out: the tags of its current commit, or else its branch.

- Changes to existing artifacts are seen at once, as the links point into the clone.
- `aiplam update` is only needed to link the artifacts a version adds, and unlink those it removes.
- Skills can also declare their own version, in the frontmatter of their `SKILL.md`, as the Agent Skills specification
  suggests (`metadata.version: "2.1"`). `aiplam list` shows it, for information only: agents ignore it.

## Target folders

A **target folder** is a folder where aiplam links the artifacts of a kind, and where agents read them:

- it is relative to the managed folder: `.claude/skills` in the home folder is `~/.claude/skills`;
- it never leaves the managed folder: `..` is never allowed, nor a link on its way that leads elsewhere (see [Clean by
  design](clean-by-design.md)). The only exception is `%APPDATA%`, which a target folder of the user managed folder can
  start with, on Windows;
- aiplam only manages the links in it that belong to its playbooks: anything else there (settings, artifacts added by
  hand) is left alone;
- it is created when the first artifact is linked there, and removed again when unlinking leaves it empty (with its
  empty parents, such as `.claude`, up to the managed folder);
- it is a folder of its own: no two target folders of a profile can be the same folder, or one inside the other,
  however they are written (through links, or in another case on disks that ignore it);
- a custom profile can have several target folders for a kind, and links each of its artifacts into all of them (see
  [Several agents at once](#several-agents-at-once)).

## Profiles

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
- No command changes a profile's target folders or agent: edit its file and enable the profile again (see [Editing the
  configuration by hand](how-it-works.md#editing-the-configuration-by-hand)), or remove it and create it again.
- Which profiles are enabled belongs to each copy of the managed folder: git ignores it, even when the profiles are
  committed.

### Several agents at once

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
profile of their own, with the formats given for its playbooks (see [Formats agents
read](agents-in-detail.md#formats-agents-read)). Or, in the same custom profile, a kind of their own: kinds are only names, so
`claude-agents` and `codex-agents` can take their artifacts from the same playbook subfolder, each with its format. Only
custom profiles can have several folders for a kind: a profile made from a template keeps that template's folders.

```bash
aiplam init --user --folder skills:.claude/skills,skills:.agents/skills \
  --folder claude-agents:.claude/agents,codex-agents:.codex/agents
aiplam add my ~/Workspace/my-playbook -f 'claude-agents:subagents:my-*.md' -f 'codex-agents:subagents:my-*.toml'
```

## Managed folders

A **managed folder** is a folder with a `.aiplam` folder (the **aiplam configuration folder**):

- the **user managed folder** is the home folder, once it has a `.aiplam` folder: its target folders are those that
  agents read in every session, whatever the project (`~/.claude/skills`, ...);
- a project's managed folder is usually its top folder, where agent sessions start: its target folders are those that
  agents read in that project only (`<project>/.claude/skills`, ...);
- each managed folder is independent: it has its own profiles, playbooks and links. But agents read the user-level
  folders and the project's together, so a project cannot link what the user managed folder already links for the
  same agent (see [One owner per link](how-it-works.md#one-owner-per-link)).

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
