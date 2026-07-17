# CLAUDE.md

Guide for Claude Code (claude.ai/code) in this repo.

## Commands

- `make` — build to `./bin/github-pull-request-babysitter`
- `make install` — install to `~/.local/bin/` (`PREFIX` retargets)
- `make lint` — golangci-lint (only linter)
- `make test` — lint then `go test -race ./...`
- `gofmt -l .` — format check (empty output = OK)
- No tests yet. `go.mod` present (module `github-pull-request-babysitter`, stdlib-only — no deps).

Long binary name deliberate — user aliases it to `pr` themselves. Do not rename.

## What it does

Finds user's open GitHub PRs via `gh`, splits READY / NOT READY, retriggers review bots, nudges required reviewers (LFR), spawns a babysit workspace per NOT READY PR. See README for the user-facing contract.

## Architecture

All `package main`, split by concern. Flow: `run` (main.go) → `parseArgs` → `loadConfig` → `searchPullRequests` → `filterRepo` → `evaluateAll` → `buildReport`/`printReport` → `openUrls` → `lfrRun` → `saveConfig` → `spawnBabysitters`.

- `main.go` — `run`, `filterRepo`, `checkTools`
- `args.go` — flags + `helpText`
- `config.go` — schema, defaults, first-run create, `dueForSend`
- `command.go` — argv `{{…}}` expansion + exec
- `github.go` — every `gh` call + JSON shapes; `captureOutput` is the exec helper
- `codeowners.go` — gitignore-style pattern → regexp, last-match-wins, per-repo cache
- `evaluate.go` — per-PR gates, bot retrigger, concurrency
- `lfr.go`, `babysit.go`, `render.go`, `color.go`, `error.go`

## Load-bearing details

- **`--dry` must stay total.** Suppresses comments, thread resolves, LFR sends, babysit spawns, worktree creation, browser tabs, config writes. Every new side effect gets a `dry` guard.
- **Two gates, not one.** `ready` = all gates green (drives READY + babysit). `lfrEligible` is looser: checks green + no change requests; unresolved threads do *not* suppress a nudge. Evaluation must not early-return, or thread-blocked PRs lose their pending-reviewer data.
- **LFR fails closed.** `codeownersFailed` (changed files or CODEOWNERS unresolvable) → skip that PR's LFR entirely. Never nudge on a guess.
- **Teams only.** LFR targets pending *team* reviewers owning a changed file. Individual owners/reviewers deliberately never nudged.
- **Unmapped reviewers fail soft** — reported, not fatal.
- **Timestamps compare lexically.** GitHub RFC3339 UTC (`…Z`), so `>=` on strings is chronological. Holds only while the `Z` suffix does.
- **`changedFiles` uses `gh pr diff --name-only`**, not `pr view --json files` — the latter caps at 100.
- **Commands are argv arrays, no shell.** `{{…}}` via `strings.ReplaceAll`, not `text/template`. `babysit.workspaceCommand` is the one exception: a string, because it is handed to the workspace's own interactive shell (bare `claude` there resolves the user's `.zshrc` function — must not be wrapped in another shell).
- **Concurrency**: PRs evaluated in parallel, 9 `gh` calls fan out per PR. No timeouts on purpose — a stall shows as a PR that started and never finished, visible in the stderr progress.

## Conventions

Per user's global guidelines: no comments, fully descriptive names (`error` not `err`, `config` not `cfg`), initialisms as ordinary words (`prUrl`, `taskId`, `isTty`), `type Error = error` so `error` is free as a var name. golangci-lint is the only lint gate.
