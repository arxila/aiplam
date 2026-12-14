# Agents in detail

## Supported agents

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

## Formats agents read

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
aiplam add acme ~/Workspace/acme-ai-playbook \
    -f 'subagents:subagents:acme-*.agent.md' \
    -f 'instructions:instructions:acme-*.instructions.md'
```

## Guidelines: `AGENTS.md`, `CLAUDE.md` and the like

Agents also read a main instructions file: `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`...
aiplam does not link or edit those files:

- Each has a fixed name, so there can be only one per folder: several playbooks could not each provide one;
- It would collide with the one the user (or the project) already has.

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
