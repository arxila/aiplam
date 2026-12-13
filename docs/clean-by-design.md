# Clean by design

- **Only links.** aiplam only creates and removes links. It never deletes a real file, nor a folder that holds
  anything: it only removes the folders its unlinking leaves empty, up to the managed folder (or `%APPDATA%`). It never
  touches a playbook's content.
- **Only its own links.** It only removes links that belong to a registered playbook: they lead into its subfolder for
  the kind, and their names match its format.
- **All or nothing.** Commands that change links check everything first: if anything collides (see [One owner per
  link](how-it-works.md#one-owner-per-link)), nothing is changed and every problem is reported. If creating or removing
  a link fails midway, the changes already made are undone. The one exception is decided before anything changes: links
  to files that Windows does not allow (see [Windows without developer
  mode](how-it-works.md#windows-without-developer-mode)) are skipped.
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
