package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Tests for the generalized stacked-PR capability (E12, #224): configuration,
// trusted configuration, authority, multiple stacks, the current registry
// format, and the historical #192 reading.

// stackTrustFor returns the trusted configuration GitHub would return when
// the default branch names integration and integration configures stacks.
func stackTrustFor(integration string, stacks []stackConfig) stackTrustRead {
	anchor := fmt.Sprintf("schema_version: 2\nproject:\n  integration_branch: %s\n", integration)
	var b strings.Builder
	b.WriteString(anchor)
	if len(stacks) > 0 {
		b.WriteString("  stacks:\n")
		for _, s := range stacks {
			fmt.Fprintf(&b, "    - registry_issue: %d\n      state: %s\n      registry_authorities: [%s]\n",
				s.RegistryIssue, s.State, strings.Join(s.RegistryAuthorities, ", "))
		}
	}
	integrationText := b.String()
	return stackTrustRead{Fetched: true, DefaultConfig: &anchor, IntegrationConfig: &integrationText}
}

// currentRegistryComment writes a current-format registry record.
func currentRegistryComment(registry *stackRegistry, author string) ghComment {
	var body strings.Builder
	fmt.Fprintf(&body, "%s\n\n```yaml\ngarage_stack: 2\nprogram_issue: %d\nrepository: %s\nentries:\n",
		stackRegistryMarker, registry.ProgramIssue, registry.Repository)
	for _, entry := range registry.Entries {
		fmt.Fprintf(&body, "  - issue: %d\n    sequence: %d\n    branch: %s\n    direct_prerequisite:\n      branch: %s\n",
			entry.Issue, entry.Sequence, entry.Branch, entry.DirectPrerequisite.Branch)
		if entry.DirectPrerequisite.Issue > 0 {
			fmt.Fprintf(&body, "      issue: %d\n", entry.DirectPrerequisite.Issue)
		}
		if entry.DirectPrerequisite.PullRequest != nil {
			fmt.Fprintf(&body, "      pull_request: %d\n", *entry.DirectPrerequisite.PullRequest)
		}
	}
	body.WriteString("```\n")
	return ghComment{URL: fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-1", registry.Repository, registry.ProgramIssue),
		Body: body.String(), AuthorAssociation: "MEMBER", Author: &ghActor{Login: author}}
}

func currentDependencyBody(program int, entry stackRegistryEntry, target string) string {
	return fmt.Sprintf("## Governing issue\n\nRefs #%d\n\n## Pull request kind\n\nimplementation\n\n## Stack dependency\n\n```yaml\ngarage_stack: 2\nprogram_issue: %d\nsequence: %d\ndirect_prerequisite_issue: %d\ndirect_prerequisite_pr: %d\ntarget_branch: %s\n```\n",
		entry.Issue, program, entry.Sequence, entry.DirectPrerequisite.Issue, entry.DirectPrerequisite.pullRequestNumber(), target)
}

// consumerStackItem builds a pull request in the consumer repository
// acme/app, whose integration branch is develop, with the given stacks
// configured and trusted, and the given registry comments read.
func consumerStackItem(body, base, head string, stacks []stackConfig, registries map[int][]ghComment) *ghItem {
	reads := make(map[int]stackRegistryRead, len(registries))
	for number, comments := range registries {
		reads[number] = stackRegistryRead{Fetched: true, Comments: comments}
	}
	repo := &ghRepositoryName{NameWithOwner: "acme/app"}
	return &ghItem{
		Typename: "PullRequest", Number: 900, State: "OPEN", Body: body,
		BaseRefName: base, BaseRefOid: strings.Repeat("b", 40), HeadRefName: head,
		BaseRepository: repo, HeadRepository: repo,
		RepositoryHost: "github.example", RepositoryIdentity: "acme/app",
		StackConfigs: stacks, StackTrust: stackTrustFor("develop", stacks), StackRegistries: reads,
		StatusPRs: map[int]ghStatusPR{},
	}
}

func TestCurrentFormatStackInAConsumerRepository(t *testing.T) {
	registry := stackCurrentRegistry("acme/app", 240, 3)
	stacks := []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}}}
	comments := map[int][]ghComment{240: {currentRegistryComment(registry, "lead")}}

	first := registry.Entries[0]
	item := consumerStackItem(currentDependencyBody(240, first, "develop"), "develop", first.Branch, stacks, comments)
	got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil)
	if !got.Valid || got.RegistryIssue != 240 || got.Entry == nil || got.Entry.Issue != first.Issue {
		t.Fatalf("first entry of a current-format stack = %+v", got)
	}
	if refs := statusReferencesToFetch(item, "github.example", "acme/app", "develop", ""); containsInt(refs, 0) || len(refs) != 1 {
		t.Fatalf("a first entry read predecessors %v; it depends on develop only", refs)
	}

	second := registry.Entries[1]
	item = consumerStackItem(currentDependencyBody(240, second, first.Branch), first.Branch, second.Branch, stacks, comments)
	item.StatusPRs[801] = ghStatusPR{Number: 801, State: "OPEN", BaseRefName: "develop", HeadRefName: first.Branch,
		Body: currentDependencyBody(240, first, "develop"), BaseRepository: "acme/app", HeadRepository: "acme/app"}
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
		t.Fatalf("second entry targeting its open predecessor = %+v", got)
	}
	if refs := statusReferencesToFetch(item, "github.example", "acme/app", "develop", ""); !containsInt(refs, 801) {
		t.Fatalf("second entry did not read its predecessor PR: %v", refs)
	}

	// Once the predecessor merges into develop, the dependent retargets.
	merged := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	item.StatusPRs[801] = ghStatusPR{Number: 801, State: "MERGED", Merged: true, MergedAt: &merged,
		BaseRefName: "develop", HeadRefName: first.Branch, Body: currentDependencyBody(240, first, "develop"),
		BaseRepository: "acme/app", HeadRepository: "acme/app"}
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
		!strings.Contains(got.Problem, "current permitted target is develop") {
		t.Fatalf("stale target after the predecessor merged = %+v", got)
	}
	item.Body = currentDependencyBody(240, second, "develop")
	item.BaseRefName = "develop"
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
		t.Fatalf("retargeted dependent = %+v", got)
	}

	// The historical format's markers and program numbers do not apply.
	legacyBody := strings.Replace(currentDependencyBody(240, first, "develop"), "garage_stack: 2", "garage_stack: 1", 1)
	item = consumerStackItem(legacyBody, "develop", first.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid {
		t.Fatalf("a garage_stack: 1 declaration was accepted for a current-format stack: %+v", got)
	}
}

