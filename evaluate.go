package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type result struct {
	pullRequest      pullRequest
	ready            bool
	lfrEligible      bool
	reasons          []string
	unresolvedUrls   []string
	resolvedOutdated []string
	readyHuman       string
	teams            []string
	requiredTeams    []string
	codeownersFailed bool
	individualLogins []string
	individuals      string
	branch           string
	retriggered      []string
}

type progress struct {
	mutex sync.Mutex
	total int
	done  int
}

func (p *progress) begin(target pullRequest) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	fmt.Fprintf(os.Stderr, "  %s· evaluating #%d %s%s\n", dim, target.Number, target.repo(), off)
}

func (p *progress) finish(target pullRequest) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.done++
	fmt.Fprintf(os.Stderr, "  %s✓ [%d/%d] #%d%s\n", green, p.done, p.total, target.Number, off)
}

func botBase(login string) string {
	return strings.ToLower(strings.TrimSuffix(login, "[bot]"))
}

func isBot(login string, bots []string) bool {
	base := botBase(login)
	for _, bot := range bots {
		if bot == base {
			return true
		}
	}
	return false
}

func botCovered(bot, since string, reviews reviewsResponse, comments commentsResponse, myLogin string) bool {
	if since == "" {
		return true
	}
	for _, review := range reviews.Reviews {
		if botBase(review.Author.Login) == bot && review.SubmittedAt >= since {
			return true
		}
	}
	needle := "@" + bot + " review"
	for _, comment := range comments.Comments {
		if botBase(comment.Author.Login) == bot && comment.CreatedAt >= since {
			return true
		}
		if comment.Author.Login == myLogin && comment.CreatedAt >= since &&
			strings.Contains(strings.ToLower(comment.Body), needle) {
			return true
		}
	}
	return false
}

