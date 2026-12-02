package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// statusEnv holds the external dependencies of "garage status", so tests can
// substitute them.
type statusEnv struct {
	WorkDir  string
	CacheDir func() (string, error)
	Git      gitRunner
	GH       ghRunner
	Now      func() time.Time
	// Getenv reads the environment. Status reads only GH_HOST, which
	// designates a GitHub Enterprise Server host (#243). A nil Getenv reads
	// nothing.
	Getenv func(string) string
}

func defaultStatusEnv() (statusEnv, error) {
	workDir, err := os.Getwd()
	if err != nil {
		return statusEnv{}, fmt.Errorf("cannot determine the current directory: %w", err)
	}
	return statusEnv{
		WorkDir:  workDir,
		CacheDir: os.UserCacheDir,
		Git:      runGitNoLazyFetch,
		GH:       runGH,
		Now:      time.Now,
		Getenv:   os.Getenv,
	}, nil
}

func newStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status NUMBER",
		Short: "Show the workflow status of one issue or pull request, read from GitHub",
		Long: `Show the workflow status of one issue or pull request in this repository's
GitHub repository, including closed and merged ones.

GitHub records are the only authority for workflow state. Status reads them
through the gh command, in one query, plus at most one follow-up query when a
pull request's "## Governing issue" section names issues its closing
references do not supply, or a stack issue or PR needs its registered
predecessor PRs. Before a PR exists, issue status reports trusted stack
enrollment, the registered branch and prerequisite, a planned destination,
and any currently permitted target under verified routing conditions.
Independent approval, protection and authorization remain procedural
requirements, not certifications by status. It writes nothing to GitHub. It never stores a
token, never polls, waits, or retries, and never assigns, invokes, or advances
an agent. The next eligible action it shows is information only.

A pull request declares its governing issues in a "## Governing issue"
section, and its kind in a "## Pull request kind" section: implementation,
promotion, hotfix, clean synchronization, or conflicted synchronization.
Status checks a declared kind against the base and head it permits. Only a
declared, matching promotion or clean synchronization is exempt from the
implementation-review gates; a mismatch never relaxes a gate.

Each line names its source and basis:
  GitHub, checked      a fact read from GitHub, or a comparison of recorded values
  GitHub, asserted     a claim a record makes that no tool can verify
  local git, checked   a commit identity recomputed from local objects; nothing is
                       fetched, and in a partial clone nothing is recomputed
  configuration        a value from a valid .garage/config.yaml
  local, not evidence  private local history, which may be incomplete

A workflow record counts only when its author's GitHub association is owner,
member, or collaborator. Human acceptance is evidenced only by an approving
GitHub review.

Status reads only an origin on github.com, or on the GitHub Enterprise
Server host named by gh's GH_HOST environment variable. GH_HOST is the
operator's declaration; status does not verify the host. Any other origin
host is refused before gh is run.

If gh is missing or not authenticated, or the origin host is refused, status
says that GitHub was not consulted, reports no workflow state or eligibility,
and exits with an error.`,
		Example: `  garage status 48
  garage status #33`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			number, err := parseStatusTarget(args[0])
			if err != nil {
				return err
			}
			env, err := defaultStatusEnv()
			if err != nil {
				return err
			}
			return runStatus(cmd.Context(), number, env, cmd.OutOrStdout())
		},
	}
}

func parseStatusTarget(arg string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(arg, "#"))
	if err != nil || n < 1 || n > maxTargetNumber {
		return 0, fmt.Errorf("%q is not an issue or pull request number", arg)
	}
	return n, nil
}

// runStatus builds and prints the status of one issue or pull request. When
// GitHub cannot be read, it prints what it can, reports no workflow state, and
// returns errGitHubNotConsulted.
func runStatus(ctx context.Context, number int, env statusEnv, w io.Writer) error {
	report, err := statusReportFor(ctx, number, env)
	if report != nil {
		if renderErr := report.render(w); renderErr != nil {
			return renderErr
		}
	}
	return err
}

