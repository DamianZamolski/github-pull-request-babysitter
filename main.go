package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	if error := run(os.Args[1:]); error != nil {
		fmt.Fprintln(os.Stderr, "error:", error)
		os.Exit(1)
	}
}

func run(argv []string) Error {
	in, error := parseArgs(argv)
	if error != nil {
		return error
	}
	if in.help {
		fmt.Println(helpText)
		return nil
	}

	config, error := loadConfig()
	if error != nil {
		return error
	}
	if error := checkTools(in, config); error != nil {
		return error
	}

	initColors()
	doSend := in.sendLfr && !in.dry

	myLogin := config.GithubLogin
	if login := currentLogin(); login != "" {
		myLogin = login
	}

	pullRequests, error := searchPullRequests()
	if error != nil {
		return error
	}
	pullRequests = filterRepo(pullRequests, in.repo)
	if len(pullRequests) == 0 {
		fmt.Println("0 open PRs.")
		return nil
	}

	results := evaluateAll(pullRequests, myLogin, config, in.dry)

	built := buildReport(results)
	printReport(built, in.dry)
	if !in.dry {
		openUrls(built.unresolvedUrls, config)
	}
	printReadyUrls(built.readyUrls)

	lfrReport, unmapped, changed := lfrRun(results, config, doSend)
	if lfrReport != "" {
		header := "LFR PLAN (dry — pass --lfr to send):"
		if doSend {
			header = "LFR SENT:"
		}
		fmt.Printf("\n%s%s%s\n%s", yellow, header, off, lfrReport)
	}
	if len(unmapped) > 0 {
		fmt.Printf("\n%sLFR UNMAPPED reviewers (add to lfr.chats in %s):%s\n", red, config.path, off)
		for _, name := range unmapped {
			fmt.Printf("  - %s\n", name)
		}
	}
	if changed {
		if error := saveConfig(config); error != nil {
			fmt.Fprintf(os.Stderr, "warn: could not write %s: %v\n", config.path, error)
		}
	}

	spawnBabysitters(built.notReadyResults, config, in.dry)
	return nil
}

func filterRepo(pullRequests []pullRequest, filter string) []pullRequest {
	if filter == "" {
		return pullRequests
	}
	var kept []pullRequest
	for _, target := range pullRequests {
		if target.matchesRepo(filter) {
			kept = append(kept, target)
		}
	}
	return kept
}

func checkTools(in input, config *Config) Error {
	for _, tool := range []string{"gh", "git"} {
		if _, error := exec.LookPath(tool); error != nil {
			return fmt.Errorf("'%s' not found on PATH", tool)
		}
	}
	if !in.sendLfr || in.dry {
		return nil
	}
	if len(config.Lfr.Command) > 0 {
		if _, error := exec.LookPath(config.Lfr.Command[0]); error != nil {
			return fmt.Errorf("--lfr needs '%s' on PATH (lfr.command in %s)", config.Lfr.Command[0], config.path)
		}
	}
	for _, name := range config.Lfr.RequiredEnv {
		if os.Getenv(name) == "" {
			return fmt.Errorf("--lfr needs $%s (lfr.requiredEnv in %s)", name, config.path)
		}
	}
	return nil
}
