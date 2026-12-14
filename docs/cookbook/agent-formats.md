# One playbook for agents with different formats

You maintain your company's playbook, and its teams use different agents: Claude Code, GitHub Copilot, Codex. Skills
are the same for all of them, but subagents are not: Claude Code reads `.md` files in `.claude/agents`, Copilot
`.agent.md` files in `.github/agents`, Codex `.toml` files in `.codex/agents`. You want one playbook with a reviewer
subagent for each, and projects that link each file only where its agent reads it.

With aiplam, kinds are only names: a project's profile can have a kind for each agent's subagents, each linking the
files of its format into its agent's folder, from the same playbook.

```mermaid
---
config:
  flowchart:
    wrappingWidth: 320
---
flowchart LR
    subgraph project ["project webshop"]
        skills["<code>.claude/skills</code><br><code>.github/skills</code><br><code>.agents/skills</code>"]
        claude["<code>.claude/agents</code>"]
        copilot["<code>.github/agents</code>"]
        codex["<code>.codex/agents</code>"]
    end
    skills -- "kind <code>skills</code>" --> pskills
    claude -- "kind <code>claude-agents</code>" --> pclaude
    copilot -- "kind <code>copilot-agents</code>" --> pcopilot
    codex -- "kind <code>codex-agents</code>" --> pcodex
    subgraph playbook ["playbook acme"]
        pskills["<code>skills/acme-security/</code>"]
        pclaude["<code>subagents/claude/acme-reviewer.md</code>"]
        pcopilot["<code>subagents/copilot/acme-reviewer.agent.md</code>"]
        pcodex["<code>subagents/codex/acme-reviewer.toml</code>"]
    end
```

## The result

```text
~/Workspace/webshop/                          links into ~/Workspace/acme-ai-playbook/
├── .agents/skills/acme-security          ──►  skills/acme-security
├── .claude/skills/acme-security          ──►  skills/acme-security
├── .github/skills/acme-security          ──►  skills/acme-security
├── .claude/agents/acme-reviewer.md       ──►  subagents/claude/acme-reviewer.md
├── .github/agents/acme-reviewer.agent.md ──►  subagents/copilot/acme-reviewer.agent.md
└── .codex/agents/acme-reviewer.toml      ──►  subagents/codex/acme-reviewer.toml
```

## Steps

**1. One subfolder per agent, in the playbook.** Formats are plain patterns: `acme-*.md` also matches
`acme-reviewer.agent.md`. Keeping each agent's files in a subfolder of its own means no format can pick up another
agent's file:

```text
$ cd ~/Workspace/webshop
$ find ../acme-ai-playbook -type f -not -path "*/.git/*" | sort
../acme-ai-playbook/skills/acme-security/SKILL.md
../acme-ai-playbook/subagents/claude/acme-reviewer.md
../acme-ai-playbook/subagents/codex/acme-reviewer.toml
../acme-ai-playbook/subagents/copilot/acme-reviewer.agent.md
```

**2. One kind per agent format, in the project.** A custom profile: skills into the three agents' skill folders,
and a subagents kind for each agent, into its folder:

```text
$ aiplam init . --folder skills:.agents/skills,skills:.claude/skills,skills:.github/skills \
  --folder claude-agents:.claude/agents,copilot-agents:.github/agents,codex-agents:.codex/agents
Managed folder: ~/Workspace/webshop
Created profile 'default' (~/Workspace/webshop/.aiplam/default.yaml), with agent custom, enabled
Target folders (where the artifacts of each kind are linked, relative to the managed folder):
  skills: .agents/skills, .claude/skills, .github/skills
  claude-agents: .claude/agents
  copilot-agents: .github/agents
  codex-agents: .codex/agents
[...]
```

**3. Register the playbook, each kind with its subfolder and format.** `--folder kind:subfolder:format` maps a
kind to a subfolder of the playbook, and the files there that it links:

