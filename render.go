package main

import (
	"fmt"
	"os"
	"strings"
)

type report struct {
	ready           string
	notReady        string
	retrigger       string
	resolved        string
	readyUrls       []string
	unresolvedUrls  []string
	notReadyResults []result
}

func buildReport(results []result) report {
	var built report
	var ready, notReady, retrigger, resolved strings.Builder
	seenPullRequest := map[string]bool{}
	seenThread := map[string]bool{}

	for _, current := range results {
		for _, bot := range current.retriggered {
			fmt.Fprintf(&retrigger, "  %s@%s review%s  #%d  %s\n", dim, bot, off, current.pullRequest.Number, current.pullRequest.Url)
		}
		for _, url := range current.resolvedOutdated {
			fmt.Fprintf(&resolved, "  %s✓ outdated bot thread%s  #%d  %s\n", dim, off, current.pullRequest.Number, url)
		}

		if !current.ready {
			draftTag := ""
			if current.pullRequest.IsDraft {
				draftTag = fmt.Sprintf("  %s[draft]%s", yellow, off)
			}
			fmt.Fprintf(&notReady, "  %s#%d%s  %s%s\n", bold, current.pullRequest.Number, off, current.pullRequest.Title, draftTag)
			fmt.Fprintf(&notReady, "    %s\n", current.pullRequest.Url)
			for _, reason := range current.reasons {
				fmt.Fprintf(&notReady, "    %s- %s%s\n", red, reason, off)
			}
			for _, url := range current.unresolvedUrls {
				fmt.Fprintf(&notReady, "      %s%s%s\n", dim, url, off)
				if url != "" && url != "(no url)" && !seenThread[url] {
					seenThread[url] = true
					built.unresolvedUrls = append(built.unresolvedUrls, url)
				}
			}
			built.notReadyResults = append(built.notReadyResults, current)
			continue
		}

		if !seenPullRequest[current.pullRequest.Url] {
			seenPullRequest[current.pullRequest.Url] = true
			built.readyUrls = append(built.readyUrls, current.pullRequest.Url)
		}
		fmt.Fprintf(&ready, "  %s#%d%s  %s  %s(ready %s)%s\n", bold, current.pullRequest.Number, off,
			current.pullRequest.Title, dim, current.readyHuman, off)
		fmt.Fprintf(&ready, "    %s\n", current.pullRequest.Url)
		switch {
		case len(current.teams) > 0:
			for _, team := range current.teams {
				fmt.Fprintf(&ready, "    -> %s\n", team)
			}
		case current.individuals != "":
			fmt.Fprintf(&ready, "    %s-> individual only: %s%s\n", dim, current.individuals, off)
		default:
			fmt.Fprintf(&ready, "    %s-> no team reviewers%s\n", dim, off)
		}
	}

	built.ready, built.notReady = ready.String(), notReady.String()
	built.retrigger, built.resolved = retrigger.String(), resolved.String()
	return built
}

func printReport(built report, dry bool) {
	if built.retrigger != "" {
		header := "RETRIGGERED REVIEW:"
		if dry {
			header = "WOULD RETRIGGER REVIEW:"
		}
		fmt.Printf("\n%s%s%s\n%s", yellow, header, off, built.retrigger)
	}
	if built.resolved != "" {
		header := "RESOLVED OUTDATED BOT THREADS:"
		if dry {
			header = "WOULD RESOLVE OUTDATED BOT THREADS:"
		}
		fmt.Printf("\n%s%s%s\n%s", yellow, header, off, built.resolved)
	}
	if built.ready != "" {
		fmt.Printf("\n%sREADY:%s\n%s", green, off, built.ready)
	}
	if built.notReady != "" {
		fmt.Printf("\n%sNOT READY — spawning babysitters:%s\n%s", yellow, off, built.notReady)
	}
}

func openUrls(urls []string, config *Config) {
	if len(urls) == 0 || !config.OpenThreads {
		return
	}
	failed := 0
	for _, url := range urls {
		if _, error := runArgv(config.OpenCommand, map[string]string{"url": url}); error != nil {
			failed++
		}
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "warn: could not open %d unresolved thread url(s)\n", failed)
	}
	if opened := len(urls) - failed; opened > 0 {
		fmt.Printf("%s(%d unresolved thread url(s) opened in browser)%s\n", dim, opened, off)
	}
}

func printReadyUrls(urls []string) {
	if len(urls) == 0 {
		fmt.Println("\nNo ready PRs.")
		return
	}
	fmt.Printf("\n%sREADY FOR REVIEW:%s\n%s", green, off, strings.Join(urls, "\n")+"\n")
}