func TestCurrentFormatStackMaintenanceUsesItsOwnPrefix(t *testing.T) {
	registry := stackCurrentRegistry("acme/app", 240, 2)
	stacks := []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}}}
	comments := map[int][]ghComment{240: {currentRegistryComment(registry, "lead")}}
	first := registry.Entries[0]
	body := func(head string) string {
		return fmt.Sprintf("## Governing issue\n\nRefs #%d\n\n## Pull request kind\n\nimplementation\n\n## Stack maintenance\n\n```yaml\ngarage_stack: 2\nprogram_issue: 240\nentry_issue: %d\npurpose: synchronize\nupstream: develop\nupstream_pr: 0\ntarget_branch: %s\n```\n",
			first.Issue, first.Issue, first.Branch)
	}
	for head, valid := range map[string]bool{
		"maintenance/stack-240/sync-develop": true,
		"maintenance/stack-192/sync-develop": false,
		"maintenance/stack-240/":             false,
		first.Branch:                         false,
	} {
		item := consumerStackItem(body(head), first.Branch, head, stacks, comments)
		got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil)
		if got.Valid != valid {
			t.Errorf("maintenance head %q: valid %v, want %v (%s)", head, got.Valid, valid, got.Problem)
		}
	}
}

func TestStackedPullRequestsAreDisabledByDefault(t *testing.T) {
	registry := stackCurrentRegistry("acme/app", 240, 1)
	first := registry.Entries[0]
	declared := consumerStackItem(currentDependencyBody(240, first, "develop"), "develop", first.Branch, nil, nil)
	got := validateStackDeclaration(declared, "github.example", "acme/app", "develop", "", nil)
	if got.Valid || !got.Present || !strings.Contains(got.Problem, "not enabled") {
		t.Fatalf("a declaration in a project without stacks = %+v", got)
	}
	undeclared := consumerStackItem(stackFeatureWithoutDeclarationBody(first.Issue), "develop", "feature/x", nil, nil)
	if got := validateStackDeclaration(undeclared, "github.example", "acme/app", "develop", "", nil); got.Present || got.Unknown || got.Problem != "" {
		t.Fatalf("an ordinary PR in a project without stacks = %+v", got)
	}
	if refs := stackPRReferencesToFetch(declared, "github.example", "acme/app", "develop", ""); len(refs) != 0 {
		t.Fatalf("a project without stacks read predecessors %v", refs)
	}
	if plan := newStackReadPlan(nil, "develop"); plan.Configured || len(plan.Registries) != 0 {
		t.Fatalf("a project without stacks plans stack reads: %+v", plan)
	}
}

