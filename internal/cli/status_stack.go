package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Stacked pull requests (E12). A project lists its stacks in configuration;
// each stack's registry is the latest counted registry record on its registry
// issue, written by one of its configured registry authorities.
//
// Two registry formats exist. garage_stack: 2 is the current format. The
// historical garage_stack: 1 format is the #192 GitLab stack's, which is
// suspended and frozen; it is read exactly as recorded, with the rules it was
// recorded under, and only on issue #192 (#224 D4).
const (
	stackRegistryMarker = "[WORKFLOW OWNER — STACK REGISTRY]"
	stackFormatCurrent  = 2

	legacyStackFormat                  = 1
	legacyStackRegistryMarker          = "[WORKFLOW OWNER — GITLAB STACK REGISTRY]"
	legacyStackProgramIssue            = 192
	legacyStackPrerequisiteChangeIssue = 196
	legacyStackEntryCount              = 6
)

var stackBranchPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// stackMaintenancePrefix is the branch prefix of a stack's temporary
// maintenance heads: maintenance/stack-<registry issue>/.
func stackMaintenancePrefix(registryIssue int) string {
	return fmt.Sprintf("maintenance/stack-%d/", registryIssue)
}

type stackPrerequisite struct {
	Issue       int    `yaml:"issue,omitempty"`
	PullRequest *int   `yaml:"pull_request,omitempty"`
	Branch      string `yaml:"branch"`
}

// An omitted prerequisite PR reserves the dependency without asserting that
// the predecessor's implementation PR already exists.
func (p stackPrerequisite) pullRequestNumber() int {
	if p.PullRequest == nil {
		return 0
	}
	return *p.PullRequest
}

type stackRegistryEntry struct {
	Issue              int               `yaml:"issue"`
	Sequence           int               `yaml:"sequence"`
	Branch             string            `yaml:"branch"`
	DirectPrerequisite stackPrerequisite `yaml:"direct_prerequisite"`
}

type stackRegistry struct {
	GarageStack          int                  `yaml:"garage_stack"`
	ProgramIssue         int                  `yaml:"program_issue"`
	Repository           string               `yaml:"repository"`
	PrerequisiteChangePR int                  `yaml:"prerequisite_change_pr,omitempty"`
	Entries              []stackRegistryEntry `yaml:"entries"`
}

// legacy reports whether the registry uses the historical #192 format.
func (r *stackRegistry) legacy() bool { return r.GarageStack == legacyStackFormat }

type stackDependency struct {
	GarageStack             int    `yaml:"garage_stack"`
	ProgramIssue            int    `yaml:"program_issue"`
	Sequence                int    `yaml:"sequence"`
	DirectPrerequisiteIssue int    `yaml:"direct_prerequisite_issue"`
	DirectPrerequisitePR    int    `yaml:"direct_prerequisite_pr"`
	TargetBranch            string `yaml:"target_branch"`
}

type stackMaintenance struct {
	GarageStack       int    `yaml:"garage_stack"`
	ProgramIssue      int    `yaml:"program_issue"`
	EntryIssue        int    `yaml:"entry_issue"`
	Purpose           string `yaml:"purpose"`
	Upstream          string `yaml:"upstream"`
	UpstreamPR        int    `yaml:"upstream_pr"`
	TargetBranch      string `yaml:"target_branch"`
	CorrectionRecord  string `yaml:"correction_record,omitempty"`
	Agent2Disposition string `yaml:"agent2_disposition,omitempty"`
}

type stackRegistryRecord struct {
	Registry *stackRegistry
	Marker   string
	URL      string
	Problem  string
}

type stackValidation struct {
	Present     bool
	Valid       bool
	Unknown     bool
	Maintenance bool
	// Historical is set when a suspended stack's declaration matches its
	// registry as recorded: history, never a stack destination.
	Historical    bool
	RegistryIssue int
	RegistryURL   string
	Entry         *stackRegistryEntry
	Problem       string
}

func parseStackDependency(body string) (*stackDependency, bool, error) {
	raw, present, err := stackSectionYAML(body, "Stack dependency")
	if err != nil || !present {
		return nil, present, err
	}
	var declaration stackDependency
	if err := decodeStrictYAML(raw, &declaration); err != nil {
		return nil, true, err
	}
	return &declaration, true, nil
}

func parseStackMaintenance(body string) (*stackMaintenance, bool, error) {
	raw, present, err := stackSectionYAML(body, "Stack maintenance")
	if err != nil || !present {
		return nil, present, err
	}
	var declaration stackMaintenance
	if err := decodeStrictYAML(raw, &declaration); err != nil {
		return nil, true, err
	}
	return &declaration, true, nil
}

func stackSectionYAML(body, name string) (string, bool, error) {
	section, present := bodySection(body, name)
	if !present {
		return "", false, nil
	}
	if strings.TrimSpace(section) == "" {
		return "", false, nil
	}
	raw, ok := firstYAMLBlock(section)
	if !ok {
		return "", true, fmt.Errorf("the Stack %s section has no fenced YAML block", strings.ToLower(name))
	}
	return raw, true, nil
}

func decodeStrictYAML(raw string, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.KnownFields(true)
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("more than one YAML document")
	}
	return nil
}

// stackRecordAuthor reports whether a comment counts as a stack authority's
// record: a counted author association, and an author login that the stack's
// configuration names (#224 D2). Association alone never counts, and a
// comment without a returned author never counts.
func stackRecordAuthor(comment ghComment, authorities []string) bool {
	if !contains(countedAssociations, comment.AuthorAssociation) || comment.Author == nil {
		return false
	}
	for _, login := range authorities {
		if strings.EqualFold(login, comment.Author.Login) {
			return true
		}
	}
	return false
}

