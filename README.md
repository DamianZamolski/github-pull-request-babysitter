# github-pull-request-babysitter

CLI find your open GitHub PRs, split READY / NOT READY, retrigger review bots, nudge required reviewers, spawn a babysit workspace per stuck PR.

## Build

```sh
make            # -> ~/.local/bin/github-pull-request-babysitter
```

## Alias

Binary name long on purpose. Alias it yourself:

```sh
alias pr=github-pull-request-babysitter
```

Shadows POSIX `pr` (coreutils paginator) inside your shell only — the binary itself does not.

## Usage

```sh
pr                 # report + retrigger + resolve + LFR plan + babysit
pr --lfr           # same, but actually send LFR messages
pr --dry           # compute + print everything, change nothing
pr --repo NAME     # only PRs in NAME ("owner/repo" or "repo")
pr --help
```

## What it does

- **READY** — checks green, threads resolved, no change requests. Prints bare url list. Drafts never READY.
- **NOT READY** — prints why, opens unresolved thread urls, spawns a babysit workspace per PR in that PR's git worktree (created if missing, `setupCommand` first).
- **Bots** — head commit unreviewed by a bot → comment `@<bot> review`. Outdated bot-authored threads auto-resolved (code moved → stale noise). Human threads left alone.
- **LFR** — `--lfr` messages the *required* reviewers: pending teams owning a changed file per CODEOWNERS on the base branch. Non-owner teams and individuals never nudged. Plus `lfr.always` CC channels. Once per `lfr.interval` per channel. CODEOWNERS unresolvable → PR skipped (fail closed).

`--dry` suppresses every side effect: no comments, no thread resolves, no sends, no spawns, no browser tabs, no config writes.

## Config

`$XDG_CONFIG_HOME/github-pull-request-babysitter/config.json`, created on first run.

| Key | Meaning |
|---|---|
| `githubLogin` | fallback login; live `gh api user` wins |
| `bots` | bots to retrigger + whose outdated threads auto-resolve |
| `repos.root` / `repos.worktrees` | where clones and worktrees live |
| `openThreads` / `openCommand` | open unresolved thread urls |
| `babysit.command` | argv, `{{task}}` `{{cwd}}` `{{command}}` `{{url}}` |
| `babysit.listCommand` | argv, output grepped for task id to dedupe |
| `babysit.workspaceCommand` | string run *inside* workspace, `{{url}}` |
| `babysit.setupCommand` | prefixed `&&` to workspaceCommand on fresh worktree |
| `lfr.command` | argv, `{{chat}}` `{{url}}` |
| `lfr.requiredEnv` | env vars that must be set before `--lfr` |
| `lfr.always` | blanket-CC chat urls |
| `lfr.interval` | `"daily"` (local calendar day) or Go duration (`"6h"`) |
| `lfr.chats.users` / `lfr.chats.teams` | github name -> chat url |
| `lfr.sent` | ledger, pr url -> chat url -> RFC3339 stamp |

Commands = argv arrays, no shell. `{{…}}` substituted literally.

Defaults assume `cmux` + `msg` + `xdg-open`; retarget any of them by editing the config.

Needs: `gh` (authed), `git`.