func retriggerBots(target pullRequest, lastPush string, reviews reviewsResponse, comments commentsResponse, myLogin string, config *Config, dry bool) []string {
	var posted []string
	for _, bot := range config.Bots {
		if botCovered(bot, lastPush, reviews, comments, myLogin) {
			continue
		}
		if dry {
			posted = append(posted, bot)
			continue
		}
		if commentOnPullRequest(target, "@"+bot+" review") {
			posted = append(posted, bot)
		}
	}
	return posted
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func maxString(current, candidate string) string {
	if candidate > current {
		return candidate
	}
	return current
}

func humanDuration(seconds int64) string {
	switch {
	case seconds >= 86400:
		days, hours := seconds/86400, (seconds%86400)/3600
		if hours > 0 {
			return fmt.Sprintf("%dd %dh", days, hours)
		}
		return fmt.Sprintf("%dd", days)
	case seconds >= 3600:
		hours, minutes := seconds/3600, (seconds%3600)/60
		if minutes > 0 {
			return fmt.Sprintf("%dh %dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", seconds/60)
	}
}

func epoch(iso string) (int64, bool) {
	parsed, error := time.Parse(time.RFC3339, iso)
	if error != nil {
		return 0, false
	}
	return parsed.Unix(), true
}

func evaluate(target pullRequest, myLogin string, cache *codeownersCache, config *Config, dry bool) result {
	owner, name := target.ownerName()

	var (
		rollup   rollupResponse
		latest   latestReviewsResponse
		reviews  reviewsResponse
		comments commentsResponse
		requests reviewRequestsResponse
		commits  commitsResponse
		head     headRefResponse
		base     baseRefResponse
		threads  []reviewThread

		waitGroup sync.WaitGroup
	)

	waitGroup.Add(9)
	go func() { defer waitGroup.Done(); viewPullRequest(target, "statusCheckRollup", &rollup) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "latestReviews", &latest) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "reviews", &reviews) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "comments", &comments) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "reviewRequests", &requests) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "commits", &commits) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "headRefName", &head) }()
	go func() { defer waitGroup.Done(); viewPullRequest(target, "baseRefName", &base) }()
	go func() { defer waitGroup.Done(); threads = fetchThreads(owner, name, target.Number) }()
	waitGroup.Wait()

	evaluated := result{pullRequest: target, branch: head.HeadRefName}

	var unresolvedUrls []string
	for _, thread := range threads {
		if thread.isResolved {
			continue
		}
		if thread.isOutdated && isBot(thread.author, config.Bots) {
			if dry || resolveReviewThread(thread.id) {
				evaluated.resolvedOutdated = append(evaluated.resolvedOutdated, thread.url)
			}
			continue
		}
		unresolvedUrls = append(unresolvedUrls, thread.url)
	}
	evaluated.unresolvedUrls = unresolvedUrls

	var failing []string
	anchor := ""
	for _, current := range rollup.StatusCheckRollup {
		state := strings.ToUpper(firstNonEmpty(current.Conclusion, current.State, current.Status, "PENDING"))
		if state != "SUCCESS" && state != "SKIPPED" && state != "NEUTRAL" {
			label := firstNonEmpty(current.Name, current.Context, "check")
			failing = append(failing, fmt.Sprintf("%s: %s", label, state))
		}
		anchor = maxString(anchor, maxString(maxString(current.CompletedAt, current.CreatedAt), current.StartedAt))
	}

	var changers []string
	for _, review := range latest.LatestReviews {
		if review.State == "CHANGES_REQUESTED" {
			changers = append(changers, review.Author.Login)
		}
	}

	lastPush := ""
	for _, commit := range commits.Commits {
		lastPush = maxString(lastPush, commit.CommittedDate)
	}
	evaluated.retriggered = retriggerBots(target, lastPush, reviews, comments, myLogin, config, dry)

	var reasons []string
	if target.IsDraft {
		reasons = append(reasons, "draft")
	}
	if len(failing) > 0 {
		reasons = append(reasons, "checks: "+strings.Join(failing, "; "))
	}
	if len(unresolvedUrls) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d unresolved thread(s):", len(unresolvedUrls)))
	}
	if len(changers) > 0 {
		reasons = append(reasons, "changes requested by "+strings.Join(changers, ", "))
	}
	evaluated.reasons = reasons

	evaluated.ready = len(reasons) == 0
	evaluated.lfrEligible = !target.IsDraft && len(failing) == 0 && len(changers) == 0

	if anchor == "" {
		anchor = lastPush
	}
	var readySeconds int64
	if at, ok := epoch(anchor); ok {
		readySeconds = time.Now().Unix() - at
		if readySeconds < 0 {
			readySeconds = 0
		}
	}
	evaluated.readyHuman = humanDuration(readySeconds)

	for _, request := range requests.ReviewRequests {
		switch request.Typename {
		case "Team":
			evaluated.teams = append(evaluated.teams, request.Name)
		case "User":
			evaluated.individualLogins = append(evaluated.individualLogins, request.Login)
		}
	}
	evaluated.individuals = strings.Join(evaluated.individualLogins, ", ")

	if required, ok := requiredTeams(target, base.BaseRefName, evaluated.teams, cache); ok {
		evaluated.requiredTeams = required
	} else {
		evaluated.codeownersFailed = true
		fmt.Fprintf(os.Stderr, "  %swarn: couldn't resolve code owners for #%d %s — LFR skipped%s\n",
			yellow, target.Number, target.repo(), off)
	}

	return evaluated
}

func evaluateAll(pullRequests []pullRequest, myLogin string, config *Config, dry bool) []result {
	fmt.Fprintf(os.Stderr, "%s-> evaluating %d PR(s)…%s\n", bold, len(pullRequests), off)
	tracker := &progress{total: len(pullRequests)}
	results := make([]result, len(pullRequests))
	cache := newCodeownersCache()

	var waitGroup sync.WaitGroup
	waitGroup.Add(len(pullRequests))
	for i, target := range pullRequests {
		go func(i int, target pullRequest) {
			defer waitGroup.Done()
			tracker.begin(target)
			results[i] = evaluate(target, myLogin, cache, config, dry)
			tracker.finish(target)
		}(i, target)
	}
	waitGroup.Wait()
	return results
}
