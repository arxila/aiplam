# Why aiplam

An organization, a team or a family of projects shares skills, subagents, commands and rules in playbooks, used in
many repositories and by several agents. Getting them to the agents raises the same problems again and again; this is
how aiplam solves each of them.

- **Copies drift apart.** A playbook copied into every repository that uses it, or into every developer's machine,
  soon exists in as many versions as there are copies, and updating it means updating each of them. aiplam copies
  nothing: each developer keeps one clone of each playbook, and aiplam links its artifacts into the home folder or into
  each project. Changes to the clone are seen at once, and moving to another version is a `git checkout` and an
  `aiplam update`.
- **Metadata to maintain.** A playbook that needs a manifest of its content, or packaging for each agent, must keep it
  in step with every change. aiplam needs no metadata in a playbook: it is a mere collection of folders and files,
  usually a git repository, whose artifacts are the entries of its subfolders that match a name format (see
  [Playbooks](concepts.md#playbooks)).
- **Skills are not the only artifacts.** Playbooks also hold subagents, commands, rules, instructions and prompts.
  aiplam links artifacts of every kind, and of kinds of any other name, each into the folder where the agent reads it
  (see [Concepts](concepts.md#artifacts-and-kinds)).
- **Every agent reads other folders and formats.** A playbook meant for several agents would otherwise be packaged or
  laid out once for each. Agent templates hold the folders each agent reads, and formats pick the files each agent
  understands, so the same playbook is linked for Claude Code, Copilot, Codex and others at once, or moved from one
  agent to another (see [Agents in detail](agents-in-detail.md)).
- **Too many skills, and skills stop being used.** Agents list every skill they find in the session's context, and
  some shorten or drop the descriptions when there are many, so that skills stop being used when they should be.
  Profiles group the playbooks of a client, a team or a kind of work, and only those of the enabled profiles are
  linked: the list stays at what the current work needs, and switching to other work is one command (see
  [Profiles](concepts.md#profiles)).
- **One copy silently hides another.** Agents read the user-level folders and the project's together. When both hold a
  skill of the same name, agents differ in which one they use, and some use the user's own over the project's. aiplam
  refuses to link in a project what the user managed folder already links for the same agent (see [One owner per
  link](how-it-works.md#one-owner-per-link)).
- **Tools that change things behind your back.** aiplam never clones, fetches or pulls, and makes no network
  connections: which version of a playbook is used is decided by its checkout alone. It only creates and removes its own
  links, and the folders that hold them, all or nothing (see [Clean by design](clean-by-design.md)).

What aiplam does not do:

- **Finding playbooks.** It has no catalog: it links the playbooks you already have;
- **Pinning versions.** A profile says which playbook folders to link, not where to clone them from nor which version
  to check out: that stays with git, and with what the project documents (see [Sharing a project's
  configuration](how-it-works.md#sharing-a-projects-configuration));
- **Checking content.** It does not check what a playbook holds: link only playbooks you trust.

aiplam leaves alone anything in the target folders that it did not link, so artifacts committed into a repository or
installed by other means stay where they are, next to its links, as long as their names differ.
