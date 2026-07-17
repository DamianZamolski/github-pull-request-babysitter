package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type pullRequest struct {
	Url        string `json:"url"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	IsDraft bool   `json:"isDraft"`
}

func (p pullRequest) repo() string { return p.Repository.NameWithOwner }

func (p pullRequest) ownerName() (string, string) {
	repository := p.Repository.NameWithOwner
	owner, name := repository, repository
	if index := strings.Index(repository, "/"); index >= 0 {
		owner = repository[:index]
		name = repository[index+1:]
	}
	return owner, name
}

func (p pullRequest) matchesRepo(filter string) bool {
	if filter == "" {
		return true
	}
	_, name := p.ownerName()
	return p.repo() == filter || name == filter
}

type check struct {
	Name        string `json:"name"`
	Context     string `json:"context"`
	Conclusion  string `json:"conclusion"`
	State       string `json:"state"`
	Status      string `json:"status"`
	CompletedAt string `json:"completedAt"`
	CreatedAt   string `json:"createdAt"`
	StartedAt   string `json:"startedAt"`
}

type rollupResponse struct {
	StatusCheckRollup []check `json:"statusCheckRollup"`
}

type latestReviewsResponse struct {
	LatestReviews []struct {
		State  string `json:"state"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
	} `json:"latestReviews"`
}

type reviewsResponse struct {
	Reviews []struct {
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		State       string `json:"state"`
		SubmittedAt string `json:"submittedAt"`
	} `json:"reviews"`
}

type commentsResponse struct {
	Comments []struct {
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		Body      string `json:"body"`
		CreatedAt string `json:"createdAt"`
	} `json:"comments"`
}

type reviewRequestsResponse struct {
	ReviewRequests []struct {
		Typename string `json:"__typename"`
		Name     string `json:"name"`
		Login    string `json:"login"`
	} `json:"reviewRequests"`
}

type commitsResponse struct {
	Commits []struct {
		CommittedDate string `json:"committedDate"`
	} `json:"commits"`
}

type headRefResponse struct {
	HeadRefName string `json:"headRefName"`
}

type baseRefResponse struct {
	BaseRefName string `json:"baseRefName"`
}

type threadsResponse struct {
	Data struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					Nodes []struct {
						ID         string `json:"id"`
						IsResolved bool   `json:"isResolved"`
						IsOutdated bool   `json:"isOutdated"`
						Root       struct {
							Nodes []struct {
								Author struct {
									Login string `json:"login"`
								} `json:"author"`
							} `json:"nodes"`
						} `json:"root"`
						Last struct {
							Nodes []struct {
								Url string `json:"url"`
							} `json:"nodes"`
						} `json:"last"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

type reviewThread struct {
	id         string
	isResolved bool
	isOutdated bool
	author     string
	url        string
}

func captureOutput(name string, args ...string) (string, Error) {
	output, error := exec.Command(name, args...).Output()
	return string(output), error
}

func searchPullRequests() ([]pullRequest, Error) {
	output, error := captureOutput("gh", "search", "prs", "--author=@me", "--state=open",
		"--json", "url,repository,number,title,isDraft")
	if error != nil {
		return nil, fmt.Errorf("gh search prs failed: %w", error)
	}
	var pullRequests []pullRequest
	if error := json.Unmarshal([]byte(output), &pullRequests); error != nil {
		return nil, fmt.Errorf("cannot parse gh output: %w", error)
	}
	return pullRequests, nil
}

func currentLogin() string {
	output, error := captureOutput("gh", "api", "user", "--jq", ".login")
	if error != nil {
		return ""
	}
	return strings.TrimSpace(output)
}

func viewPullRequest(target pullRequest, fields string, destination any) {
	output, error := captureOutput("gh", "pr", "view", strconv.Itoa(target.Number), "--repo", target.repo(), "--json", fields)
	if error != nil {
		return
	}
	_ = json.Unmarshal([]byte(output), destination)
}

func fetchThreads(owner, name string, number int) []reviewThread {
	query := `query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){pullRequest(number:$n){reviewThreads(first:100){nodes{id isResolved isOutdated root:comments(first:1){nodes{author{login}}} last:comments(last:1){nodes{url}}}}}}}`
	output, error := captureOutput("gh", "api", "graphql",
		"-f", "query="+query,
		"-F", "o="+owner, "-F", "r="+name, "-F", "n="+strconv.Itoa(number))
	if error != nil {
		return nil
	}
	var response threadsResponse
	if json.Unmarshal([]byte(output), &response) != nil {
		return nil
	}
	var threads []reviewThread
	for _, node := range response.Data.Repository.PullRequest.ReviewThreads.Nodes {
		thread := reviewThread{id: node.ID, isResolved: node.IsResolved, isOutdated: node.IsOutdated, url: "(no url)"}
		if len(node.Root.Nodes) > 0 {
			thread.author = node.Root.Nodes[0].Author.Login
		}
		if comments := node.Last.Nodes; len(comments) > 0 && comments[len(comments)-1].Url != "" {
			thread.url = comments[len(comments)-1].Url
		}
		threads = append(threads, thread)
	}
	return threads
}

func resolveReviewThread(id string) bool {
	query := `mutation($id:ID!){resolveReviewThread(input:{threadId:$id}){thread{isResolved}}}`
	return exec.Command("gh", "api", "graphql", "-f", "query="+query, "-F", "id="+id).Run() == nil
}

func commentOnPullRequest(target pullRequest, body string) bool {
	return exec.Command("gh", "pr", "comment", strconv.Itoa(target.Number),
		"--repo", target.repo(), "--body", body).Run() == nil
}

func changedFiles(target pullRequest) ([]string, bool) {
	output, error := captureOutput("gh", "pr", "diff", strconv.Itoa(target.Number), "--repo", target.repo(), "--name-only")
	if error != nil {
		return nil, false
	}
	var files []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files, true
}

func fetchCodeownersFile(owner, name, ref string) (string, bool) {
	for _, candidate := range []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"} {
		path := fmt.Sprintf("repos/%s/%s/contents/%s", owner, name, candidate)
		if ref != "" {
			path += "?ref=" + ref
		}
		output, error := captureOutput("gh", "api", path, "-H", "Accept: application/vnd.github.raw")
		if error == nil && strings.TrimSpace(output) != "" {
			return output, true
		}
	}
	return "", false
}
