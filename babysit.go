package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var clickupTaskPattern = regexp.MustCompile(`(?i)CLK-[A-Za-z0-9]+`)

func taskIdFor(branch string) string {
	if match := clickupTaskPattern.FindString(branch); match != "" {
		return match
	}
	return strings.NewReplacer("/", "-", " ", "-").Replace(branch)
}

func findWorktree(repoPath, branch string) string {
	output, error := captureOutput("git", "-C", repoPath, "worktree", "list", "--porcelain")
	if error != nil {
		return ""
	}
	path := ""
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "branch "):
			if strings.TrimPrefix(line, "branch ") == "refs/heads/"+branch {
				return path
			}
		}
	}
	return ""
}

func addWorktree(repoPath, worktreePath, branch string) bool {
	_, _ = captureOutput("git", "-C", repoPath, "fetch", "origin", branch)
	if exec.Command("git", "-C", repoPath, "worktree", "add", worktreePath, branch).Run() == nil {
		return true
	}
	return exec.Command("git", "-C", repoPath, "worktree", "add", "--track", "-b", branch,
		worktreePath, "origin/"+branch).Run() == nil
}

func spawnBabysitters(notReady []result, config *Config, dry bool) {
	if len(notReady) == 0 {
		return
	}
	fmt.Printf("\n%sBABYSIT:%s\n", yellow, off)
	existingWorkspaces, _ := runArgv(config.Babysit.ListCommand, nil)

	for _, current := range notReady {
		url := current.pullRequest.Url
		_, name := current.pullRequest.ownerName()
		repoPath := filepath.Join(config.Repos.Root, name)

		if info, error := os.Stat(repoPath); error != nil || !info.IsDir() {
			fmt.Printf("  %s- no repo %s — skipped %s%s\n", red, repoPath, url, off)
			continue
		}
		branch := current.branch
		if branch == "" {
			fmt.Printf("  %s- no branch for %s — skipped%s\n", red, url, off)
			continue
		}
		taskId := taskIdFor(branch)

		if existingWorkspaces != "" && strings.Contains(existingWorkspaces, taskId) {
			fmt.Printf("  %s- babysit already running for %s — skipped%s\n", dim, taskId, off)
			continue
		}

		workingDirectory := findWorktree(repoPath, branch)
		fresh := false
		if workingDirectory == "" {
			workingDirectory = filepath.Join(config.Repos.Worktrees, name, taskId)
			if !dry && !addWorktree(repoPath, workingDirectory, branch) {
				fmt.Printf("  %s- worktree add failed for %s — skipped%s\n", red, taskId, off)
				continue
			}
			fresh = true
		}

		workspaceCommand := expandTemplate(config.Babysit.WorkspaceCommand, map[string]string{"url": url})
		if fresh && config.Babysit.SetupCommand != "" {
			workspaceCommand = config.Babysit.SetupCommand + " && " + workspaceCommand
		}
		values := map[string]string{
			"task":    taskId,
			"cwd":     workingDirectory,
			"command": workspaceCommand,
			"url":     url,
		}

		if dry {
			fmt.Printf("  %s-> would babysit%s %s  %s(%s)%s\n", dim, off, taskId, dim, workingDirectory, off)
			fmt.Printf("     %s%s%s\n", dim, describeArgv(config.Babysit.Command, values), off)
			continue
		}
		if _, error := runArgv(config.Babysit.Command, values); error == nil {
			fmt.Printf("  %s->%s babysit %s  %s(%s)%s\n", green, off, taskId, dim, workingDirectory, off)
		} else {
			fmt.Printf("  %s- babysit spawn failed for %s%s\n", red, taskId, off)
		}
	}
}
