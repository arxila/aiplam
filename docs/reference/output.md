# Colors and exit codes

## Colors

Warnings, errors, the links made and removed, the result of `status`, the enabled profiles in `profile list`, the hints
on what to do next and the headers of long outputs are shown in color when written to a terminal that shows colors (on
Windows, a console). Output written to a file or a pipe never has colors, and setting the
`NO_COLOR` environment variable (to any value but empty, see <https://no-color.org>) turns them off.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | success |
| `1` | failure, cancelled operation (also a question not answered with `y`, or that cannot be asked) or (for `status`) something needs attention |
| `2` | invalid command line |