// latestStackRegistry returns the latest registry record among a registry
// issue's comments that one of authorities wrote. Either marker is read; which
// format a marker may carry is checked by validateStackRegistry.
func latestStackRegistry(comments []ghComment, authorities []string) stackRegistryRecord {
	var latest *ghComment
	marker := ""
	for i := range comments {
		comment := &comments[i]
		if !stackRecordAuthor(*comment, authorities) {
			continue
		}
		body := strings.ReplaceAll(comment.Body, "\r\n", "\n")
		first, _, _ := strings.Cut(strings.TrimLeft(body, " \t\n"), "\n")
		if first = strings.TrimSpace(first); first == stackRegistryMarker || first == legacyStackRegistryMarker {
			latest, marker = comment, first
		}
	}
	if latest == nil {
		return stackRegistryRecord{Problem: "the registry issue has no Stack Registry record by a configured registry authority"}
	}
	body := strings.ReplaceAll(latest.Body, "\r\n", "\n")
	_, rest, _ := strings.Cut(strings.TrimLeft(body, " \t\n"), "\n")
	raw, ok := firstYAMLBlock(rest)
	if !ok {
		return stackRegistryRecord{URL: latest.URL, Marker: marker, Problem: "the latest Stack Registry record has no fenced YAML block"}
	}
	var registry stackRegistry
	if err := decodeStrictYAML(raw, &registry); err != nil {
		return stackRegistryRecord{URL: latest.URL, Marker: marker, Problem: "the latest Stack Registry record is malformed: " + err.Error()}
	}
	return stackRegistryRecord{Registry: &registry, Marker: marker, URL: latest.URL}
}

// validateStackRegistry checks a registry record from the registry issue of
// a configured stack: its format and marker, its repository, and its single
// linear dependency chain, starting at the integration branch.
func validateStackRegistry(registry *stackRegistry, marker string, registryIssue int, repository, integration, release string) error {
	switch registry.GarageStack {
	case stackFormatCurrent:
		if marker != stackRegistryMarker {
			return fmt.Errorf("a garage_stack: 2 registry must begin with %s", stackRegistryMarker)
		}
		if registry.ProgramIssue != registryIssue {
			return fmt.Errorf("the registry must declare program_issue: %d, its registry issue", registryIssue)
		}
		if registry.PrerequisiteChangePR != 0 {
			return errors.New("a garage_stack: 2 registry has no prerequisite_change_pr")
		}
		if len(registry.Entries) < 1 {
			return errors.New("the registry must contain at least one entry")
		}
	case legacyStackFormat:
		// The historical #192 format, read exactly as it was recorded.
		if marker != legacyStackRegistryMarker || registry.ProgramIssue != legacyStackProgramIssue ||
			registryIssue != legacyStackProgramIssue {
			return errors.New("garage_stack: 1 is the historical #192 GitLab stack format; it is read only on issue #192, with its own marker and program_issue: 192")
		}
		if registry.PrerequisiteChangePR < 1 {
			return errors.New("the registry does not identify the merged prerequisite-change pull request")
		}
		if len(registry.Entries) != legacyStackEntryCount {
			return fmt.Errorf("the registry must contain exactly %d feature entries", legacyStackEntryCount)
		}
	default:
		return fmt.Errorf("the registry must declare garage_stack: %d (or %d, the historical #192 format), not %d",
			stackFormatCurrent, legacyStackFormat, registry.GarageStack)
	}
	if registry.Repository == "" || !strings.EqualFold(registry.Repository, repository) {
		return fmt.Errorf("the registry repository %q does not match %s", registry.Repository, repository)
	}
	byIssue := make(map[int]stackRegistryEntry, len(registry.Entries))
	branches := make(map[string]bool, len(registry.Entries))
	for i, entry := range registry.Entries {
		if entry.Issue < 1 || entry.Sequence != i+1 {
			return fmt.Errorf("registry entry %d must have a positive issue and sequence %d", i+1, i+1)
		}
		if _, exists := byIssue[entry.Issue]; exists {
			return fmt.Errorf("issue #%d appears more than once in the registry", entry.Issue)
		}
		if !validStackBranch(entry.Branch) || entry.Branch == integration || entry.Branch == release ||
			strings.HasPrefix(entry.Branch, "maintenance/") {
			return fmt.Errorf("registry entry #%d has an invalid or reserved branch %q", entry.Issue, entry.Branch)
		}
		if branches[entry.Branch] {
			return fmt.Errorf("branch %q appears more than once in the registry", entry.Branch)
		}
		switch {
		case i == 0 && !registry.legacy():
			// A current-format stack starts at the integration branch itself.
			if entry.DirectPrerequisite.Branch != integration || entry.DirectPrerequisite.Issue != 0 ||
				entry.DirectPrerequisite.PullRequest != nil {
				return fmt.Errorf("the first entry must depend directly on the integration branch: direct_prerequisite names only branch: %s", integration)
			}
		case entry.DirectPrerequisite.Issue < 1 ||
			(entry.DirectPrerequisite.PullRequest != nil && entry.DirectPrerequisite.pullRequestNumber() < 1) ||
			!validStackBranch(entry.DirectPrerequisite.Branch):
			return fmt.Errorf("registry entry #%d has an incomplete direct prerequisite", entry.Issue)
		case i == 0:
			if entry.DirectPrerequisite.Issue != legacyStackPrerequisiteChangeIssue ||
				entry.DirectPrerequisite.pullRequestNumber() != registry.PrerequisiteChangePR ||
				entry.DirectPrerequisite.Branch != integration {
				return errors.New("the first entry must depend on issue #196's merged prerequisite-change PR into E1")
			}
		default:
			previous := registry.Entries[i-1]
			if entry.DirectPrerequisite.Issue != previous.Issue || entry.DirectPrerequisite.Branch != previous.Branch {
				return fmt.Errorf("registry entry #%d must depend directly on entry #%d and its registered branch",
					entry.Issue, previous.Issue)
			}
		}
		branches[entry.Branch] = true
		byIssue[entry.Issue] = entry
	}
	return nil
}