```text
$ aiplam add acme ../acme-ai-playbook --folder 'claude-agents:subagents/claude:acme-*.md' \
  --folder 'copilot-agents:subagents/copilot:acme-*.agent.md' --folder 'codex-agents:subagents/codex:acme-*.toml'
Managed folder: ~/Workspace/webshop
Adding playbook acme (v1.0.0) from ~/Workspace/acme-ai-playbook to profile(s) 'default'
  profile 'default':
    skills: ~/Workspace/acme-ai-playbook/skills, format 'acme-*': 1 artifact(s)
    claude-agents: ~/Workspace/acme-ai-playbook/subagents/claude, format 'acme-*.md': 1 artifact(s)
    copilot-agents: ~/Workspace/acme-ai-playbook/subagents/copilot, format 'acme-*.agent.md': 1 artifact(s)
    codex-agents: ~/Workspace/acme-ai-playbook/subagents/codex, format 'acme-*.toml': 1 artifact(s)
  + ~/Workspace/webshop/.agents/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/Workspace/webshop/.claude/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/Workspace/webshop/.github/skills/acme-security -> ~/Workspace/acme-ai-playbook/skills/acme-security
  + ~/Workspace/webshop/.claude/agents/acme-reviewer.md -> ~/Workspace/acme-ai-playbook/subagents/claude/acme-reviewer.md
  + ~/Workspace/webshop/.github/agents/acme-reviewer.agent.md -> ~/Workspace/acme-ai-playbook/subagents/copilot/acme-reviewer.agent.md
  + ~/Workspace/webshop/.codex/agents/acme-reviewer.toml -> ~/Workspace/acme-ai-playbook/subagents/codex/acme-reviewer.toml
Proceed? [y/N] y
WARNING: 6 links that aiplam made are not ignored by git, so they could be committed; but links belong to each machine (they lead to where each one keeps its playbooks, and a Windows clone cannot use them). Add these lines to '~/Workspace/webshop/.gitignore' (aiplam never changes it):
  /.agents/skills/acme-*
  /.claude/skills/acme-*
  /.github/skills/acme-*
  /.claude/agents/acme-*.md
  /.github/agents/acme-*.agent.md
  /.codex/agents/acme-*.toml
Added acme (profile 'default').
```

Each reviewer is linked once, into its own agent's folder. Skills, with no `--folder` given, use the subfolder named
like the kind (`skills`) and the format `acme-*`.

## Day to day

- Commit the configuration and the `.gitignore` lines, and every clone of the project gets the same links
  ([Sharing a project's configuration](sharing-configuration.md)).
- A new subagent in the playbook, in each agent's subfolder: `aiplam update acme` in each project.

## Good to know

- **Name the playbook's files so that formats cannot overlap.** Use a subfolder per agent, as here, or names such as
  `acme-*.claude.md` and `acme-*.agent.md` in one folder. `acme-*.md` alone would link Copilot's file into
  `.claude/agents` too.
- **Only custom profiles have several folders for a kind.** A profile made from a template keeps the template's
  folders. The other way is a profile for each agent, from its template, with the playbook registered in each with
  its format ([Several agents at once](../concepts.md#several-agents-at-once)).
- **The same works in the home folder** (`aiplam init --user ...`), for every session of each agent.
- Which format each agent reads, for subagents, commands, rules and more:
  [Formats agents read](../agents-in-detail.md#formats-agents-read).

## Undo

```text
$ aiplam remove acme --yes
Managed folder: ~/Workspace/webshop
Removing playbook acme of profile 'default' (~/Workspace/acme-ai-playbook)
[...]
  - ~/Workspace/webshop/.codex (empty folder removed)
Removed acme (profile 'default').
$ rm -r .aiplam
```

---

The commands and outputs on this page come from
[`scripts/cookbook/agent-formats.sh`](../../scripts/cookbook/agent-formats.sh), run with aiplam 1.3.0.