func mergeStatusReferenceIssues(item *ghItem, issues []ghClosingIssue, governing map[int]bool) {
	for _, issue := range issues {
		if governing[issue.Number] {
			item.BodyIssues = append(item.BodyIssues, issue)
		}
	}
}

// statusReportFor is the shared typed status operation. Command and web
// adapters render its report independently; it never parses rendered output.
func statusReportFor(ctx context.Context, number int, env statusEnv) (*statusReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	repo, err := identifyRepository(ctx, env.WorkDir, env.Git)
	if err != nil {
		return nil, err
	}

	var cfg *projectConfig
	configProblem := ""
	if loaded, err := loadValidConfig(repo.TopLevel); err == nil {
		cfg = &loaded
	} else {
		configProblem = oneLine(err.Error())
	}

	// The checkout's stack configuration (E12) only chooses what the primary
	// read includes; the trusted copy read from GitHub decides eligibility.
	var stacks []stackConfig
	planIntegration := ""
	if cfg != nil {
		planIntegration, _, _ = configuredBranches(statusInputs{Config: cfg})
		if cfg.Project != nil && cfg.Project.Stacks != nil {
			stacks = *cfg.Project.Stacks
		}
	}
	var item *ghItem
	ghRepo, err := githubRepository(ctx, repo.TopLevel, env.Git, env.Getenv)
	if err == nil {
		item, err = fetchStatusItem(ctx, env.GH, ghRepo, number, newStackReadPlan(stacks, planIntegration))
	}
	if err == nil {
		item.StackConfigs = stacks
	}
	if errors.Is(err, errStatusNotFound) {
		return nil, fmt.Errorf("%s/%s #%d: %w", ghRepo.Owner, ghRepo.Name, number, errStatusNotFound)
	}
	reads := 1
	if err == nil {
		integration, release := "", ""
		if cfg != nil {
			integration, release, _ = configuredBranches(statusInputs{Config: cfg})
		}
		stackPRs := stackPRReferencesToFetch(item, ghRepo.Host, ghRepo.Owner+"/"+ghRepo.Name, integration, release)
		if numbers := statusReferencesToFetch(item, ghRepo.Host, ghRepo.Owner+"/"+ghRepo.Name, integration, release); len(numbers) > 0 {
			reads = 2
			expectedPRs := make(map[int]bool)
			for _, number := range stackPRs {
				expectedPRs[number] = true
			}
			issues, prs, notes, fetchErr := fetchStatusReferences(ctx, env.GH, ghRepo, numbers, expectedPRs)
			if fetchErr != nil {
				item.BodyIssueNotes = append(item.BodyIssueNotes,
					"the related issues and pull requests needed for status could not be read: "+fetchErr.Error())
			}
			item.StatusPRs = prs
			governing := make(map[int]bool)
			for _, number := range governingIssueNumbers(item.Body) {
				governing[number] = true
			}
			item.BodyIssueNotes = append(item.BodyIssueNotes, notes...)
			mergeStatusReferenceIssues(item, issues, governing)
		}
		item.RepositoryIdentity = ghRepo.Owner + "/" + ghRepo.Name
		item.RepositoryHost = ghRepo.Host
	}

	var report *statusReport
	if err != nil {
		report = &statusReport{header: []string{ // garage web reads the notConsultedPrefix line
			fmt.Sprintf("Status of #%d", number),
			"",
			notConsultedPrefix + err.Error() + ".",
			"No workflow state and no eligible action are reported. GitHub records are the only",
			"authority for them, and local history never stands in for GitHub.",
		}}
		addConfigSection(report, statusInputs{Item: &ghItem{}, Config: cfg, ConfigProblem: configProblem})
	} else {
		report = buildStatusReport(statusInputs{
			Item:          item,
			Config:        cfg,
			ConfigProblem: configProblem,
			Recompute: func(ref, commit string) (string, string) {
				return recomputeCommitChangeset(ctx, env.Git, repo.TopLevel, ref, commit)
			},
			ReadAt: env.Now(),
			Reads:  reads,
		})
	}

	kind := "issue"
	if item != nil && item.isPullRequest() {
		kind = "pr"
	}
	addLocalHistory(report, env, repo, kind, number, item == nil)

	if item == nil {
		return report, errGitHubNotConsulted
	}
	return report, nil
}

