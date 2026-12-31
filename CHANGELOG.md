# Changelog

## v0.3.0

- onyou is now specstatus: the command, the Go module and the Homebrew cask have the new name. `go install github.com/kanywst/onyou@latest` no longer works.
- Lists the bugs in `.specify/bugs/` that Spec Kit's bug extension records, and doubts a `verified` one whose reproduction did not run.

## v0.2.0

- Parked AI-DLC work is now your turn: it stays where it is until you resume it.
- Fixed: a ticked task that names a file git ignores no longer raises a doubt.
- Fixed: a project is no longer missed when one of the given folders is inside another.
- Fixed: file names in Markdown links, and names such as `app.code-workspace` or `libx.so.1`, are no longer read wrong.
- Fixed: stages that an AI-DLC jump back reopened no longer count as completed.

## v0.1.0

First release.

- Lists the AI-DLC, OpenSpec and Spec Kit work under a folder, and says whether it is waiting for you.
- Marks places where a record and its repository disagree: a ticked task whose file git has never seen, an open task whose files were added after the plan, and an AI-DLC stage list that does not match its audit log.
- `--json` and `--exit-code` for scripts.
