package main

import (
	"fmt"
	"strings"
	"time"
)

func sendLfrMessage(config *Config, chatUrl, prUrl string) Error {
	_, error := runArgv(config.Lfr.Command, map[string]string{"chat": chatUrl, "url": prUrl})
	return error
}

func lfrRun(results []result, config *Config, doSend bool) (report string, unmapped []string, changed bool) {
	now := time.Now()
	stamp := now.Format(time.RFC3339)
	var builder strings.Builder

	for _, current := range results {
		if !current.lfrEligible || current.codeownersFailed {
			continue
		}
		names := current.requiredTeams
		if len(names) == 0 {
			continue
		}

		var chatUrls []string
		seen := map[string]bool{}
		add := func(url string) {
			if url != "" && !seen[url] {
				seen[url] = true
				chatUrls = append(chatUrls, url)
			}
		}
		for _, name := range names {
			if url := config.chatFor(name); url != "" {
				add(url)
			} else {
				unmapped = append(unmapped, fmt.Sprintf("%s (#%d)", name, current.pullRequest.Number))
			}
		}
		if len(chatUrls) == 0 {
			continue
		}
		for _, url := range config.Lfr.Always {
			add(url)
		}

		sent := config.Lfr.Sent[current.pullRequest.Url]
		if sent == nil {
			sent = map[string]string{}
		}
		var due []string
		for _, url := range chatUrls {
			if config.dueForSend(sent[url], now) {
				due = append(due, url)
			}
		}
		if len(due) == 0 {
			continue
		}

		marker := ""
		if !current.ready {
			marker = fmt.Sprintf("  %s(%d unresolved thread(s))%s", yellow, len(current.unresolvedUrls), off)
		}
		fmt.Fprintf(&builder, "  %s#%d%s  %s%s\n", bold, current.pullRequest.Number, off, current.pullRequest.Url, marker)
		for _, url := range due {
			switch {
			case !doSend:
				fmt.Fprintf(&builder, "    %s-> would send%s  %s\n", dim, off, url)
			case sendLfrMessage(config, url, current.pullRequest.Url) == nil:
				sent[url] = stamp
				changed = true
				fmt.Fprintf(&builder, "    %s-> sent%s  %s\n", green, off, url)
			default:
				fmt.Fprintf(&builder, "    %s-> FAILED%s  %s\n", red, off, url)
			}
		}
		if doSend {
			config.Lfr.Sent[current.pullRequest.Url] = sent
		}
	}
	return builder.String(), unmapped, changed
}
