package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitHub access for "garage status".
//
// GitHub is read through the gh command (#19 decision): Garage never stores
// or handles a token. An invocation makes one primary query and at most one
// follow-up query. When the project configures stacked pull requests (E12),
// the primary query also reads the trusted stack configuration and the
// configured stacks' registries; the follow-up reads body-declared governing
// issues and any registry-authorized predecessor PR chain. The runner refuses anything that
// is not a read-only query, so status can never write GitHub state, and status
// never waits, retries, or polls.

// statusGHTimeout bounds each GitHub read an invocation makes.
const statusGHTimeout = 30 * time.Second

// statusQuery is the first request status sends to GitHub. It reads the
// repository's default branch and one issue or pull request. Only the
// project that configures stacked pull requests (E12) also reads, in the same
// query, .garage/config.yaml on the default branch and on the integration
// branch, which are the trusted stack configuration, and the registry issue of
// every configured stack that is not completed (at most maxReadStacks). For an
// issue, it also reads the pull requests that close it and the pull requests
// that mention it, with their bodies, so a PR naming that issue in its
// "## Governing issue" section is found. For a pull request, it reads reviews,
// the head check state, and the issues it closes, with their comments.
const statusQuery = `query($owner: String!, $name: String!, $number: Int!, $includeStacks: Boolean!, $integrationRef: String!, $r0: Int!, $i0: Boolean!, $r1: Int!, $i1: Boolean!, $r2: Int!, $i2: Boolean!, $r3: Int!, $i3: Boolean!) {
  repository(owner: $owner, name: $name) {
    defaultBranchRef { name stackConfig: target @include(if: $includeStacks) { ...ConfigFile } }
    stackIntegrationRef: ref(qualifiedName: $integrationRef) @include(if: $includeStacks) { target { ...ConfigFile } }
    stackRegistry0: issueOrPullRequest(number: $r0) @include(if: $i0) { ...StackRegistry }
    stackRegistry1: issueOrPullRequest(number: $r1) @include(if: $i1) { ...StackRegistry }
    stackRegistry2: issueOrPullRequest(number: $r2) @include(if: $i2) { ...StackRegistry }
    stackRegistry3: issueOrPullRequest(number: $r3) @include(if: $i3) { ...StackRegistry }
    issueOrPullRequest(number: $number) {
      __typename
      ... on Issue {
        number title url state closedAt
        comments(last: 100) { totalCount pageInfo { hasPreviousPage } nodes { ...WorkflowComment } }
        closedByPullRequestsReferences(first: 10, includeClosedPrs: true) { nodes { number url state mergedAt } }
        timelineItems(itemTypes: [CROSS_REFERENCED_EVENT], last: 50) { totalCount nodes { ... on CrossReferencedEvent { isCrossRepository source { __typename ... on PullRequest { number url state mergedAt body } } } } }
      }
      ... on PullRequest {
        number title url state body merged mergedAt baseRefName baseRefOid headRefName headRefOid
        author { login __typename }
        headRepository { nameWithOwner } baseRepository { nameWithOwner }
        mergeCommit { oid }
        comments(last: 100) { totalCount pageInfo { hasPreviousPage } nodes { ...WorkflowComment } }
        reviews(last: 100) { nodes { state submittedAt url authorAssociation author { login __typename } commit { oid } comments { totalCount } } }
        commits(last: 1) { nodes { commit { oid statusCheckRollup { state } } } }
        closingIssuesReferences(first: 5) { totalCount nodes { number url state comments(last: 100) { totalCount pageInfo { hasPreviousPage } nodes { ...WorkflowComment } } } }
      }
    }
  }
}
fragment WorkflowComment on IssueComment { url body createdAt lastEditedAt authorAssociation author { login __typename } }
fragment ConfigFile on GitObject { ... on Commit { file(path: ".garage/config.yaml") { object { ... on Blob { text } } } } }
fragment StackRegistry on IssueOrPullRequest { __typename ... on Issue { comments(last: 100) { totalCount pageInfo { hasPreviousPage } nodes { ...WorkflowComment } } } }`

// maxGoverningIssues bounds how many body-declared governing issues the
// follow-up read fetches. Any beyond it are reported as not read.
const maxGoverningIssues = 5

