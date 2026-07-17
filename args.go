package main

import (
	"errors"
	"fmt"
	"strings"
)

type input struct {
	sendLfr bool
	dry     bool
	repo    string
	help    bool
}

func parseArgs(args []string) (input, Error) {
	var in input
	for i := 0; i < len(args); i++ {
		argument := args[i]
		switch {
		case argument == "-h" || argument == "--help":
			in.help = true
			return in, nil
		case argument == "--lfr":
			in.sendLfr = true
		case argument == "--dry":
			in.dry = true
		case argument == "--repo":
			if i+1 >= len(args) {
				return in, errors.New("--repo needs a value")
			}
			i++
			in.repo = args[i]
		case strings.HasPrefix(argument, "--repo="):
			in.repo = strings.TrimPrefix(argument, "--repo=")
		default:
			return in, fmt.Errorf("unknown argument: %s (use --help)", argument)
		}
	}
	if in.repo == "" {
		return in, nil
	}
	if strings.TrimSpace(in.repo) == "" {
		return in, errors.New("--repo needs a non-empty value")
	}
	return in, nil
}

const helpText = `github-pull-request-babysitter — "ready for review" PR helper + babysit dispatcher.

  github-pull-request-babysitter              report, retrigger bots, resolve outdated bot
                                              threads, print LFR plan, spawn babysitters
  github-pull-request-babysitter --lfr        same, but actually send the LFR messages
  github-pull-request-babysitter --dry        compute and print everything, change nothing
  github-pull-request-babysitter --repo NAME  only PRs in NAME ("owner/repo" or "repo")
  github-pull-request-babysitter --help

Alias it to something short (e.g. pr) in your shell.

Finds your open GitHub PRs (drafts included) and splits them into READY (bare url
list printed) and NOT READY (unresolved-thread urls listed and opened, then a
babysit workspace spawned per PR). Drafts can never be READY — tagged [draft]
under NOT READY, never LFR-nudged, but still babysat. For any PR whose head
commit a review bot has not yet reviewed, re-triggers it with an "@<bot> review"
comment, and auto-resolves any outdated bot-authored review thread. With --lfr,
sends the LFR message to the required reviewers (pending teams that own a changed
file per CODEOWNERS on the base branch; non-owner teams and individuals are not
nudged) of every PR that is checks-green with no outstanding change request,
plus the lfr.always CC channels, at most once per lfr.interval per channel. LFR
is skipped for a PR whose changed files or CODEOWNERS can't be resolved.

--dry suppresses every side effect: no bot comments, no thread resolves, no LFR
sends, no babysit spawns, no browser tabs, no config writes.

Config: $XDG_CONFIG_HOME/github-pull-request-babysitter/config.json (created on
first run). It holds the babysit/LFR/open commands, repo + worktree roots, chat
mapping and the LFR send ledger.

Needs: gh (authed), git, and whatever your configured commands invoke.`
