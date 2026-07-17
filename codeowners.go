package main

import (
	"regexp"
	"strings"
	"sync"
)

type codeownersRule struct {
	pattern *regexp.Regexp
	teams   []string
}

func codeownersPatternToRegexp(pattern string) *regexp.Regexp {
	if pattern == "" {
		return nil
	}
	anchored := strings.HasPrefix(pattern, "/") ||
		strings.Contains(strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/"), "/")
	trimmed := strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/")

	var builder strings.Builder
	builder.WriteString("^")
	if !anchored {
		builder.WriteString("(?:.*/)?")
	}
	runes := []rune(trimmed)
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '*':
			if i+1 < len(runes) && runes[i+1] == '*' {
				i++
				if i+1 < len(runes) && runes[i+1] == '/' {
					builder.WriteString("(?:.*/)?")
					i++
				} else {
					builder.WriteString(".*")
				}
			} else {
				builder.WriteString("[^/]*")
			}
		case '?':
			builder.WriteString("[^/]")
		default:
			builder.WriteString(regexp.QuoteMeta(string(runes[i])))
		}
	}
	builder.WriteString("(?:/.*)?$")
	compiled, error := regexp.Compile(builder.String())
	if error != nil {
		return nil
	}
	return compiled
}

func parseCodeowners(text string) []codeownersRule {
	var rules []codeownersRule
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		pattern := codeownersPatternToRegexp(fields[0])
		if pattern == nil {
			continue
		}
		var teams []string
		for _, owner := range fields[1:] {
			if strings.HasPrefix(owner, "@") && strings.Contains(owner, "/") {
				if slug := strings.ToLower(owner[strings.Index(owner, "/")+1:]); slug != "" {
					teams = append(teams, slug)
				}
			}
		}
		rules = append(rules, codeownersRule{pattern: pattern, teams: teams})
	}
	return rules
}

func teamOwnerSlugs(rules []codeownersRule, path string) []string {
	var owners []string
	for _, rule := range rules {
		if rule.pattern.MatchString(path) {
			owners = rule.teams
		}
	}
	return owners
}

type codeownersCache struct {
	mutex   sync.Mutex
	entries map[string]codeownersEntry
}

type codeownersEntry struct {
	rules []codeownersRule
	ok    bool
}

func newCodeownersCache() *codeownersCache {
	return &codeownersCache{entries: map[string]codeownersEntry{}}
}

func (c *codeownersCache) rules(owner, name, ref string) ([]codeownersRule, bool) {
	key := owner + "/" + name + "@" + ref
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if entry, ok := c.entries[key]; ok {
		return entry.rules, entry.ok
	}
	text, ok := fetchCodeownersFile(owner, name, ref)
	entry := codeownersEntry{ok: ok}
	if ok {
		entry.rules = parseCodeowners(text)
	}
	c.entries[key] = entry
	return entry.rules, entry.ok
}

func requiredTeams(target pullRequest, baseRef string, pendingTeams []string, cache *codeownersCache) ([]string, bool) {
	if len(pendingTeams) == 0 {
		return nil, true
	}
	files, filesOk := changedFiles(target)
	if !filesOk {
		return nil, false
	}
	owner, name := target.ownerName()
	rules, rulesOk := cache.rules(owner, name, baseRef)
	if !rulesOk {
		return nil, false
	}
	owners := map[string]bool{}
	for _, file := range files {
		for _, slug := range teamOwnerSlugs(rules, file) {
			owners[slug] = true
		}
	}
	var required []string
	for _, team := range pendingTeams {
		if owners[strings.ToLower(team)] {
			required = append(required, team)
		}
	}
	return required, true
}