func validStackBranch(branch string) bool {
	return branch != "" && stackBranchPattern.MatchString(branch) &&
		!strings.HasPrefix(branch, "/") && !strings.HasSuffix(branch, "/") &&
		!strings.Contains(branch, "//") && !strings.Contains(branch, "..") &&
		!strings.Contains(branch, "@{")
}

// configuredStack is one configured stack (E12) with its registry as read.
// Registry is set only when the stack is not completed and its latest
// registry record is valid.
type configuredStack struct {
	Config   stackConfig
	Record   stackRegistryRecord
	Registry *stackRegistry
	Problem  string
}

func (s configuredStack) label() string { return fmt.Sprintf("stack #%d", s.Config.RegistryIssue) }

// stackEnvironment is the stack configuration status evaluates: the
// configured stacks, trusted only when the configuration on GitHub confirms
// this checkout's.
type stackEnvironment struct {
	Configured bool
	// Problem is why the stack configuration is not trusted; while it is set,
	// no stack grants anything.
	Problem string
	Stacks  []configuredStack
}

func (e stackEnvironment) stack(registryIssue int) *configuredStack {
	for i := range e.Stacks {
		if e.Stacks[i].Config.RegistryIssue == registryIssue {
			return &e.Stacks[i]
		}
	}
	return nil
}

// trustedStackConfig is the part of a .garage/config.yaml read from GitHub
// that stack trust uses. It is decoded leniently: the copy on another branch
// may be older or newer than this garage.
type trustedStackConfig struct {
	Project *struct {
		IntegrationBranch *string       `yaml:"integration_branch"`
		Stacks            []stackConfig `yaml:"stacks"`
	} `yaml:"project"`
}

func parseTrustedStackConfig(text string) (trustedStackConfig, error) {
	var cfg trustedStackConfig
	err := yaml.Unmarshal([]byte(text), &cfg)
	return cfg, err
}

// stackTrustProblem decides whether this checkout's stack configuration may
// be used (#224 D2). The integration branch's configuration is the trusted
// source, and the default branch anchors which branch that is: a pull request
// cannot make its own branch the trusted source by renaming E1. The checkout's
// configuration only chose what was read; it must equal the trusted copy.
func stackTrustProblem(it *ghItem, integration string) string {
	trust := it.StackTrust
	switch {
	case !trust.Fetched:
		return "the trusted stack configuration was not read from GitHub"
	case trust.DefaultConfig == nil:
		return "the default branch has no .garage/config.yaml, so the integration branch cannot be confirmed"
	case trust.IntegrationConfig == nil:
		return fmt.Sprintf("the integration branch %s has no .garage/config.yaml on GitHub", integration)
	}
	anchor, err := parseTrustedStackConfig(*trust.DefaultConfig)
	if err != nil {
		return "the default branch's .garage/config.yaml cannot be read: " + oneLine(err.Error())
	}
	anchored := defaultIntegrationBranch
	if anchor.Project != nil && anchor.Project.IntegrationBranch != nil {
		anchored = *anchor.Project.IntegrationBranch
	}
	if anchored != integration {
		return fmt.Sprintf("the default branch's configuration names integration branch %s, not %s; stack configuration is trusted only on the integration branch the default branch names",
			anchored, integration)
	}
	trusted, err := parseTrustedStackConfig(*trust.IntegrationConfig)
	if err != nil {
		return fmt.Sprintf("the .garage/config.yaml on %s cannot be read: %s", integration, oneLine(err.Error()))
	}
	var trustedStacks []stackConfig
	if trusted.Project != nil {
		trustedStacks = trusted.Project.Stacks
	}
	if !equalStackConfigs(trustedStacks, it.StackConfigs) {
		return fmt.Sprintf("this checkout's stacks (E12) differ from the configuration on %s; only the configuration on %s is trusted",
			integration, integration)
	}
	return ""
}

func equalStackConfigs(a, b []stackConfig) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

// resolveStacks evaluates the configured stacks for one status read.
func resolveStacks(it *ghItem, repository, integration, release string) stackEnvironment {
	env := stackEnvironment{Configured: len(it.StackConfigs) > 0}
	if !env.Configured {
		return env
	}
	env.Problem = stackTrustProblem(it, integration)
	for _, cfg := range it.StackConfigs {
		s := configuredStack{Config: cfg}
		read, ok := it.StackRegistries[cfg.RegistryIssue]
		switch {
		case cfg.State == stackCompleted:
			s.Problem = s.label() + " is completed"
		case !ok || !read.Fetched:
			s.Problem = fmt.Sprintf("the registry on issue #%d was not read", cfg.RegistryIssue)
		default:
			s.Record = latestStackRegistry(read.Comments, cfg.RegistryAuthorities)
			switch {
			case s.Record.Registry == nil:
				s.Problem = fmt.Sprintf("%s: %s", s.label(), s.Record.Problem)
			default:
				if err := validateStackRegistry(s.Record.Registry, s.Record.Marker, cfg.RegistryIssue,
					repository, integration, release); err != nil {
					s.Problem = fmt.Sprintf("%s: %s", s.label(), err.Error())
				} else {
					s.Registry = s.Record.Registry
				}
			}
		}
		env.Stacks = append(env.Stacks, s)
	}
	return env
}

func statusReferencesToFetch(it *ghItem, host, repository, integration, release string) []int {
	numbers := append([]int(nil), bodyIssuesToFetch(it)...)
	numbers = append(numbers, stackPRReferencesToFetch(it, host, repository, integration, release)...)
	seen := make(map[int]bool, len(numbers))
	result := numbers[:0]
	for _, number := range numbers {
		if number < 1 || seen[number] {
			continue
		}
		seen[number] = true
		result = append(result, number)
	}
	return result
}

