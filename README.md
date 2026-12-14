# aiplam: AI Playbook Manager

`aiplam` makes coding agents (Claude Code, GitHub Copilot, Cursor, Codex, Gemini CLI, ...) use the skills, subagents,
commands and rules of **AI playbooks**: git repositories of such artifacts, shared by a team or by a family of related
projects.

- Each developer keeps a local clone of each playbook, checked out at the tag (or commit) they want to use.
- `aiplam` links the artifacts of those clones into the folders that agents read them from (`.claude/skills`,
  `.github/agents`, ...).
- Agents follow the links, so they read the files straight from the clones.
- Updating a playbook is switching its clone to another tag and running `aiplam update`.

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
    playbook["<b>playbook folder</b><br><code>~/Workspace/acme-ai-playbook</code><br><i>(a git clone, checked out at tag <code>v1.2.0</code>)</i><br><code>skills/acme-deploy/</code><br><code>skills/acme-review/</code><br><code>subagents/acme-reviewer.md</code>"]
```

Playbooks do not replace the artifacts that each repository brings itself, in its own agent folders: those stay
where they are, for what is specific to the repository (or to each of its modules). A playbook holds what is shared
beyond a single repository: across an organization, a team, or a family of related projects kept in separate
repositories. `aiplam` links its artifacts next to the repository's own, which it never touches, so that agent
sessions in the repository get both. (In a monorepo, the modules' own artifacts can be linked too: see
[Monorepos](docs/how-it-works.md#monorepos).)

`aiplam` never clones, fetches, pulls or switches a playbook's checkout: choosing versions is the developer's job. It
only creates and removes links, and the folders that hold them (see [Clean by design](docs/clean-by-design.md)).

## Documentation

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
works as a project (everything stays in `~/aiplam-try`; remove it when done):

```bash
# aiplam's repository, for its example playbooks, and a project folder
git clone --depth 1 https://github.com/arxila/aiplam ~/aiplam-try/aiplam
mkdir ~/aiplam-try/project
cd ~/aiplam-try/project

# make this folder a managed folder, for Claude Code
aiplam init . --agent claude

# add an example playbook: its skills, command and rule, linked into .claude
aiplam add aiplam-lettuce ../aiplam/testdata/playbooks/aiplam-lettuce-playbook
aiplam list
# anything that needs attention
aiplam status

# remove it: its links are removed, and the empty folders
aiplam remove aiplam-lettuce
```

[testdata/README.md](testdata/README.md) describes the other example playbooks, and what each one shows.

[Quick start](docs/quick-start.md) goes on with a real playbook.

## License

aiplam is open-source software by [Arxila OSS](https://arxila.io), distributed under the
[Apache License 2.0](LICENSE.txt).

To contribute, see the
[Arxila contribution guidelines](https://github.com/arxila/.github/blob/main/CONTRIBUTING.md). To report a security
vulnerability, see [SECURITY.md](SECURITY.md): please do not open a public issue for it.