// D2: the trusted source is the integration branch's configuration, anchored
// by the default branch's. A pull request cannot grant itself eligibility.
func TestStackTrustIsAnchoredOnTheDefaultBranch(t *testing.T) {
	registry := stackCurrentRegistry("acme/app", 240, 1)
	first := registry.Entries[0]
	stacks := []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}}}
	comments := map[int][]ghComment{240: {currentRegistryComment(registry, "lead")}}
	text := func(s string) *string { return &s }
	cases := map[string]struct {
		integration string
		change      func(*ghItem)
		want        string
	}{
		"not read": {"develop", func(it *ghItem) { it.StackTrust.Fetched = false }, "not read from GitHub"},
		"no default-branch configuration": {"develop", func(it *ghItem) { it.StackTrust.DefaultConfig = nil },
			"default branch has no .garage/config.yaml"},
		"no integration-branch configuration": {"develop", func(it *ghItem) { it.StackTrust.IntegrationConfig = nil },
			"has no .garage/config.yaml"},
		// A pull request that renames E1 to its own branch reads its own
		// branch as "trusted"; the default branch still names develop.
		"renamed integration branch": {"evil", func(it *ghItem) {
			trust := stackTrustFor("evil", stacks)
			it.StackTrust.IntegrationConfig = trust.IntegrationConfig
		}, "names integration branch develop, not evil"},
		// A pull request that adds or changes a stack locally.
		"checkout differs": {"develop", func(it *ghItem) {
			it.StackConfigs = []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead", "intruder"}}}
		}, "differ from the configuration on develop"},
		"unreadable default configuration": {"develop", func(it *ghItem) { it.StackTrust.DefaultConfig = text("project: [") },
			"cannot be read"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			declared := consumerStackItem(currentDependencyBody(240, first, tc.integration), tc.integration, first.Branch, stacks, comments)
			tc.change(declared)
			got := validateStackDeclaration(declared, "github.example", "acme/app", tc.integration, "", nil)
			if got.Valid || !strings.Contains(got.Problem, tc.want) {
				t.Fatalf("declared PR = %+v, want a refusal containing %q", got, tc.want)
			}
			undeclared := consumerStackItem(stackFeatureWithoutDeclarationBody(first.Issue), tc.integration, "feature/x", stacks, comments)
			tc.change(undeclared)
			if got := validateStackDeclaration(undeclared, "github.example", "acme/app", tc.integration, "", nil); got.Present || !got.Unknown {
				t.Fatalf("undeclared PR = %+v, want unknown membership", got)
			}
			if refs := stackPRReferencesToFetch(declared, "github.example", "acme/app", tc.integration, ""); len(refs) != 0 {
				t.Fatalf("an untrusted configuration read predecessors %v", refs)
			}
		})
	}
}

func TestStackAuthorityIsAConfiguredLogin(t *testing.T) {
	registry := stackCurrentRegistry("acme/app", 240, 1)
	first := registry.Entries[0]
	stacks := []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}}}
	byCollaborator := currentRegistryComment(registry, "collaborator")
	item := consumerStackItem(currentDependencyBody(240, first, "develop"), "develop", first.Branch, stacks,
		map[int][]ghComment{240: {byCollaborator}})
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
		!strings.Contains(got.Problem, "registry authority") {
		t.Fatalf("a registry by a member who is not a registry authority = %+v", got)
	}
	// A later record by a non-authority does not displace the authority's.
	item = consumerStackItem(currentDependencyBody(240, first, "develop"), "develop", first.Branch, stacks,
		map[int][]ghComment{240: {currentRegistryComment(registry, "lead"), byCollaborator}})
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
		t.Fatalf("the authority's registry did not govern = %+v", got)
	}
}

