<img src="assets/logo.svg" alt="onyou logo: a black goose pointing at you with a red glove" width="160">

# onyou

**English** | [日本語](README.ja.md)

When you build with AI-DLC, OpenSpec or Spec Kit, the coding agent stops to ask you a question or to get your approval. With several projects going, it is easy to miss one. `onyou` lists the ones that are waiting for you.

```text
$ onyou ~/src
YOU    shop/checkout       AI-DLC    8/22   requirements: 2 questions to answer  3m ago
YOU    blog/add-rss        OpenSpec  6/6    every task ticked: review and archive  2h ago
AGENT  api/004-rate-limit  Spec Kit  12/20  8 tasks left                         5h ago
       ? T007 is ticked, but src/limit/store.go does not exist
       ? T013 is not ticked, but src/limit/window.go was added after the plan
4 finished (--all to list)
```

The example is made up.

`onyou` reads the records that those three tools leave in your repositories, and puts a `?` where a record does not match the files. It never writes to them, calls no model and uses no network.

## Install

```bash
brew install --cask kanywst/tap/onyou
```

```bash
go install github.com/kanywst/onyou@latest
```

Prebuilt binaries for macOS and Linux, with SBOMs and cosign signatures, are on the [releases page](https://github.com/kanywst/onyou/releases). It needs `git` on your `PATH`.

## Use

```bash
onyou                # the repository you are in
onyou ~/src          # every project up to 4 folders down (--depth)
onyou --all          # also finished work, and work untouched for 30 days
onyou --json         # everything, for scripts
onyou --exit-code    # exit 1 when something waits for you, is in doubt or could not be read
```

## Whose turn

| | You | Agent | Done |
| --- | --- | --- | --- |
| AI-DLC | an approval gate is open, the current stage has an unanswered question, or the work is parked | a stage is running | the workflow is completed |
| OpenSpec | no tasks yet, or every task is ticked and the change is not archived | tasks are left | archived, so not listed |
| Spec Kit | a point to clarify, or the plan or the tasks are not written | tasks are left | every task is ticked |
| Spec Kit bugs | the next report, `fix` or `test`, is not written, or the bug is not `verified` | - | the fix is `verified`, or it was not a bug |

A project with more than three specs and no plan for them gets one line with the count, because those are a backlog. `--all` lists them.

`AGENT` means the record is not waiting for you. It does not mean that an agent is running: look at the last column.

## The question marks

A `?` marks a place where the record and the repository disagree:

- A ticked task names a file that is not there and that git has never seen.
- An open task names files that were added after the plan, at least an hour ago.
- AI-DLC's stage list and its audit log differ.
- A Spec Kit bug is `verified`, but its test report says that the reproduction was skipped, not run or failed.

A `?` can be wrong. A ticked task may only mention a file, or name one that the build generates. No `?` does not mean that the work is correct: nothing is built or tested.

## License

[Apache-2.0](LICENSE)
