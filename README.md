# aiplam: AI Playbook Manager

Coding agents (Claude Code, GitHub Copilot, Cursor, Codex, Gemini CLI...) read skills, subagents, commands and rules
from folders such as `.claude/skills`, `.agents/skills` or `.github/agents`. Organizations and teams share such
artifacts in **AI playbooks**: common sets needed in many different project repositories, or modules in large
projects.

`aiplam` manages those playbooks: developers keep a git clone or copy of each playbook, and `aiplam` links its
artifacts into the folders where agents read them (in the home folder, in each project or in a monorepo), without
copying them. Updating a playbook or switching between different clients or areas of work is one command.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart TB
    claude(["Claude Code"]) -- reads its skills and subagents --> managed
    managed["<b>managed folder</b> <i>(here, the home folder, <code>~</code>)</i><br><code>~/.aiplam/</code>: <i>aiplam's configuration</i><br><code>~/.claude/skills/acme-deploy</code><br><code>~/.claude/skills/acme-review</code><br><code>~/.claude/agents/acme-reviewer.md</code>"]
    managed -- links made by aiplam --> playbook
    playbook["<b>playbook folder</b><br><code>~/Work/acme-ai-playbook</code><br><i>(a git clone, checked out at tag <code>v1.2.0</code>)</i><br><code>skills/acme-deploy/</code><br><code>skills/acme-review/</code><br><code>subagents/acme-reviewer.md</code>"]
```

Playbooks do not replace the artifacts that each repository brings itself, in its own agent folders: those stay
where they are, for what is specific to the repository (or to each of its modules). A playbook holds what is shared
beyond a single repository: across an organization, a team, or a family of related projects kept in separate
repositories. `aiplam` links its artifacts next to the repository's own, which it never touches, so that agent
sessions in the repository get both. (In a monorepo, the modules' own artifacts can be linked too: see
[Monorepos](docs/how-it-works.md#monorepos).)

`aiplam` never clones, fetches, pulls or switches a playbook's checkout: choosing versions is the developer's job. It
only creates and removes links, and the folders that hold them (see [Clean by design](docs/clean-by-design.md)).

## Why aiplam

- **One clone, many repositories.** A playbook used by many repositories is not copied into each: every developer
  keeps one clone of it, linked into the home folder or into each project, at the version they check out.
- **Every kind, every agent.** Skills, subagents, commands, rules and more, from one playbook, linked for Claude Code,
  Copilot, Codex and others, each in the folders and formats it reads.
- **Only what the work needs.** Profiles link only the playbooks of the current client, team or area of work, which
  keeps agents' lists of skills short, and aiplam refuses to link a skill both in the home folder and in a project,
  where one would silently hide the other.
- **Clean by design.** No copies and no network connections: aiplam only creates and removes its own links, and the
  folders that hold them.

[Why aiplam](docs/why-aiplam.md) goes through the problems of sharing playbooks that aiplam solves, and what it does
not do.

## Documentation

- [Why aiplam](docs/why-aiplam.md): The problems of sharing playbooks that aiplam solves, and what it does not do
- [Install](docs/install.md) and [Quick start](docs/quick-start.md)
- [Concepts](docs/concepts.md): Artifacts, playbooks, target folders, profiles, managed folders
- [Agents in detail](docs/agents-in-detail.md): The agents supported, the formats each agent reads, and guidelines
  (`AGENTS.md` and the like)
- [How it works](docs/how-it-works.md): Linking, Windows, keeping links in step (and confirming changes), collisions,
  finding the managed folder, sharing, monorepos, editing by hand
- [Clean by design](docs/clean-by-design.md)
- [Cookbook](docs/cookbook/README.md): Recipes for real situations, with their commands and output
- [Reference](docs/reference/README.md): Commands, configuration files, colors, exit codes
- [Example playbooks](testdata/README.md): The playbooks of this repository, to try aiplam with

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

Check that it works (new terminal):

```bash
aiplam --version
```

[Install](docs/install.md) has the install script's options, upgrading, what Windows needs to link files, and
the other ways to install aiplam.

## Quick start

To try aiplam without a playbook of your own, use the example playbooks of this repository, in a new folder that
works as a project (everything stays in `~/aiplam-try`; remove it when done). Clone the repository, and make the new
folder a managed folder, for Claude Code:

```text
$ git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam
Cloning into '~/aiplam-try/aiplam'...
$ mkdir ~/aiplam-try/project
$ cd ~/aiplam-try/project
$ aiplam init . --agent claude
Managed folder: ~/aiplam-try/project
Created profile 'default' (~/aiplam-try/project/.aiplam/default.yaml), with agent claude, enabled
[...]
```

Add an example playbook: its skills, command and rule are linked into `.claude`. `list` shows what is linked, and
`status` anything that needs attention:

```text
$ aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook
Managed folder: ~/aiplam-try/project
[...]
Proceed? [y/N] y
Added aiplam-lettuce (profile 'default').
$ aiplam list
[...]
Profile default (agent claude)
  skills (~/aiplam-try/project/.claude/skills):
    aiplam-lettuce-data-clean   playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-data-report  playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-deploy       playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-notes        playbook aiplam-lettuce (branch: v1.3/main)
    aiplam-lettuce-review       playbook aiplam-lettuce (branch: v1.3/main)
  commands (~/aiplam-try/project/.claude/commands):
    aiplam-lettuce-ship.md  playbook aiplam-lettuce (branch: v1.3/main)
  rules (~/aiplam-try/project/.claude/rules):
    aiplam-lettuce-style.md  playbook aiplam-lettuce (branch: v1.3/main)
$ aiplam status
[...]
Everything is up to date.
```

Remove it: its links are removed, and the folders left empty:

```text
$ aiplam remove aiplam-lettuce
Managed folder: ~/aiplam-try/project
Removing playbook aiplam-lettuce of profile 'default' (~/aiplam-try/aiplam/testdata/playbooks/aiplam-lettuce-playbook)
  - ~/aiplam-try/project/.claude/skills/aiplam-lettuce-data-clean (playbook removed)
[...]
Proceed? [y/N] y
[...]
  - ~/aiplam-try/project/.claude (empty folder removed)
Removed aiplam-lettuce (profile 'default').
```

[testdata/README.md](testdata/README.md) describes the other example playbooks, and what each one shows.

[Quick start](docs/quick-start.md) goes on with a real playbook.

## License

aiplam is open-source software by [Arxila OSS](https://arxila.io), distributed under the
[Apache License 2.0](LICENSE.txt).

To contribute, see the
[Arxila contribution guidelines](https://github.com/arxila/.github/blob/main/CONTRIBUTING.md). To report a security
vulnerability, see [SECURITY.md](SECURITY.md): please do not open a public issue for it.