// governingIssuesQuery builds the follow-up read: the issues a pull request's
// "## Governing issue" section names, with their comments, one aliased field
// per issue. Only the issue numbers vary, and they are passed as variables.
func governingIssuesQuery(count int) string {
	var vars, fields strings.Builder
	for i := 0; i < count; i++ {
		fmt.Fprintf(&vars, ", $n%d: Int!", i)
		fmt.Fprintf(&fields, `
    i%d: issueOrPullRequest(number: $n%d) {
      __typename
      ... on Issue { number url state comments(last: 100) { totalCount pageInfo { hasPreviousPage } nodes { ...WorkflowComment } } timelineItems(itemTypes: [CROSS_REFERENCED_EVENT], last: 50) { totalCount nodes { ... on CrossReferencedEvent { isCrossRepository source { __typename ... on PullRequest { number url state merged mergedAt body baseRefName headRefName headRepository { nameWithOwner } baseRepository { nameWithOwner } } } } } } }
      ... on PullRequest { number url state merged mergedAt body baseRefName headRefName headRepository { nameWithOwner } baseRepository { nameWithOwner } }
    }`, i, i)
	}
	return `query($owner: String!, $name: String!` + vars.String() + `) {
  repository(owner: $owner, name: $name) {` + fields.String() + `
  }
}
fragment WorkflowComment on IssueComment { url body createdAt lastEditedAt authorAssociation author { login __typename } }`
}

// ghRunner runs gh with args and returns its standard output and standard
// error.
type ghRunner func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)

func runGH(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// errGHNotReadOnly reports a GitHub request that status refuses to send.
var errGHNotReadOnly = errors.New("refusing a GitHub request that is not a read-only GraphQL query")

var graphQLWritePattern = regexp.MustCompile(`\b(mutation|subscription)\b`)

// readOnlyGH wraps run so that only a read-only "gh api graphql" query can
// be sent. Any other gh invocation is refused before gh is run.
func readOnlyGH(run ghRunner) ghRunner {
	return func(ctx context.Context, args ...string) ([]byte, []byte, error) {
		if err := checkReadOnlyGHArgs(args); err != nil {
			return nil, nil, err
		}
		return run(ctx, args...)
	}
}

// checkReadOnlyGHArgs accepts only "gh api graphql" with field flags, an
// optional --hostname, and exactly one query that is a GraphQL query
// operation. A method override, an input file, a mutation, or a subscription
// is refused.
func checkReadOnlyGHArgs(args []string) error {
	if len(args) < 2 || args[0] != "api" || args[1] != "graphql" {
		return errGHNotReadOnly
	}
	queries := 0
	for i := 2; i < len(args); i++ {
		switch flag := args[i]; flag {
		case "-f", "-F", "--raw-field", "--field", "--hostname":
			if i+1 >= len(args) {
				return errGHNotReadOnly
			}
			i++
			if flag == "--hostname" {
				continue
			}
			if value, ok := strings.CutPrefix(args[i], "query="); ok {
				query := strings.TrimSpace(value)
				if !strings.HasPrefix(query, "query") || graphQLWritePattern.MatchString(query) {
					return errGHNotReadOnly
				}
				queries++
			}
		default:
			return errGHNotReadOnly
		}
	}
	if queries != 1 {
		return errGHNotReadOnly
	}
	return nil
}

// ghRepository names a GitHub repository.
type ghRepository struct {
	Host  string
	Owner string
	Name  string
}

// githubRepository derives the GitHub repository from the "origin" remote of
// the repository in dir, locally and without network access.
//
// Only a supported integrated forge host is returned: github.com, or the
// GitHub Enterprise Server host the operator designates in gh's GH_HOST
// environment variable, read through getenv (#243). Any other host is refused
// here, before gh is ever invoked. GH_HOST is the operator's declaration;
// Garage does not verify that the host is GitHub Enterprise Server.
func githubRepository(ctx context.Context, dir string, git gitRunner, getenv func(string) string) (ghRepository, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	out, err := git(ctx, dir, "config", "--get", "remote.origin.url")
	if err != nil {
		return ghRepository{}, errors.New("the repository has no origin remote")
	}
	parts := strings.Split(normalizeRemoteURL(string(out)), "/")
	if len(parts) != 3 || parts[0] == "path" || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return ghRepository{}, errors.New("the origin remote does not name a GitHub repository as host/owner/name")
	}
	if !supportedForgeHost(parts[0], getenv) {
		return ghRepository{}, fmt.Errorf("%w: the origin host %s is not github.com or the GitHub Enterprise Server host named by GH_HOST",
			errUnsupportedForgeHost, parts[0])
	}
	return ghRepository{Host: parts[0], Owner: parts[1], Name: parts[2]}, nil
}