// stackPRReferencesToFetch names the predecessor pull requests the stack
// subject's validation reads: the legacy prerequisite-change PR, and each
// registered predecessor feature PR. Nothing is read for a subject in no
// readable stack, or while the stack configuration is not trusted.
func stackPRReferencesToFetch(it *ghItem, host, repository, integration, release string) []int {
	env := resolveStacks(it, repository, integration, release)
	if !env.Configured || env.Problem != "" {
		return nil
	}
	stack, entry, ok := stackSubject(it, env)
	if !it.isPullRequest() {
		stack, entry, ok = stackIssueEntry(it.Number, env)
		if ok && (stack.Config.State != stackActive || activeMembershipProblem(env, stack, it.Number) != "") {
			return nil
		}
	}
	if !ok || stack.Registry == nil {
		return nil
	}
	registry := stack.Registry
	var numbers []int
	if registry.PrerequisiteChangePR > 0 {
		numbers = append(numbers, registry.PrerequisiteChangePR)
	}
	for i := 0; i < entry.Sequence; i++ {
		if number := registry.Entries[i].DirectPrerequisite.pullRequestNumber(); number > 0 {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

// stackIssueEntry uses the governing issue's identity, never references in
// its prose. Prefer active enrollment; suspended records are history only.
func stackIssueEntry(issue int, env stackEnvironment) (*configuredStack, stackRegistryEntry, bool) {
	for _, state := range []string{stackActive, stackSuspended} {
		for i := range env.Stacks {
			stack := &env.Stacks[i]
			if stack.Config.State != state || stack.Registry == nil {
				continue
			}
			if entry, ok := stackRegistryEntries(stack.Registry)[issue]; ok {
				return stack, entry, true
			}
		}
	}
	return nil, stackRegistryEntry{}, false
}

// issueStackDestination reports routing facts before the subject has a PR.
// It never invents a PR or certifies implementation approval or protection.
type issueStackDestination struct {
	Stack   *configuredStack
	Entry   *stackRegistryEntry
	Target  string
	Problem string
}

func stackDestinationForIssue(it *ghItem, repository, integration, release string) *issueStackDestination {
	env := resolveStacks(it, repository, integration, release)
	if !env.Configured {
		return nil
	}
	result := &issueStackDestination{}
	if env.Problem != "" {
		result.Problem = env.Problem
		return result
	}
	stack, entry, found := stackIssueEntry(it.Number, env)
	if found {
		result.Stack, result.Entry = stack, &entry
		if stack.Config.State == stackActive {
			if problem := activeMembershipProblem(env, stack, it.Number); problem != "" {
				result.Problem = problem
				return result
			}
		}
	}
	// Unknown membership in any active registry grants no destination, even
	// if another readable registry does not enroll this issue.
	for _, s := range env.Stacks {
		if s.Config.State == stackActive && s.Registry == nil {
			result.Problem = "stack membership is unknown: " + s.Problem
			return result
		}
	}
	if !found {
		return nil
	}
	if stack.Config.State != stackActive {
		result.Problem = stack.label() + " is suspended; its registry is history only"
		return result
	}
	if it.State != "OPEN" {
		result.Problem = "the governing issue is not open"
		return result
	}
	// Validate the existing predecessors, not a fictional subject PR. A
	// dependent's own missing binding also blocks it before its PR exists.
	for i := 0; i < entry.Sequence; i++ {
		if problem := stackPrerequisitePRProblem(stack.Registry, stack.Registry.Entries[i]); problem != "" {
			result.Problem = problem
			return result
		}
	}
	chain := newStackChain(it.StatusPRs, stack.Registry, integration)
	if problem := chain.problemThrough(entry.Sequence - 1); problem != "" {
		result.Problem = problem
		return result
	}
	result.Target, result.Problem = chain.permittedTarget(entry.Sequence, nil)
	return result
}

// stackSubject finds the stack and entry a pull request's stack evaluation
// concerns: the stack its declaration names, or else the readable stack that
// enrolls its governing issue (an active one first).
func stackSubject(it *ghItem, env stackEnvironment) (*configuredStack, stackRegistryEntry, bool) {
	dependency, _, _ := parseStackDependency(it.Body)
	maintenance, _, _ := parseStackMaintenance(it.Body)
	if dependency != nil || maintenance != nil {
		program := 0
		if dependency != nil {
			program = dependency.ProgramIssue
		} else {
			program = maintenance.ProgramIssue
		}
		stack := env.stack(program)
		if stack == nil || stack.Registry == nil {
			return stack, stackRegistryEntry{}, stack != nil
		}
		entry, ok := stackEntryForStatus(it, stack.Registry)
		return stack, entry, ok
	}
	for _, state := range []string{stackActive, stackSuspended} {
		for i := range env.Stacks {
			stack := &env.Stacks[i]
			if stack.Config.State != state || stack.Registry == nil {
				continue
			}
			if entry, ok := stackEntryForStatus(it, stack.Registry); ok {
				return stack, entry, true
			}
		}
	}
	return nil, stackRegistryEntry{}, false
}

// activeEnrollments lists the active stacks whose valid registry enrolls
// issue. A governing issue may belong to at most one active stack (#224 D3).
func activeEnrollments(env stackEnvironment, issue int) []int {
	var stacks []int
	for _, stack := range env.Stacks {
		if stack.Config.State != stackActive || stack.Registry == nil {
			continue
		}
		if _, ok := stackRegistryEntries(stack.Registry)[issue]; ok {
			stacks = append(stacks, stack.Config.RegistryIssue)
		}
	}
	return stacks
}

func validateStackDeclaration(it *ghItem, host, repository, integration, release string, governing []ghClosingIssue) stackValidation {
	dependency, dependencyPresent, dependencyErr := parseStackDependency(it.Body)
	maintenance, maintenancePresent, maintenanceErr := parseStackMaintenance(it.Body)
	result := stackValidation{Present: dependencyPresent || maintenancePresent, Maintenance: maintenancePresent}
	fail := func(problem string) stackValidation {
		result.Problem = problem
		return result
	}
	if dependencyPresent && maintenancePresent {
		return fail("a pull request cannot declare both Stack dependency and Stack maintenance")
	}
	if dependencyErr != nil {
		return fail(dependencyErr.Error())
	}
	if maintenanceErr != nil {
		return fail(maintenanceErr.Error())
	}
	env := resolveStacks(it, repository, integration, release)
	if !env.Configured {
		if result.Present {
			return fail("stacked pull requests are not enabled: this project's configuration lists no stacks (E12)")
		}
		return result
	}
	if env.Problem != "" {
		if result.Present {
			return fail(env.Problem)
		}
		result.Unknown = true
		result.Problem = env.Problem
		return result
	}

	stack, entry, enrolled := stackSubject(it, env)
	if result.Present {
		program := 0
		if dependency != nil {
			program = dependency.ProgramIssue
		} else {
			program = maintenance.ProgramIssue
		}
		if stack == nil {
			return fail(fmt.Sprintf("the declared program_issue #%d is not a configured stack (E12)", program))
		}
	} else if !enrolled || stack.Config.State != stackActive {
		// An undeclared PR is a stack candidate only when an active stack
		// enrolls its governing issue. An unreadable active registry leaves
		// membership unknown.
		for _, s := range env.Stacks {
			if s.Config.State == stackActive && s.Registry == nil {
				result.Unknown = true
				result.Problem = s.Problem
				return result
			}
		}
		return result
	}
	result.Present = true
	result.RegistryIssue = stack.Config.RegistryIssue
	result.RegistryURL = stack.Record.URL
	switch {
	case stack.Config.State == stackCompleted:
		return fail(stack.label() + " is completed; a completed stack grants no stack destination")
	case stack.Registry == nil:
		return fail(stack.Problem)
	}
	if !dependencyPresent && !maintenancePresent {
		return fail(fmt.Sprintf("a pull request for an issue enrolled in %s must include its required stack declaration", stack.label()))
	}
	if stack.Config.State == stackActive {
		issue := entry.Issue
		switch {
		case dependency != nil:
			if issues := governingIssueNumbers(it.Body); len(issues) == 1 {
				issue = issues[0]
			}
		case maintenance != nil:
			issue = maintenance.EntryIssue
		}
		if problem := activeMembershipProblem(env, stack, issue); problem != "" {
			return fail(problem)
		}
	}
	validEntry, problem := validateStackSubject(it, stack, dependency, maintenance, integration, governing)
	if stack.Config.State == stackSuspended {
		if problem != "" {
			return fail(fmt.Sprintf("%s is suspended, and its declaration does not match its registry as recorded: %s", stack.label(), problem))
		}
		result.Historical = true
		result.Entry = &validEntry
		return fail(fmt.Sprintf("%s is suspended: the declaration matches its registry as recorded, but a suspended stack grants no stack destination", stack.label()))
	}
	if problem != "" {
		return fail(problem)
	}
	result.Valid = true
	result.Entry = &validEntry
	return result
}

// activeMembershipProblem reports why issue cannot take a destination in
// stack: it is enrolled in another active stack too, or whether it is cannot
// be known because another active stack's registry is unresolved (not read,
// no counted record, malformed, or invalid). Either fails closed: a governing
// issue may belong to only one active stack (#224 D3).
func activeMembershipProblem(env stackEnvironment, stack *configuredStack, issue int) string {
	if active := activeEnrollments(env, issue); len(active) > 1 {
		return fmt.Sprintf("issue #%d is enrolled in more than one active stack (%s); a governing issue may belong to only one", issue, stackList(active))
	}
	for _, other := range env.Stacks {
		if other.Config.RegistryIssue == stack.Config.RegistryIssue || other.Config.State != stackActive || other.Registry != nil {
			continue
		}
		return fmt.Sprintf("whether issue #%d is also enrolled in active %s is unknown (%s); a governing issue may belong to only one active stack, so no stack destination is granted",
			issue, other.label(), other.Problem)
	}
	return ""
}

func stackList(issues []int) string {
	parts := make([]string, len(issues))
	for i, issue := range issues {
		parts[i] = fmt.Sprintf("#%d", issue)
	}
	return strings.Join(parts, ", ")
}

// validateStackSubject applies the feature or maintenance rules of one
// stack to the status subject. It returns the subject's registry entry, or
// why the subject does not satisfy them.
func validateStackSubject(it *ghItem, stack *configuredStack, dependency *stackDependency, maintenance *stackMaintenance,
	integration string, governing []ghClosingIssue) (stackRegistryEntry, string) {
	registry := stack.Registry
	entries := stackRegistryEntries(registry)
	if !it.isPullRequest() || declaredKind(it.Body) != kindImplementation {
		return stackRegistryEntry{}, "a stack feature or maintenance pull request must declare kind implementation"
	}
	if !objectNamePattern.MatchString(it.BaseRefOid) {
		return stackRegistryEntry{}, "the current target branch commit was not available from GitHub"
	}
	chain := newStackChain(it.StatusPRs, registry, integration)
	if dependency != nil {
		issues := governingIssueNumbers(it.Body)
		if len(issues) != 1 {
			return stackRegistryEntry{}, "a stack feature pull request must name exactly one governing feature issue"
		}
		entry, ok := entries[issues[0]]
		if !ok {
			return stackRegistryEntry{}, fmt.Sprintf("governing issue #%d is not enrolled in %s", issues[0], stack.label())
		}
		if problem := stackPrerequisitePRProblem(registry, entry); problem != "" {
			return entry, problem
		}
		// The subject is judged by the same feature rule as its predecessors.
		chain.features[entry.Sequence] = stackFactsFromItem(it)
		if problem := chain.problemThrough(entry.Sequence); problem != "" {
			return entry, problem
		}
		return entry, ""
	}
	if maintenance.GarageStack != registry.GarageStack || maintenance.ProgramIssue != registry.ProgramIssue {
		return stackRegistryEntry{}, fmt.Sprintf("Stack maintenance must declare garage_stack: %d and program_issue: %d",
			registry.GarageStack, registry.ProgramIssue)
	}
	entry, ok := entries[maintenance.EntryIssue]
	if !ok {
		return stackRegistryEntry{}, fmt.Sprintf("maintenance entry issue #%d is not enrolled in %s", maintenance.EntryIssue, stack.label())
	}
	if problem := stackPrerequisitePRProblem(registry, entry); problem != "" {
		return entry, problem
	}
	issues := governingIssueNumbers(it.Body)
	if len(issues) != 1 || issues[0] != entry.Issue {
		return entry, fmt.Sprintf("maintenance must govern only its registered issue #%d", entry.Issue)
	}
	if maintenance.TargetBranch != entry.Branch || it.BaseRefName != entry.Branch {
		return entry, fmt.Sprintf("maintenance target must be registered branch %s", entry.Branch)
	}
	if problem := chain.refOwnerProblem("the maintenance PR", "base", it.BaseRefName, it.BaseRepository.name()); problem != "" {
		return entry, problem
	}
	prefix := stackMaintenancePrefix(registry.ProgramIssue)
	if !validStackBranch(it.HeadRefName) || !strings.HasPrefix(it.HeadRefName, prefix) ||
		len(it.HeadRefName) == len(prefix) || containsStackBranch(registry.Entries, it.HeadRefName) {
		return entry, fmt.Sprintf("maintenance must use a temporary %s... branch", prefix)
	}
	propagation := false
	switch maintenance.Purpose {
	case "correction":
		if maintenance.Upstream != entry.Branch || maintenance.UpstreamPR != 0 {
			return entry, "a correction maintenance PR must use its registered target as upstream and no upstream PR"
		}
		if problem := validateStackCorrection(governing, entry.Issue, maintenance.CorrectionRecord, maintenance.Agent2Disposition); problem != "" {
			return entry, problem
		}
	case "synchronize":
		switch maintenance.Upstream {
		case integration:
			if maintenance.UpstreamPR != 0 {
				return entry, "a synchronization from the integration branch must not name an upstream PR"
			}
		case entry.DirectPrerequisite.Branch:
			if maintenance.UpstreamPR != entry.DirectPrerequisite.pullRequestNumber() {
				return entry, "dependent propagation must name the registered direct-prerequisite PR"
			}
			propagation = true
		default:
			return entry, "synchronization upstream must be the integration branch or the direct-prerequisite branch"
		}
		if maintenance.CorrectionRecord != "" || maintenance.Agent2Disposition != "" {
			return entry, "a synchronization must not include correction evidence links"
		}
	default:
		return entry, "Stack maintenance purpose must be correction or synchronize"
	}
	// Maintenance reuses feature-chain validation for every predecessor of
	// its entry, in addition to its own target and upstream requirements.
	if problem := chain.problemThrough(entry.Sequence - 1); problem != "" {
		return entry, problem
	}
	if propagation {
		upstream := chain.features[entry.Sequence-1]
		if !upstream.Read || upstream.Number != maintenance.UpstreamPR || upstream.HeadRefName != maintenance.Upstream {
			return entry, "the propagation upstream PR is not the registered direct prerequisite"
		}
		if problem := chain.refOwnerProblem("the propagation upstream PR", "head",
			upstream.HeadRefName, upstream.HeadRepository); problem != "" {
			return entry, problem
		}
	}
	return entry, ""
}

func stackRegistryEntries(registry *stackRegistry) map[int]stackRegistryEntry {
	entries := make(map[int]stackRegistryEntry, len(registry.Entries))
	for _, entry := range registry.Entries {
		entries[entry.Issue] = entry
	}
	return entries
}

func stackEntryForStatus(it *ghItem, registry *stackRegistry) (stackRegistryEntry, bool) {
	entries := stackRegistryEntries(registry)
	if maintenance, present, err := parseStackMaintenance(it.Body); present && err == nil && maintenance != nil {
		entry, ok := entries[maintenance.EntryIssue]
		if ok && hasOnlyGoverningIssue(it.Body, entry.Issue) {
			return entry, true
		}
	}
	for _, issue := range governingIssueNumbers(it.Body) {
		if entry, ok := entries[issue]; ok {
			return entry, true
		}
	}
	return stackRegistryEntry{}, false
}

// stackFeatureFacts is the single representation of a registered feature pull
// request that stack validation reads. The status subject and every
// predecessor are converted to it, so one rule judges both.
type stackFeatureFacts struct {
	Read        bool
	Number      int
	State       string
	Merged      bool
	MergedAt    *time.Time
	Body        string
	BaseRefName string
	HeadRefName string
	// The repositories that own the base and head refs. A branch name is
	// only the registered branch when the registry's repository owns it.
	BaseRepository string
	HeadRepository string
}

func stackFactsFromItem(it *ghItem) stackFeatureFacts {
	return stackFeatureFacts{
		Read: true, Number: it.Number, State: it.State, Merged: it.Merged, MergedAt: it.MergedAt,
		Body: it.Body, BaseRefName: it.BaseRefName, HeadRefName: it.HeadRefName,
		BaseRepository: it.BaseRepository.name(), HeadRepository: it.HeadRepository.name(),
	}
}

func stackFactsFromStatusPR(prs map[int]ghStatusPR, number int) stackFeatureFacts {
	pr, ok := prs[number]
	if !ok || pr.Number != number {
		return stackFeatureFacts{Number: number}
	}
	return stackFeatureFacts{
		Read: true, Number: pr.Number, State: pr.State, Merged: pr.Merged, MergedAt: pr.MergedAt,
		Body: pr.Body, BaseRefName: pr.BaseRefName, HeadRefName: pr.HeadRefName,
		BaseRepository: pr.BaseRepository, HeadRepository: pr.HeadRepository,
	}
}

// refOwnerProblem reports why a pull request's base or head ref is not
// established as a branch of the registry's repository. An owner GitHub did
// not return establishes nothing.
func (c stackChain) refOwnerProblem(label, role, branch, owner string) string {
	switch {
	case owner == "":
		return fmt.Sprintf("%s: GitHub did not return the repository that owns its %s branch %s", label, role, branch)
	case !strings.EqualFold(owner, c.registry.Repository):
		return fmt.Sprintf("%s: its %s branch %s belongs to %s, not %s", label, role, branch, owner, c.registry.Repository)
	}
	return ""
}

// mergeState reports whether the pull request is merged or open. Any other
// state, or a merged state without a merge time, is a problem: neither the
// current-state rule nor the merge-time rule can be applied to it.
func (f stackFeatureFacts) mergeState() (merged bool, problem string) {
	switch {
	case !f.Read:
		return false, "was not read from GitHub"
	case f.State == "OPEN" && !f.Merged && f.MergedAt == nil:
		return false, ""
	case f.State == "MERGED" && f.Merged && f.MergedAt != nil:
		return true, ""
	case f.State == "MERGED" || f.Merged:
		return false, "is merged, but GitHub returned no consistent merge time"
	default:
		return false, "is neither open nor merged"
	}
}

// stackChain holds the registry and the facts of the prerequisite-change PR
// and of each entry's feature PR, keyed by sequence.
//
// GitHub does not allow the base of a merged pull request to change, so a
// merged PR's base is its merge destination. Merge times order the merges.
type stackChain struct {
	registry     *stackRegistry
	integration  string
	prerequisite stackFeatureFacts
	features     map[int]stackFeatureFacts
}

// newStackChain reads the registered predecessor PRs. The registry names the
// feature PR of every entry except the last, as its dependent's prerequisite.
func newStackChain(prs map[int]ghStatusPR, registry *stackRegistry, integration string) stackChain {
	chain := stackChain{
		registry: registry, integration: integration,
		features: make(map[int]stackFeatureFacts, len(registry.Entries)),
	}
	if registry.PrerequisiteChangePR > 0 {
		chain.prerequisite = stackFactsFromStatusPR(prs, registry.PrerequisiteChangePR)
	}
	for i := 1; i < len(registry.Entries); i++ {
		if number := registry.Entries[i].DirectPrerequisite.pullRequestNumber(); number > 0 {
			chain.features[i] = stackFactsFromStatusPR(prs, number)
		}
	}
	return chain
}

func (c stackChain) label(sequence int) string {
	entry := c.registry.Entries[sequence-1]
	if number := c.features[sequence].Number; number > 0 {
		return fmt.Sprintf("feature PR #%d for registered issue #%d", number, entry.Issue)
	}
	return fmt.Sprintf("the feature PR for registered issue #%d", entry.Issue)
}

// prerequisiteProblem checks the historical #192 stack's prerequisite-change
// PR: merged into E1, governing only issue #196. A current-format stack has no
// prerequisite-change PR; its first entry starts at the integration branch.
func (c stackChain) prerequisiteProblem() string {
	number := c.registry.PrerequisiteChangePR
	if number == 0 && !c.registry.legacy() {
		return ""
	}
	merged, problem := c.prerequisite.mergeState()
	switch {
	case problem != "":
		return fmt.Sprintf("prerequisite-change PR #%d %s", number, problem)
	case !merged:
		return fmt.Sprintf("prerequisite-change PR #%d is not merged", number)
	case c.prerequisite.BaseRefName != c.integration:
		return fmt.Sprintf("prerequisite-change PR #%d was merged into %s, not E1", number, c.prerequisite.BaseRefName)
	case !hasOnlyGoverningIssue(c.prerequisite.Body, legacyStackPrerequisiteChangeIssue):
		return fmt.Sprintf("prerequisite-change PR #%d must govern only issue #196", number)
	}
	return c.refOwnerProblem(fmt.Sprintf("prerequisite-change PR #%d", number), "base",
		c.prerequisite.BaseRefName, c.prerequisite.BaseRepository)
}

// permittedTarget returns the target the registry permits for the feature PR
// of sequence: now when at is nil, otherwise at that merge time. It is where
// the direct prerequisite's change is at that moment: the prerequisite's own
// branch while its PR is unmerged, and afterward the branch its change was
// merged into, followed through any later merge of that branch. It does not
// judge whether the chain is valid; problemThrough does.
func (c stackChain) permittedTarget(sequence int, at *time.Time) (string, string) {
	if problem := c.prerequisiteProblem(); problem != "" {
		return "", problem
	}
	if at != nil && c.registry.PrerequisiteChangePR > 0 && !c.prerequisite.MergedAt.Before(*at) {
		return "", fmt.Sprintf("%s was not merged after prerequisite-change PR #%d, or their merge times cannot be ordered",
			c.label(sequence), c.registry.PrerequisiteChangePR)
	}
	for holder := sequence - 1; holder >= 1; {
		facts := c.features[holder]
		merged, problem := facts.mergeState()
		switch {
		case problem != "":
			return "", fmt.Sprintf("%s %s", c.label(holder), problem)
		case !merged || (at != nil && at.Before(*facts.MergedAt)):
			return c.registry.Entries[holder-1].Branch, ""
		case at != nil && at.Equal(*facts.MergedAt):
			return "", fmt.Sprintf("the merge times of %s and %s are equal, so their order cannot be established",
				c.label(holder), c.label(sequence))
		}
		// The holder's change had merged by then. Follow it into an earlier
		// registered branch; any other destination is returned as it is.
		next := 0
		for i := 0; i < holder-1; i++ {
			if c.registry.Entries[i].Branch == facts.BaseRefName {
				next = i + 1
			}
		}
		if next == 0 {
			return facts.BaseRefName, ""
		}
		holder = next
	}
	return c.integration, ""
}

func stackPrerequisitePRProblem(registry *stackRegistry, entry stackRegistryEntry) string {
	if entry.Sequence == 1 && !registry.legacy() {
		// A current-format stack's first entry depends on the integration
		// branch itself, not on a pull request.
		return ""
	}
	if entry.DirectPrerequisite.pullRequestNumber() < 1 {
		return fmt.Sprintf("registry entry #%d has no direct-prerequisite PR; the Workflow Owner must register the existing predecessor PR before this entry can use the stack exception", entry.Issue)
	}
	return ""
}

// featureProblem is the one feature-validation rule. It applies to the
// feature PR of sequence wherever that PR is consumed: as the status subject,
// as a predecessor, or as a maintenance upstream.
//
// An open PR is judged by current state: its base and declared target must be
// the target permitted now. A merged PR is judged by merge-time state: its
// merge destination and declared target must be the target permitted when it
// merged. The declaration read is the PR's current body; GitHub does not show
// what the body said at merge time.
func (c stackChain) featureProblem(sequence int) string {
	entry := c.registry.Entries[sequence-1]
	if problem := stackPrerequisitePRProblem(c.registry, entry); problem != "" {
		return problem
	}
	facts := c.features[sequence]
	label := c.label(sequence)
	merged, problem := facts.mergeState()
	if problem != "" {
		return fmt.Sprintf("%s %s", label, problem)
	}
	if facts.HeadRefName != entry.Branch {
		return fmt.Sprintf("%s must have registered head branch %s", label, entry.Branch)
	}
	// The registered branch is that name in the registry's repository. The
	// same name in a fork is a different branch.
	if problem := c.refOwnerProblem(label, "head", facts.HeadRefName, facts.HeadRepository); problem != "" {
		return problem
	}
	if problem := c.refOwnerProblem(label, "base", facts.BaseRefName, facts.BaseRepository); problem != "" {
		return problem
	}
	if !hasOnlyGoverningIssue(facts.Body, entry.Issue) {
		return fmt.Sprintf("%s must name exactly its registered governing issue", label)
	}
	if declaredKind(facts.Body) != kindImplementation {
		return fmt.Sprintf("%s must declare kind implementation", label)
	}
	dependency, present, err := parseStackDependency(facts.Body)
	_, maintenancePresent, maintenanceErr := parseStackMaintenance(facts.Body)
	if err != nil || maintenanceErr != nil || !present || maintenancePresent || dependency == nil {
		return fmt.Sprintf("%s must include exactly its required Stack dependency declaration", label)
	}
	if dependency.GarageStack != c.registry.GarageStack || dependency.ProgramIssue != c.registry.ProgramIssue {
		return fmt.Sprintf("%s: Stack dependency must declare garage_stack: %d and program_issue: %d",
			label, c.registry.GarageStack, c.registry.ProgramIssue)
	}
	if dependency.Sequence != entry.Sequence ||
		dependency.DirectPrerequisiteIssue != entry.DirectPrerequisite.Issue ||
		dependency.DirectPrerequisitePR != entry.DirectPrerequisite.pullRequestNumber() {
		return fmt.Sprintf("%s: Stack dependency does not match the governing registry entry", label)
	}
	var at *time.Time
	if merged {
		at = facts.MergedAt
	}
	permitted, problem := c.permittedTarget(sequence, at)
	if problem != "" {
		return problem
	}
	if facts.BaseRefName != permitted {
		if merged {
			return fmt.Sprintf("%s merged into %s; the target permitted at its merge time was %s",
				label, facts.BaseRefName, permitted)
		}
		return fmt.Sprintf("%s targets %s; the current permitted target is %s", label, facts.BaseRefName, permitted)
	}
	if dependency.TargetBranch != permitted {
		return fmt.Sprintf("%s declares target_branch %s; its validated target is %s",
			label, dependency.TargetBranch, permitted)
	}
	return ""
}

// problemThrough reports whether the chain is valid from the prerequisite-
// change PR through the feature PR of sequence. Sequence 0 checks only the
// prerequisite-change PR.
func (c stackChain) problemThrough(sequence int) string {
	if problem := c.prerequisiteProblem(); problem != "" {
		return problem
	}
	for i := 1; i <= sequence; i++ {
		if problem := c.featureProblem(i); problem != "" {
			return problem
		}
	}
	return ""
}

func containsStackBranch(entries []stackRegistryEntry, branch string) bool {
	for _, entry := range entries {
		if entry.Branch == branch {
			return true
		}
	}
	return false
}

func hasOnlyGoverningIssue(body string, issue int) bool {
	numbers := governingIssueNumbers(body)
	return len(numbers) == 1 && numbers[0] == issue
}

func validateStackCorrection(governing []ghClosingIssue, issueNumber int, correctionURL, dispositionURL string) string {
	if correctionURL == "" || dispositionURL == "" {
		return "a correction maintenance PR must link its issue correction record and Agent #2 disposition"
	}
	for _, issue := range governing {
		if issue.Number != issueNumber {
			continue
		}
		records := parseWorkflowRecords(issue.Comments.Nodes, fmt.Sprintf("issue #%d", issue.Number))
		var correction *workflowRecord
		var disposition *workflowRecord
		for i := range records {
			record := &records[i]
			if !record.Counted {
				continue
			}
			if record.Comment.URL == correctionURL && record.isEvidence("correction") {
				correction = record
			}
			if record.Comment.URL == dispositionURL && record.isEvidence("review") &&
				record.Block.verdict() == "approved" && record.Block.RespondsTo == correctionURL {
				disposition = record
			}
		}
		if correction != nil && disposition != nil &&
			correction.Block.Issue == issueNumber && disposition.Block.Issue == issueNumber &&
			disposition.Block.artifact().Changeset == correction.Block.artifact().Changeset {
			latest := latestEvidence(records, "correction")
			if latest == nil || latest.Comment.URL != correctionURL {
				return "the correction link is not the latest issue correction record"
			}
			latestReview := latestEvidence(records, "review")
			if latestReview == nil || latestReview.Comment.URL != dispositionURL {
				return "the linked Agent #2 disposition is not the latest issue review"
			}
			return ""
		}
	}
	return "the linked correction record and approving Agent #2 disposition were not found on the governing issue"
}
