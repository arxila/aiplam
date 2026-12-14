# Configuration files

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

- `.local/enabled-profiles.yaml`: The **enabled profiles**, each with all that its own file said when it was enabled (or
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

- Before that, do not edit the files of enabled profiles, as aiplam would take them for what is linked: after upgrading,
  run a command such as `aiplam profile list` first, in each managed folder;
- While the file of an enabled profile is not valid, nothing is moved and commands fail, until it is fixed. An enabled
  profile whose file is missing is left out, with a warning.

Earlier versions of aiplam cannot use the managed folder afterwards.

Paths in the profile files:

- Target folders are relative to the managed folder: one for each kind, or, in a custom profile, a list of them
  (`skills: [.claude/skills, .agents/skills]`);
- Playbook folders are relative to the managed folder too (`../playbooks/x` is fine);
- Each mapping's folder is relative to the playbook folder. Only the mappings given with `--folder` are stored: other
  kinds use the subfolder named like the kind, and the format `<name>-*`.