// errUnsupportedForgeHost reports an origin host that is not a supported
// integrated forge, refused before gh is invoked.
var errUnsupportedForgeHost = errors.New("not a supported integrated forge")

// githubDotCom is the GitHub host status always reads.
const githubDotCom = "github.com"

// supportedForgeHost reports whether host, already normalized by
// normalizeRemoteURL, is github.com or the host named by GH_HOST.
func supportedForgeHost(host string, getenv func(string) string) bool {
	if host == githubDotCom {
		return true
	}
	if getenv == nil {
		return false
	}
	designated := normalizeGHHost(getenv("GH_HOST"))
	return designated != "" && designated == host
}

// normalizeGHHost reduces a GH_HOST value to a lower-case host name, without
// scheme, user information, port, or path, so that it compares with an origin
// host normalized by normalizeRemoteURL. It returns "" when nothing usable
// remains.
func normalizeGHHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "//" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// errGitHubNotConsulted reports that status could not read GitHub. The view
// it printed then reports no workflow state and no eligibility.
var errGitHubNotConsulted = errors.New("GitHub was not consulted")

// ghUnavailable describes why GitHub could not be read.
type ghUnavailable struct{ reason string }

func (e ghUnavailable) Error() string { return e.reason }

// errStatusNotFound reports that the number names no issue or pull request.
var errStatusNotFound = errors.New("no issue or pull request has that number")

// GitHub GraphQL response types. Only the fields status reads are decoded.

type ghActor struct {
	Login    string `json:"login"`
	Typename string `json:"__typename"`
}

type ghComment struct {
	URL               string     `json:"url"`
	Body              string     `json:"body"`
	CreatedAt         time.Time  `json:"createdAt"`
	LastEditedAt      *time.Time `json:"lastEditedAt"`
	AuthorAssociation string     `json:"authorAssociation"`
	Author            *ghActor   `json:"author"`
}

type ghComments struct {
	TotalCount int `json:"totalCount"`
	PageInfo   struct {
		HasPreviousPage bool `json:"hasPreviousPage"`
	} `json:"pageInfo"`
	Nodes []ghComment `json:"nodes"`
}

type ghLinkedPR struct {
	Number   int        `json:"number"`
	URL      string     `json:"url"`
	State    string     `json:"state"`
	MergedAt *time.Time `json:"mergedAt"`
}

type ghReview struct {
	State             string     `json:"state"`
	SubmittedAt       *time.Time `json:"submittedAt"`
	URL               string     `json:"url"`
	AuthorAssociation string     `json:"authorAssociation"`
	Author            *ghActor   `json:"author"`
	Commit            *struct {
		Oid string `json:"oid"`
	} `json:"commit"`
	Comments struct {
		TotalCount int `json:"totalCount"`
	} `json:"comments"`
}

type ghClosingIssue struct {
	Number        int        `json:"number"`
	URL           string     `json:"url"`
	State         string     `json:"state"`
	Comments      ghComments `json:"comments"`
	TimelineItems *struct {
		TotalCount int                `json:"totalCount"`
		Nodes      []ghCrossReference `json:"nodes"`
	} `json:"timelineItems"`
}

type ghStatusPR struct {
	Number      int
	URL         string
	State       string
	Merged      bool
	MergedAt    *time.Time
	Body        string
	BaseRefName string
	HeadRefName string
	// The repositories that own the base and head refs, as "owner/name".
	// Empty when GitHub did not return one, for example a deleted fork.
	BaseRepository string
	HeadRepository string
}