// addLocalHistory appends local events for the target. When GitHub was not
// read, the target's kind is unknown, so events of both kinds are shown.
func addLocalHistory(r *statusReport, env statusEnv, repo repoIdentity, kind string, number int, bothKinds bool) {
	cacheDir, err := env.CacheDir()
	if err != nil {
		addLocalSection(r, kind, number, nil, 0, "the user cache directory cannot be located")
		return
	}
	events, discarded, err := readHistory(historyPath(cacheDir, repo.Key))
	if err != nil {
		addLocalSection(r, kind, number, nil, 0, oneLine(err.Error()))
		return
	}
	if bothKinds {
		addLocalSection(r, "issue", number, events, discarded, "")
		addLocalSection(r, "pr", number, events, 0, "")
		return
	}
	addLocalSection(r, kind, number, events, discarded, "")
}

// runGitNoLazyFetch runs git like runGit, with lazy fetching from a promisor
// remote disabled. Git 2.44 and later honor GIT_NO_LAZY_FETCH; earlier
// versions ignore it, so recomputeCommitChangeset also declines to run in a
// partial clone.
func runGitNoLazyFetch(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	return stdout.Bytes(), err
}

// partialCloneReason reports why objects cannot be guaranteed local in dir:
// in a partial clone, git fetches a missing object from the promisor remote
// on demand, so even a presence probe could fetch. It reads configuration
// only, never objects, and returns "" for an ordinary clone.
func partialCloneReason(ctx context.Context, git gitRunner, dir string) string {
	const cannot = "this is a partial clone, where git fetches missing objects on demand, and status never fetches"
	out, err := git(ctx, dir, "config", "--get-regexp", `^remote\..+\.promisor$|^extensions\.partialclone$`)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "" // no such keys: not a partial clone
		}
		return "whether this is a partial clone cannot be determined, so local recomputation cannot be guaranteed not to fetch"
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		value = strings.ToLower(strings.TrimSpace(value))
		if strings.HasSuffix(key, ".promisor") && value != "false" && value != "no" && value != "off" && value != "0" {
			return cannot
		}
		if key == "extensions.partialclone" && value != "" {
			return cannot
		}
	}
	return ""
}

// recomputeCommitChangeset recomputes the garage-artifact-v1 changeset of a
// committed artifact from local objects only: the SHA-256 of the raw,
// NUL-separated change listing between the merge base and the commit's tree.
// It never fetches: in a partial clone it does not run at all, because any
// object read there could fetch. When it does not recompute, it returns ""
// and the reason.
func recomputeCommitChangeset(ctx context.Context, git gitRunner, dir, integrationRef, commit string) (string, string) {
	if !objectNamePattern.MatchString(integrationRef) || !objectNamePattern.MatchString(commit) {
		return "", "the recorded object names are not full object names"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*gitTimeout)
	defer cancel()
	if reason := partialCloneReason(ctx, git, dir); reason != "" {
		return "", reason
	}
	for _, object := range []string{commit, integrationRef} {
		if _, err := git(ctx, dir, "cat-file", "-e", object+"^{commit}"); err != nil {
			return "", "commit " + shortSHA(object) + " is not present locally"
		}
	}
	base, err := git(ctx, dir, "merge-base", integrationRef, commit)
	if err != nil {
		return "", "the merge base cannot be determined locally"
	}
	tree, err := git(ctx, dir, "rev-parse", "--verify", commit+"^{tree}")
	if err != nil {
		return "", "the commit's tree cannot be read locally"
	}
	raw, err := git(ctx, dir, "diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-renames",
		strings.TrimSpace(string(base)), strings.TrimSpace(string(tree)))
	if err != nil {
		return "", "the change listing cannot be computed locally"
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), ""
}