func TestMultipleStacksAndOverlappingMembership(t *testing.T) {
	a := stackCurrentRegistry("acme/app", 240, 2)
	b := stackCurrentRegistry("acme/app", 250, 1)
	for i := range b.Entries {
		b.Entries[i].Issue = 600 + i
		b.Entries[i].Branch = fmt.Sprintf("other/issue-%d", 600+i)
	}
	stacks := []stackConfig{
		{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}},
		{RegistryIssue: 250, State: stackActive, RegistryAuthorities: []string{"lead"}},
	}
	comments := map[int][]ghComment{240: {currentRegistryComment(a, "lead")}, 250: {currentRegistryComment(b, "lead")}}
	bFirst := b.Entries[0]
	item := consumerStackItem(currentDependencyBody(250, bFirst, "develop"), "develop", bFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid || got.RegistryIssue != 250 {
		t.Fatalf("the second independent stack = %+v", got)
	}
	aFirst := a.Entries[0]
	item = consumerStackItem(currentDependencyBody(240, aFirst, "develop"), "develop", aFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid || got.RegistryIssue != 240 {
		t.Fatalf("the first independent stack = %+v", got)
	}

	// The same issue in two active stacks: neither grants anything.
	overlap := stackCurrentRegistry("acme/app", 250, 1)
	overlap.Entries[0].Branch = "other/issue-500"
	comments[250] = []ghComment{currentRegistryComment(overlap, "lead")}
	item = consumerStackItem(currentDependencyBody(240, aFirst, "develop"), "develop", aFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
		!strings.Contains(got.Problem, "more than one active stack") {
		t.Fatalf("an issue in two active stacks = %+v", got)
	}
	// A suspended stack does not count as an active enrollment.
	stacks[1].State = stackSuspended
	item = consumerStackItem(currentDependencyBody(240, aFirst, "develop"), "develop", aFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
		t.Fatalf("an issue also listed by a suspended stack = %+v", got)
	}

	// A declaration naming a stack that is not configured, or completed.
	item = consumerStackItem(currentDependencyBody(260, aFirst, "develop"), "develop", aFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
		!strings.Contains(got.Problem, "not a configured stack") {
		t.Fatalf("an unconfigured program_issue = %+v", got)
	}
	stacks[0].State = stackCompleted
	item = consumerStackItem(currentDependencyBody(240, aFirst, "develop"), "develop", aFirst.Branch, stacks, comments)
	if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
		!strings.Contains(got.Problem, "completed") {
		t.Fatalf("a completed stack = %+v", got)
	}
}

// stack192Fixture is the frozen #192 registry and its pull requests, recorded
// read-only from GitHub (testdata/stack/stack192.json).
type stack192Fixture struct {
	Registry struct {
		URL         string `json:"url"`
		Association string `json:"association"`
		Login       string `json:"login"`
		Body        string `json:"body"`
	} `json:"registry"`
	Pulls []struct {
		Number         int        `json:"number"`
		State          string     `json:"state"`
		MergedAt       *time.Time `json:"mergedAt"`
		BaseRefName    string     `json:"baseRefName"`
		HeadRefName    string     `json:"headRefName"`
		BaseRepository string     `json:"baseRepository"`
		HeadRepository string     `json:"headRepository"`
		Body           string     `json:"body"`
	} `json:"pulls"`
}

func loadStack192(t *testing.T) stack192Fixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "stack", "stack192.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture stack192Fixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

// stack192Item builds the status subject for one recorded #192 pull request,
// with every other recorded pull request available as a predecessor, under
// Builder Garage's configuration: #192 listed with the given state.
func stack192Item(t *testing.T, fixture stack192Fixture, number int, state string) *ghItem {
	t.Helper()
	prs := map[int]ghStatusPR{}
	var subject *ghItem
	for _, pr := range fixture.Pulls {
		status := ghStatusPR{Number: pr.Number, State: pr.State, Merged: pr.MergedAt != nil, MergedAt: pr.MergedAt,
			Body: pr.Body, BaseRefName: pr.BaseRefName, HeadRefName: pr.HeadRefName,
			BaseRepository: pr.BaseRepository, HeadRepository: pr.HeadRepository}
		if pr.Number == number {
			subject = &ghItem{Typename: "PullRequest", Number: pr.Number, State: pr.State, Merged: status.Merged,
				MergedAt: pr.MergedAt, Body: pr.Body, BaseRefName: pr.BaseRefName, BaseRefOid: strings.Repeat("c", 40),
				HeadRefName:    pr.HeadRefName,
				BaseRepository: &ghRepositoryName{NameWithOwner: pr.BaseRepository},
				HeadRepository: &ghRepositoryName{NameWithOwner: pr.HeadRepository}}
			continue
		}
		prs[pr.Number] = status
	}
	if subject == nil {
		t.Fatalf("pull request #%d is not in the fixture", number)
	}
	stacks := []stackConfig{{RegistryIssue: legacyStackProgramIssue, State: state, RegistryAuthorities: []string{fixture.Registry.Login}}}
	subject.RepositoryHost, subject.RepositoryIdentity = "github.com", "bdonaldharris/builder-garage"
	subject.StackConfigs = stacks
	subject.StackTrust = stackTrustFor("staging", stacks)
	subject.StackRegistries = map[int]stackRegistryRead{legacyStackProgramIssue: {Fetched: true, Comments: []ghComment{{
		URL: fixture.Registry.URL, Body: fixture.Registry.Body, AuthorAssociation: fixture.Registry.Association,
		Author: &ghActor{Login: fixture.Registry.Login},
	}}}}
	subject.StatusPRs = prs
	return subject
}

// D4: the frozen #192 registry and its recorded declarations validate exactly
// as recorded, and, with #192 suspended, grant nothing.
func TestFrozen192RecordsValidateHistoricallyAndGrantNothing(t *testing.T) {
	fixture := loadStack192(t)
	for _, number := range []int{206, 209, 211, 212, 213} {
		t.Run(fmt.Sprintf("#%d", number), func(t *testing.T) {
			suspended := stack192Item(t, fixture, number, stackSuspended)
			got := validateStackDeclaration(suspended, "github.com", "bdonaldharris/builder-garage", "staging", "main", nil)
			if got.Valid || !got.Historical || !got.Present || !strings.Contains(got.Problem, "suspended") ||
				!strings.Contains(got.Problem, "matches its registry as recorded") {
				t.Fatalf("suspended #192 PR = %+v", got)
			}
			// The compatibility reading is the recorded rules themselves: the
			// same records are valid when a configuration makes #192 active.
			active := stack192Item(t, fixture, number, stackActive)
			if got := validateStackDeclaration(active, "github.com", "bdonaldharris/builder-garage", "staging", "main", nil); !got.Valid {
				t.Fatalf("the recorded #192 PR does not validate under its own rules: %+v", got)
			}
			report := buildStatusReport(statusInputs{Item: suspended, Config: stagingConfig(), ReadAt: time.Now(), Reads: 2})
			var out strings.Builder
			if err := report.render(&out); err != nil {
				t.Fatal(err)
			}
			assertContains(t, out.String(), "stack declaration is historical only")
			assertNotContains(t, out.String(), "with a registered destination")
		})
	}
	// Builder Garage's own configuration lists #192 as suspended.
	cfg, err := loadValidConfig(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Project == nil || cfg.Project.Stacks == nil {
		t.Fatal("Builder Garage's configuration lists no stacks")
	}
	for _, s := range *cfg.Project.Stacks {
		if s.RegistryIssue == legacyStackProgramIssue && s.State != stackSuspended {
			t.Fatalf("Builder Garage's configuration lists #192 as %s, not suspended", s.State)
		}
	}
}

func TestStackConfigurationValidation(t *testing.T) {
	base := func(stacks string) string {
		return strings.Replace(validConfigYAML, "project:\n", "project:\n  stacks:\n"+stacks, 1)
	}
	valid := base("    - registry_issue: 240\n      state: active\n      registry_authorities: [lead, Second-Lead]\n")
	cfg, err := decodeConfig([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateConfig(cfg); problems != nil {
		t.Fatalf("valid stacks refused: %v", problems)
	}
	cases := map[string]struct{ stacks, want string }{
		"duplicate registry": {"    - {registry_issue: 240, state: active, registry_authorities: [lead]}\n    - {registry_issue: 240, state: suspended, registry_authorities: [lead]}\n",
			"configured more than once"},
		"bad state":      {"    - {registry_issue: 240, state: paused, registry_authorities: [lead]}\n", "state must be"},
		"no authorities": {"    - {registry_issue: 240, state: active, registry_authorities: []}\n", "at least one GitHub login"},
		"bad login":      {"    - {registry_issue: 240, state: active, registry_authorities: [\"not a login\"]}\n", "is not a GitHub login"},
		"repeated login": {"    - {registry_issue: 240, state: active, registry_authorities: [lead, LEAD]}\n", "more than once"},
		"no issue":       {"    - {registry_issue: 0, state: active, registry_authorities: [lead]}\n", "positive issue number"},
		"too many read": {strings.Repeat("", 0) +
			"    - {registry_issue: 1, state: active, registry_authorities: [lead]}\n" +
			"    - {registry_issue: 2, state: suspended, registry_authorities: [lead]}\n" +
			"    - {registry_issue: 3, state: active, registry_authorities: [lead]}\n" +
			"    - {registry_issue: 4, state: active, registry_authorities: [lead]}\n" +
			"    - {registry_issue: 5, state: active, registry_authorities: [lead]}\n", "at most 4"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := decodeConfig([]byte(base(tc.stacks)))
			if err != nil {
				t.Fatal(err)
			}
			problems := validateConfig(cfg)
			if !strings.Contains(strings.Join(problems, "\n"), tc.want) {
				t.Fatalf("problems %v lack %q", problems, tc.want)
			}
		})
	}
	// Completed stacks are not read, so they do not count toward the limit.
	completed := base("    - {registry_issue: 1, state: active, registry_authorities: [lead]}\n" +
		"    - {registry_issue: 2, state: active, registry_authorities: [lead]}\n" +
		"    - {registry_issue: 3, state: active, registry_authorities: [lead]}\n" +
		"    - {registry_issue: 4, state: active, registry_authorities: [lead]}\n" +
		"    - {registry_issue: 5, state: completed, registry_authorities: [lead]}\n")
	cfg, err = decodeConfig([]byte(completed))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateConfig(cfg); problems != nil {
		t.Fatalf("a completed fifth stack was refused: %v", problems)
	}
}

func TestParseStackRoundTrips(t *testing.T) {
	s, err := parseStack("#240:active:lead,second")
	if err != nil {
		t.Fatal(err)
	}
	if s.RegistryIssue != 240 || s.State != stackActive || len(s.RegistryAuthorities) != 2 {
		t.Fatalf("parseStack = %+v", s)
	}
	if got := formatStack(s); got != "240:active:lead,second" {
		t.Fatalf("formatStack = %q", got)
	}
	for _, bad := range []string{"240", "240:active", "x:active:lead", "0:active:lead"} {
		if _, err := parseStack(bad); err == nil {
			t.Errorf("parseStack(%q) was accepted", bad)
		}
	}
}

// The #137 read limit holds with stacks configured: one primary query, which
// also reads the trusted configuration and the registry, and one follow-up
// for the governing issue and the predecessor PR.
func TestStatusWithStacksStaysWithinTwoReads(t *testing.T) {
	dir := newGitRepo(t, "https://github.com/acme/app.git")
	isolateUserCache(t)
	config := strings.Replace(validConfigYAML, "project:\n",
		"project:\n  integration_branch: develop\n  stacks:\n    - registry_issue: 240\n      state: active\n      registry_authorities: [lead]\n", 1)
	writeFile(t, filepath.Join(dir, ".garage", "config.yaml"), config)

	registry := stackCurrentRegistry("acme/app", 240, 2)
	first, second := registry.Entries[0], registry.Entries[1]
	comment := currentRegistryComment(registry, "lead")
	anchor := "schema_version: 2\nproject:\n  integration_branch: develop\n"
	file := func(text string) map[string]any {
		return map[string]any{"file": map[string]any{"object": map[string]any{"text": text}}}
	}
	repo := map[string]any{"nameWithOwner": "acme/app"}
	empty := map[string]any{"totalCount": 0, "nodes": []any{}}
	primary, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{
		"defaultBranchRef":    map[string]any{"name": "main", "stackConfig": file(anchor)},
		"stackIntegrationRef": map[string]any{"target": file(config)},
		"stackRegistry0": map[string]any{"__typename": "Issue", "comments": map[string]any{"nodes": []any{map[string]any{
			"url": comment.URL, "body": comment.Body, "authorAssociation": "MEMBER", "author": map[string]any{"login": "lead"},
		}}}},
		"issueOrPullRequest": map[string]any{
			"__typename": "PullRequest", "number": 901, "title": "second", "url": "https://github.com/acme/app/pull/901",
			"state": "OPEN", "body": currentDependencyBody(240, second, first.Branch),
			"baseRefName": first.Branch, "baseRefOid": strings.Repeat("d", 40),
			"headRefName": second.Branch, "headRefOid": strings.Repeat("e", 40),
			"baseRepository": repo, "headRepository": repo,
			"comments": empty, "reviews": empty, "commits": empty, "closingIssuesReferences": empty,
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	gh := func(_ context.Context, args ...string) ([]byte, []byte, error) {
		joined := strings.Join(args, " ")
		calls = append(calls, joined)
		if strings.Contains(joined, "stackRegistry0") {
			return primary, nil, nil
		}
		fields := map[string]any{}
		for i, arg := range args {
			if i == 0 || args[i-1] != "-F" || !strings.HasPrefix(arg, "n") {
				continue
			}
			alias, value, _ := strings.Cut(arg, "=")
			switch value {
			case fmt.Sprint(second.Issue):
				fields["i"+strings.TrimPrefix(alias, "n")] = map[string]any{"__typename": "Issue", "number": second.Issue,
					"url": "https://github.com/acme/app/issues/501", "state": "OPEN", "comments": empty, "timelineItems": empty}
			case "801":
				fields["i"+strings.TrimPrefix(alias, "n")] = map[string]any{"__typename": "PullRequest", "number": 801,
					"url": "https://github.com/acme/app/pull/801", "state": "OPEN", "merged": false,
					"body": currentDependencyBody(240, first, "develop"), "baseRefName": "develop", "headRefName": first.Branch,
					"baseRepository": repo, "headRepository": repo}
			}
		}
		followUp, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": fields}})
		return followUp, nil, nil
	}
	var out strings.Builder
	if err := runStatus(context.Background(), 901, statusTestEnv(t, dir, gh), &out); err != nil {
		t.Fatalf("status: %v\n%s", err, out.String())
	}
	if len(calls) != 2 {
		t.Fatalf("status made %d GitHub reads, want 2:\n%s", len(calls), strings.Join(calls, "\n"))
	}
	assertContains(t, calls[0], "includeStacks=true", "integrationRef=refs/heads/develop", "r0=240", "i0=true")
	assertContains(t, out.String(),
		"pull-request kind: implementation, declared, with a registered destination in stack #240",
		"stack dependency declaration matches registry entry",
		"targets registered branch stack/issue-500 of stack #240 (E12)")
}

// D3 fails closed: while another active stack's registry is unresolved, it
// cannot be known whether that stack also enrolls the issue, so neither a
// feature PR nor a maintenance PR in this stack is granted a destination.
func TestUnresolvedActiveStackBlocksOverlapCheck(t *testing.T) {
	a := stackCurrentRegistry("acme/app", 240, 1)
	other := stackCurrentRegistry("acme/app", 250, 1) // also enrolls issue 500
	other.Entries[0].Branch = "other/issue-500"
	stacks := []stackConfig{
		{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}},
		{RegistryIssue: 250, State: stackActive, RegistryAuthorities: []string{"lead"}},
	}
	first := a.Entries[0]
	feature := currentDependencyBody(240, first, "develop")
	maintenance := fmt.Sprintf("## Governing issue\n\nRefs #%d\n\n## Pull request kind\n\nimplementation\n\n## Stack maintenance\n\n```yaml\ngarage_stack: 2\nprogram_issue: 240\nentry_issue: %d\npurpose: synchronize\nupstream: develop\nupstream_pr: 0\ntarget_branch: %s\n```\n",
		first.Issue, first.Issue, first.Branch)
	subjects := map[string]func(map[int][]ghComment) *ghItem{
		"feature": func(c map[int][]ghComment) *ghItem {
			return consumerStackItem(feature, "develop", first.Branch, stacks, c)
		},
		"maintenance": func(c map[int][]ghComment) *ghItem {
			return consumerStackItem(maintenance, first.Branch, "maintenance/stack-240/sync", stacks, c)
		},
	}
	malformed := ghComment{URL: "https://github.com/acme/app/issues/250#issuecomment-2",
		Body: stackRegistryMarker + "\n\nno YAML block\n", AuthorAssociation: "MEMBER", Author: &ghActor{Login: "lead"}}
	cases := map[string]func(*ghItem){
		"read failed": func(it *ghItem) { it.StackRegistries[250] = stackRegistryRead{Fetched: false} },
		"malformed": func(it *ghItem) {
			it.StackRegistries[250] = stackRegistryRead{Fetched: true, Comments: []ghComment{malformed}}
		},
		"no record": func(it *ghItem) { it.StackRegistries[250] = stackRegistryRead{Fetched: true} },
		"invalid": func(it *ghItem) {
			bad := currentRegistryComment(other, "lead")
			bad.Body = strings.Replace(bad.Body, "program_issue: 250", "program_issue: 251", 1)
			it.StackRegistries[250] = stackRegistryRead{Fetched: true, Comments: []ghComment{bad}}
		},
	}
	for subjectName, subject := range subjects {
		for caseName, unresolve := range cases {
			t.Run(subjectName+"/"+caseName, func(t *testing.T) {
				item := subject(map[int][]ghComment{240: {currentRegistryComment(a, "lead")}})
				unresolve(item)
				got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil)
				if got.Valid || !strings.Contains(got.Problem, "also enrolled in active stack #250 is unknown") {
					t.Fatalf("%s PR with an unresolved other active stack = %+v", subjectName, got)
				}
			})
		}
		t.Run(subjectName+"/resolved, no overlap", func(t *testing.T) {
			disjoint := stackCurrentRegistry("acme/app", 250, 1)
			disjoint.Entries[0].Issue, disjoint.Entries[0].Branch = 600, "other/issue-600"
			item := subject(map[int][]ghComment{240: {currentRegistryComment(a, "lead")}, 250: {currentRegistryComment(disjoint, "lead")}})
			if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
				t.Fatalf("%s PR once the other stack is resolved = %+v", subjectName, got)
			}
		})
		t.Run(subjectName+"/resolved, overlapping", func(t *testing.T) {
			item := subject(map[int][]ghComment{240: {currentRegistryComment(a, "lead")}, 250: {currentRegistryComment(other, "lead")}})
			if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); got.Valid ||
				!strings.Contains(got.Problem, "more than one active stack") {
				t.Fatalf("%s PR in two active stacks = %+v", subjectName, got)
			}
		})
	}
	// A suspended or completed other stack is never read for eligibility,
	// so its state does not block an active stack's PR.
	for _, state := range []string{stackSuspended, stackCompleted} {
		withState := []stackConfig{stacks[0], {RegistryIssue: 250, State: state, RegistryAuthorities: []string{"lead"}}}
		item := consumerStackItem(feature, "develop", first.Branch, withState, map[int][]ghComment{240: {currentRegistryComment(a, "lead")}})
		item.StackRegistries[250] = stackRegistryRead{Fetched: false}
		if got := validateStackDeclaration(item, "github.example", "acme/app", "develop", "", nil); !got.Valid {
			t.Fatalf("a %s other stack blocked an active stack's PR: %+v", state, got)
		}
	}
}