// ghRepositoryName is the repository that owns one of a pull request's refs.
// A branch name alone does not identify a branch: a fork may hold a branch
// with the same name.
type ghRepositoryName struct {
	NameWithOwner string `json:"nameWithOwner"`
}

func (r *ghRepositoryName) name() string {
	if r == nil {
		return ""
	}
	return r.NameWithOwner
}

// ghCrossReference is a pull request that mentions an issue.
type ghCrossReference struct {
	IsCrossRepository bool                    `json:"isCrossRepository"`
	Source            *ghCrossReferenceSource `json:"source"`
}

type ghCrossReferenceSource struct {
	Typename       string            `json:"__typename"`
	Number         int               `json:"number"`
	URL            string            `json:"url"`
	State          string            `json:"state"`
	Merged         bool              `json:"merged"`
	BaseRefName    string            `json:"baseRefName"`
	HeadRefName    string            `json:"headRefName"`
	BaseRepository *ghRepositoryName `json:"baseRepository"`
	HeadRepository *ghRepositoryName `json:"headRepository"`
	MergedAt       *time.Time        `json:"mergedAt"`
	Body           string            `json:"body"`
}

type ghItem struct {
	Typename string     `json:"__typename"`
	Number   int        `json:"number"`
	Title    string     `json:"title"`
	URL      string     `json:"url"`
	State    string     `json:"state"`
	ClosedAt *time.Time `json:"closedAt"`
	Comments ghComments `json:"comments"`

	// Issue only.
	ClosedByPullRequestsReferences *struct {
		Nodes []ghLinkedPR `json:"nodes"`
	} `json:"closedByPullRequestsReferences"`
	TimelineItems *struct {
		TotalCount int                `json:"totalCount"`
		Nodes      []ghCrossReference `json:"nodes"`
	} `json:"timelineItems"`

	// Pull request only.
	// Author is the pull request's author; nil for a deleted account.
	Author      *ghActor   `json:"author"`
	Body        string     `json:"body"`
	Merged      bool       `json:"merged"`
	MergedAt    *time.Time `json:"mergedAt"`
	BaseRefName string     `json:"baseRefName"`
	BaseRefOid  string     `json:"baseRefOid"`
	HeadRefName string     `json:"headRefName"`
	HeadRefOid  string     `json:"headRefOid"`
	// The repositories that own the base and head refs; nil when GitHub
	// returns none, for example a deleted fork.
	BaseRepository *ghRepositoryName `json:"baseRepository"`
	HeadRepository *ghRepositoryName `json:"headRepository"`
	MergeCommit    *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	Reviews *struct {
		Nodes []ghReview `json:"nodes"`
	} `json:"reviews"`
	Commits *struct {
		Nodes []struct {
			Commit struct {
				Oid               string `json:"oid"`
				StatusCheckRollup *struct {
					State string `json:"state"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	ClosingIssuesReferences *struct {
		TotalCount int              `json:"totalCount"`
		Nodes      []ghClosingIssue `json:"nodes"`
	} `json:"closingIssuesReferences"`

	// Set by status, not decoded from the item: the repository's default
	// branch, and the governing issues the follow-up read fetched.
	DefaultBranch      string             `json:"-"`
	RepositoryHost     string             `json:"-"`
	BodyIssues         []ghClosingIssue   `json:"-"`
	BodyIssueNotes     []string           `json:"-"`
	RepositoryIdentity string             `json:"-"`
	StatusPRs          map[int]ghStatusPR `json:"-"`

	// Set by status for stacked pull requests (E12): the stacks this
	// checkout's configuration declares, the trusted configuration read from
	// GitHub, and the registry read of each stack that is not completed.
	StackConfigs    []stackConfig             `json:"-"`
	StackTrust      stackTrustRead            `json:"-"`
	StackRegistries map[int]stackRegistryRead `json:"-"`
}

// stackTrustRead holds .garage/config.yaml as GitHub returned it on the
// default branch and on the integration branch. A nil text means the file was
// absent. Fetched is false when the read was not made or failed.
type stackTrustRead struct {
	Fetched           bool
	DefaultConfig     *string
	IntegrationConfig *string
}

// stackRegistryRead holds one configured stack's registry issue comments.
type stackRegistryRead struct {
	Fetched  bool
	Comments []ghComment
}

// stackReadPlan is what the primary query reads for stacked pull requests:
// the trusted configuration when any stack is configured, and the registries
// of the configured stacks that are not completed. The checkout's own
// configuration only chooses what is read; the trusted read decides.
type stackReadPlan struct {
	Configured  bool
	Integration string
	Registries  []int
}

func newStackReadPlan(stacks []stackConfig, integration string) stackReadPlan {
	plan := stackReadPlan{Configured: len(stacks) > 0, Integration: integration}
	for _, s := range stacks {
		if s.State != stackCompleted && len(plan.Registries) < maxReadStacks {
			plan.Registries = append(plan.Registries, s.RegistryIssue)
		}
	}
	return plan
}

type ghConfigFile struct {
	File *struct {
		Object *struct {
			Text *string `json:"text"`
		} `json:"object"`
	} `json:"file"`
}

func (f *ghConfigFile) text() *string {
	if f == nil || f.File == nil || f.File.Object == nil {
		return nil
	}
	return f.File.Object.Text
}

type ghStackRegistry struct {
	Typename string     `json:"__typename"`
	Comments ghComments `json:"comments"`
}

func (it *ghItem) isPullRequest() bool { return it.Typename == "PullRequest" }

type ghResponse struct {
	Data *struct {
		Repository *struct {
			DefaultBranchRef *struct {
				Name        string        `json:"name"`
				StackConfig *ghConfigFile `json:"stackConfig"`
			} `json:"defaultBranchRef"`
			StackIntegrationRef *struct {
				Target *ghConfigFile `json:"target"`
			} `json:"stackIntegrationRef"`
			StackRegistry0 *ghStackRegistry `json:"stackRegistry0"`
			StackRegistry1 *ghStackRegistry `json:"stackRegistry1"`
			StackRegistry2 *ghStackRegistry `json:"stackRegistry2"`
			StackRegistry3 *ghStackRegistry `json:"stackRegistry3"`
			Item           *ghItem          `json:"issueOrPullRequest"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Path    []any  `json:"path"`
	} `json:"errors"`
}

// stackResponsePath reports whether a GraphQL error path belongs to a stack
// read, and which: "trust" for the trusted configuration, or the registry
// alias index.
func stackResponsePath(path []any) (trust bool, registry int, ok bool) {
	if len(path) < 2 || path[0] != "repository" {
		return false, 0, false
	}
	switch field, _ := path[1].(string); {
	case field == "stackIntegrationRef", field == "defaultBranchRef" && len(path) >= 3 && path[2] == "stackConfig":
		return true, 0, true
	case strings.HasPrefix(field, "stackRegistry"):
		i, err := strconv.Atoi(strings.TrimPrefix(field, "stackRegistry"))
		if err == nil && i >= 0 && i < maxReadStacks {
			return false, i, true
		}
	}
	return false, 0, false
}

// fetchStatusItem makes the invocation's primary GitHub read. An error in a
// stack read is retained as unknown stack state; other read failures are
// errors.
func fetchStatusItem(ctx context.Context, gh ghRunner, repo ghRepository, number int, plan stackReadPlan) (*ghItem, error) {
	ctx, cancel := context.WithTimeout(ctx, statusGHTimeout)
	defer cancel()

	integration := plan.Integration
	if integration == "" {
		integration = defaultIntegrationBranch
	}
	args := []string{"api", "graphql",
		"--hostname", repo.Host,
		"-f", "query=" + statusQuery,
		"-F", "owner=" + repo.Owner,
		"-F", "name=" + repo.Name,
		"-F", "includeStacks=" + strconv.FormatBool(plan.Configured),
		"-f", "integrationRef=refs/heads/" + integration}
	for i := 0; i < maxReadStacks; i++ {
		registry, include := 1, false
		if i < len(plan.Registries) {
			registry, include = plan.Registries[i], true
		}
		args = append(args, "-F", fmt.Sprintf("r%d=%d", i, registry), "-F", fmt.Sprintf("i%d=%t", i, include))
	}
	args = append(args, "-F", "number="+strconv.Itoa(number))
	stdout, stderr, err := readOnlyGH(gh)(ctx, args...)

	var resp ghResponse
	decodeErr := json.Unmarshal(stdout, &resp)
	if decodeErr == nil && notFoundResponse(resp) {
		return nil, errStatusNotFound
	}
	if err != nil {
		return nil, classifyGHError(ctx, err, stderr)
	}
	if decodeErr != nil {
		return nil, ghUnavailable{"gh returned a response that is not valid JSON"}
	}
	trustReadError := false
	registryReadError := make([]bool, maxReadStacks)
	for _, responseError := range resp.Errors {
		if trust, registry, ok := stackResponsePath(responseError.Path); ok {
			if trust {
				trustReadError = true
			} else {
				registryReadError[registry] = true
			}
			continue
		}
		return nil, ghUnavailable{"GitHub reported an error: " + oneLine(responseError.Message)}
	}
	if resp.Data == nil || resp.Data.Repository == nil {
		return nil, ghUnavailable{"GitHub returned no repository data"}
	}
	if resp.Data.Repository.Item == nil {
		return nil, errStatusNotFound
	}
	item := resp.Data.Repository.Item
	if ref := resp.Data.Repository.DefaultBranchRef; ref != nil {
		item.DefaultBranch = ref.Name
	}
	if plan.Configured {
		repository := resp.Data.Repository
		item.StackTrust = stackTrustRead{Fetched: !trustReadError && repository.DefaultBranchRef != nil}
		if item.StackTrust.Fetched {
			item.StackTrust.DefaultConfig = repository.DefaultBranchRef.StackConfig.text()
			if ref := repository.StackIntegrationRef; ref != nil {
				item.StackTrust.IntegrationConfig = ref.Target.text()
			}
		}
		registries := []*ghStackRegistry{repository.StackRegistry0, repository.StackRegistry1,
			repository.StackRegistry2, repository.StackRegistry3}
		item.StackRegistries = make(map[int]stackRegistryRead, len(plan.Registries))
		for i, number := range plan.Registries {
			read := stackRegistryRead{Fetched: !registryReadError[i]}
			if read.Fetched && registries[i] != nil && registries[i].Typename == "Issue" {
				read.Comments = registries[i].Comments.Nodes
			}
			item.StackRegistries[number] = read
		}
	}
	return item, nil
}

// fetchStatusReferences makes the follow-up read for governing issue comments
// and the registered predecessor pull-request chain.
func fetchStatusReferences(ctx context.Context, gh ghRunner, repo ghRepository, numbers []int, expectedPRs map[int]bool) ([]ghClosingIssue, map[int]ghStatusPR, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, statusGHTimeout)
	defer cancel()

	args := []string{"api", "graphql",
		"--hostname", repo.Host,
		"-f", "query=" + governingIssuesQuery(len(numbers)),
		"-F", "owner=" + repo.Owner,
		"-F", "name=" + repo.Name}
	for i, n := range numbers {
		args = append(args, "-F", fmt.Sprintf("n%d=%d", i, n))
	}
	stdout, stderr, err := readOnlyGH(gh)(ctx, args...)

	var resp struct {
		Data *struct {
			Repository map[string]*struct {
				Typename       string            `json:"__typename"`
				Number         int               `json:"number"`
				URL            string            `json:"url"`
				State          string            `json:"state"`
				Merged         bool              `json:"merged"`
				MergedAt       *time.Time        `json:"mergedAt"`
				Body           string            `json:"body"`
				BaseRefName    string            `json:"baseRefName"`
				HeadRefName    string            `json:"headRefName"`
				BaseRepository *ghRepositoryName `json:"baseRepository"`
				HeadRepository *ghRepositoryName `json:"headRepository"`
				Comments       ghComments        `json:"comments"`
				TimelineItems  *struct {
					TotalCount int                `json:"totalCount"`
					Nodes      []ghCrossReference `json:"nodes"`
				} `json:"timelineItems"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	decodeErr := json.Unmarshal(stdout, &resp)
	if err != nil && (decodeErr != nil || resp.Data == nil) {
		return nil, nil, nil, classifyGHError(ctx, err, stderr)
	}
	if decodeErr != nil {
		return nil, nil, nil, ghUnavailable{"gh returned a response that is not valid JSON"}
	}
	for _, e := range resp.Errors {
		if e.Type != "NOT_FOUND" {
			return nil, nil, nil, ghUnavailable{"GitHub reported an error: " + oneLine(e.Message)}
		}
	}
	if resp.Data == nil || resp.Data.Repository == nil {
		return nil, nil, nil, ghUnavailable{"GitHub returned no repository data"}
	}
	var issues []ghClosingIssue
	prs := make(map[int]ghStatusPR)
	mentioned := make(map[int]ghStatusPR)
	var notes []string
	for i, n := range numbers {
		got := resp.Data.Repository[fmt.Sprintf("i%d", i)]
		switch {
		case got == nil:
			notes = append(notes, fmt.Sprintf("#%d names no issue in this repository", n))
		case got.Typename != "Issue":
			prs[n] = ghStatusPR{
				Number: got.Number, URL: got.URL, State: got.State, Merged: got.Merged,
				MergedAt: got.MergedAt, Body: got.Body, BaseRefName: got.BaseRefName, HeadRefName: got.HeadRefName,
				BaseRepository: got.BaseRepository.name(), HeadRepository: got.HeadRepository.name(),
			}
			if !expectedPRs[n] {
				notes = append(notes, fmt.Sprintf("#%d is a pull request, not an issue", n))
			}
		default:
			issue := ghClosingIssue{
				Number: got.Number, URL: got.URL, State: got.State, Comments: got.Comments,
				TimelineItems: got.TimelineItems,
			}
			issues = append(issues, issue)
			if got.TimelineItems != nil {
				for _, ref := range got.TimelineItems.Nodes {
					if ref.Source == nil || ref.Source.Typename != "PullRequest" || ref.Source.Number < 1 || ref.IsCrossRepository {
						continue
					}
					mentioned[ref.Source.Number] = ghStatusPR{
						Number: ref.Source.Number, URL: ref.Source.URL, State: ref.Source.State,
						Merged: ref.Source.Merged, MergedAt: ref.Source.MergedAt, Body: ref.Source.Body,
						BaseRefName: ref.Source.BaseRefName, HeadRefName: ref.Source.HeadRefName,
						BaseRepository: ref.Source.BaseRepository.name(), HeadRepository: ref.Source.HeadRepository.name(),
					}
				}
			}
		}
	}
	// A pull request read directly always wins over one only mentioned on an issue.
	for number, pr := range mentioned {
		if _, direct := prs[number]; !direct {
			prs[number] = pr
		}
	}
	return issues, prs, notes, nil
}

func notFoundResponse(resp ghResponse) bool {
	for _, e := range resp.Errors {
		if _, _, stack := stackResponsePath(e.Path); stack {
			continue
		}
		if e.Type == "NOT_FOUND" && strings.Contains(e.Message, "issue or pull request") {
			return true
		}
	}
	return false
}

func classifyGHError(ctx context.Context, err error, stderr []byte) error {
	switch {
	case errors.Is(err, errGHNotReadOnly):
		return err
	case errors.Is(err, exec.ErrNotFound):
		return ghUnavailable{"the gh command is not installed"}
	case ctx.Err() != nil:
		return ghUnavailable{"the GitHub read timed out"}
	}
	text := strings.ToLower(string(stderr))
	if strings.Contains(text, "gh auth login") || strings.Contains(text, "not logged in") ||
		strings.Contains(text, "authentication") || strings.Contains(text, "http 401") {
		return ghUnavailable{"gh is not authenticated; run \"gh auth login\""}
	}
	if msg := oneLine(string(stderr)); msg != "" {
		return ghUnavailable{"gh failed: " + msg}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return ghUnavailable{fmt.Sprintf("gh failed with exit status %d", exitErr.ExitCode())}
	}
	return ghUnavailable{"cannot run gh: " + err.Error()}
}

// oneLine returns the first non-empty line of s, trimmed and bounded.
func oneLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if len(line) > 200 {
				line = line[:200] + "…"
			}
			return line
		}
	}
	return ""
}

// notConsultedPrefix begins the status header line that gives the reason
// GitHub was not consulted. garage web reads the same line.
const notConsultedPrefix = "GITHUB WAS NOT CONSULTED: "
