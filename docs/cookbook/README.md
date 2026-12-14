# Cookbook

Recipes for real situations, each from the problem to the result, with the commands to run and their real output.
Pick the one that sounds like yours:

- [A company playbook and a team playbook, side by side](company-and-team.md): Your company publishes guidance, your
  team has its own, each released on its own schedule.
- [Updating playbooks, and going back](updating-playbooks.md): Versions are git tags, and aiplam follows the checkout.
- [Switching between clients](switching-clients.md): One set of skills for each client, and one you use for all of them.
- [Focused sessions in a monorepo](monorepo.md): Many modules with skills of their own, and sessions that load only
  those of the modules being worked on.
- [Using several agents with one playbook](using-several-agents.md): You use two agents, and want your own skills in
  both, in every project, without copies.
- [Sharing a project's configuration](sharing-configuration.md): A colleague clones the project and gets the same
  skills.
- [One playbook for agents with different formats](agent-formats.md): A reviewer subagent for Claude Code, Copilot and
  Codex, side by side.
- [Adopting playbooks instead of copied skills](adopting-playbooks.md): Skills copied by hand into several repositories
  become one playbook, safely.

Each recipe's commands and outputs come from a script in [`scripts/cookbook/`](../../scripts/cookbook/), run with
the aiplam release named at the end of the page. For what aiplam does in general, see [Concepts](../concepts.md) and
[How it works](../how-it-works.md).
