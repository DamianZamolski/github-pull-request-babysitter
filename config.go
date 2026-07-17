package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	GithubLogin string        `json:"githubLogin"`
	Bots        []string      `json:"bots"`
	Repos       ReposConfig   `json:"repos"`
	OpenThreads bool          `json:"openThreads"`
	OpenCommand []string      `json:"openCommand"`
	Babysit     BabysitConfig `json:"babysit"`
	Lfr         LfrConfig     `json:"lfr"`
	path        string
}

type ReposConfig struct {
	Root      string `json:"root"`
	Worktrees string `json:"worktrees"`
}

type BabysitConfig struct {
	Command          []string `json:"command"`
	ListCommand      []string `json:"listCommand"`
	WorkspaceCommand string   `json:"workspaceCommand"`
	SetupCommand     string   `json:"setupCommand"`
}

type LfrConfig struct {
	Command     []string                     `json:"command"`
	RequiredEnv []string                     `json:"requiredEnv"`
	Always      []string                     `json:"always"`
	Interval    string                       `json:"interval"`
	Chats       ChatsConfig                  `json:"chats"`
	Sent        map[string]map[string]string `json:"sent"`
}

type ChatsConfig struct {
	Users map[string]string `json:"users"`
	Teams map[string]string `json:"teams"`
}

const dailyInterval = "daily"

func defaultConfig() *Config {
	home, _ := os.UserHomeDir()
	return &Config{
		Bots: []string{"cursor", "claude"},
		Repos: ReposConfig{
			Root:      filepath.Join(home, "repos"),
			Worktrees: filepath.Join(home, "repos", ".worktrees"),
		},
		OpenThreads: true,
		OpenCommand: []string{"xdg-open", "{{url}}"},
		Babysit: BabysitConfig{
			Command: []string{
				"cmux", "workspace", "create",
				"--name", "{{task}}",
				"--cwd", "{{cwd}}",
				"--command", "{{command}}",
				"--focus", "false",
			},
			ListCommand:      []string{"cmux", "list-workspaces"},
			WorkspaceCommand: `claude "/pr {{url}}"`,
			SetupCommand:     "pnpm install",
		},
		Lfr: LfrConfig{
			Command:     []string{"msg", "{{chat}}", "LFR {{url}}"},
			RequiredEnv: []string{"STAGING_TOKEN"},
			Always:      []string{},
			Interval:    dailyInterval,
			Chats:       ChatsConfig{Users: map[string]string{}, Teams: map[string]string{}},
			Sent:        map[string]map[string]string{},
		},
	}
}

func configPath() (string, Error) {
	dir, error := os.UserConfigDir()
	if error != nil {
		return "", error
	}
	return filepath.Join(dir, "github-pull-request-babysitter", "config.json"), nil
}

func loadConfig() (*Config, Error) {
	path, error := configPath()
	if error != nil {
		return nil, error
	}
	config := defaultConfig()
	config.path = path

	data, error := os.ReadFile(path)
	if errors.Is(error, os.ErrNotExist) {
		return config, saveConfig(config)
	}
	if error != nil {
		return nil, error
	}
	if error := json.Unmarshal(data, config); error != nil {
		return nil, fmt.Errorf("corrupt %s: %w", path, error)
	}
	config.applyFallbacks()
	if error := config.validateInterval(); error != nil {
		return nil, error
	}
	return config, nil
}

func (c *Config) applyFallbacks() {
	fallback := defaultConfig()
	if len(c.Bots) == 0 {
		c.Bots = fallback.Bots
	}
	if c.Repos.Root == "" {
		c.Repos.Root = fallback.Repos.Root
	}
	if c.Repos.Worktrees == "" {
		c.Repos.Worktrees = fallback.Repos.Worktrees
	}
	if len(c.OpenCommand) == 0 {
		c.OpenCommand = fallback.OpenCommand
	}
	if len(c.Babysit.Command) == 0 {
		c.Babysit.Command = fallback.Babysit.Command
	}
	if len(c.Babysit.ListCommand) == 0 {
		c.Babysit.ListCommand = fallback.Babysit.ListCommand
	}
	if c.Babysit.WorkspaceCommand == "" {
		c.Babysit.WorkspaceCommand = fallback.Babysit.WorkspaceCommand
	}
	if len(c.Lfr.Command) == 0 {
		c.Lfr.Command = fallback.Lfr.Command
	}
	if c.Lfr.Interval == "" {
		c.Lfr.Interval = fallback.Lfr.Interval
	}
	if c.Lfr.Chats.Users == nil {
		c.Lfr.Chats.Users = map[string]string{}
	}
	if c.Lfr.Chats.Teams == nil {
		c.Lfr.Chats.Teams = map[string]string{}
	}
	if c.Lfr.Sent == nil {
		c.Lfr.Sent = map[string]map[string]string{}
	}
	c.Repos.Root = expandHome(c.Repos.Root)
	c.Repos.Worktrees = expandHome(c.Repos.Worktrees)
}

func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, error := os.UserHomeDir()
	if error != nil {
		return path
	}
	return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(path, "~"), "/"))
}

func (c *Config) validateInterval() Error {
	if c.Lfr.Interval == dailyInterval {
		return nil
	}
	duration, error := time.ParseDuration(c.Lfr.Interval)
	if error != nil || duration <= 0 {
		return fmt.Errorf("bad lfr.interval %q in %s: want %q or a positive Go duration like \"6h\"", c.Lfr.Interval, c.path, dailyInterval)
	}
	return nil
}

func (c *Config) dueForSend(lastSent string, now time.Time) bool {
	if lastSent == "" {
		return true
	}
	previous, error := time.Parse(time.RFC3339, lastSent)
	if error != nil {
		return true
	}
	if c.Lfr.Interval == dailyInterval {
		return !sameLocalDay(previous, now)
	}
	duration, error := time.ParseDuration(c.Lfr.Interval)
	if error != nil {
		return true
	}
	return now.Sub(previous) >= duration
}

func sameLocalDay(a, b time.Time) bool {
	aYear, aMonth, aDay := a.Local().Date()
	bYear, bMonth, bDay := b.Local().Date()
	return aYear == bYear && aMonth == bMonth && aDay == bDay
}

func (c *Config) chatFor(name string) string {
	if url := c.Lfr.Chats.Users[name]; url != "" {
		return url
	}
	return c.Lfr.Chats.Teams[name]
}

func saveConfig(config *Config) Error {
	if error := os.MkdirAll(filepath.Dir(config.path), 0o755); error != nil {
		return error
	}
	data, error := json.MarshalIndent(config, "", "  ")
	if error != nil {
		return error
	}
	temporary := config.path + ".tmp"
	if error := os.WriteFile(temporary, append(data, '\n'), 0o644); error != nil {
		return error
	}
	return os.Rename(temporary, config.path)
}
