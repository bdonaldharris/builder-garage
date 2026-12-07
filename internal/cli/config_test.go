package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// validConfigYAML is a complete, valid configuration that the cases below
// modify one setting at a time.
const validConfigYAML = `schema_version: 2
project:
  discovery:
    mode: implementer-judgment
  authorities:
    workflow_owner:
      role: lead maintainer
    change_acceptor:
      role: maintainer
    product_intent_acceptor:
      role: Workflow Owner
`

func decodeOrFail(t *testing.T, content string) projectConfig {
	t.Helper()
	cfg, err := decodeConfig([]byte(content))
	if err != nil {
		t.Fatalf("decode: %v\n%s", err, content)
	}
	return cfg
}

func TestDecodeConfigIsStrict(t *testing.T) {
	cases := map[string]string{
		"unknown top-level key": "schema_version: 2\nextra: true\n",
		"unknown project key":   "schema_version: 2\nproject:\n  branch: main\n",
		"wrong type":            "schema_version: two\n",
		"two documents":         "schema_version: 2\n---\nschema_version: 2\n",
		"empty":                 "",
		// The suggestions backlog (E7) is decoded by its own unmarshaler,
		// which the decoder's strictness does not reach.
		"unknown E7 key": "schema_version: 2\nproject:\n  suggestions_backlog:\n    destination: discussions\n    repo: other\n",
		"unknown E7 category key": "schema_version: 2\nproject:\n  suggestions_backlog:\n    destination: discussions\n" +
			"    categories:\n      - {name: ideas, applies_when: x, emoji: bulb}\n",
		"E7 sequence":      "schema_version: 2\nproject:\n  suggestions_backlog: [\"#24\"]\n",
		"E7 category type": "schema_version: 2\nproject:\n  suggestions_backlog:\n    destination: discussions\n    categories: ideas\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeConfig([]byte(content)); err == nil {
				t.Errorf("expected %q to be rejected", content)
			}
		})
	}
}

func TestValidateAcceptsCompleteConfiguration(t *testing.T) {
	full := validConfigYAML + `  integration_branch: release/main-2
  pr_review_triggers:
    - name: security-sensitive
      applies_when: the change touches authentication
  automated_reviewer:
    name: codex
    request: automatic review when a pull request opens
  small_corrections:
    enabled: true
    without_issue: true
  release_conditions:
    - name: production
      applies_when: the change is deployed
      required_evidence: a post-deployment check
  suggestions_backlog: "#24"
  user_facing_inspection:
    additional_conditions:
      - the change alters printed output
  guidance:
    manuals:
      - name: go
        version: "0.1"
tooling:
  skill_targets:
    - harness: codex
      scope: user
      path:
        override: $CODEX_HOME/skills
        default: ~/.codex/skills
      confirmed_version: 0.137.0
      confirmed_on: "2026-11-12"
`
	full = strings.Replace(full, "      role: Workflow Owner\n",
		"      role: Workflow Owner\n    small_correction_classifier:\n      role: maintainer\n      members: [alice]\n", 1)
	if problems := validateConfig(decodeOrFail(t, full)); problems != nil {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if problems := validateConfig(decodeOrFail(t, validConfigYAML)); problems != nil {
		t.Fatalf("minimal configuration: unexpected problems: %v", problems)
	}
}

func TestValidateReportsEachInvalidValue(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"schema version 1", "schema_version: 1\n", "run \"garage init\" to upgrade"},
		{"unsupported version", "schema_version: 7\n", "schema_version must be 2"},
		{"no project", "schema_version: 2\n", "project.discovery (E5) is required"},
		{"E1 branch", validConfigYAML + "  integration_branch: \"a..b\"\n", "project.integration_branch (E1)"},
		{"E1 empty", validConfigYAML + "  integration_branch: \"\"\n", "project.integration_branch (E1)"},
		{"E2 duplicate", validConfigYAML + "  pr_review_triggers:\n    - {name: a, applies_when: x}\n    - {name: a, applies_when: y}\n", "duplicate name"},
		{"E2 empty", validConfigYAML + "  pr_review_triggers:\n    - {name: a, applies_when: \"\"}\n", "applies_when must not be empty"},
		{"E3 request", validConfigYAML + "  automated_reviewer:\n    name: codex\n    request: \"\"\n", "automated_reviewer.request (E3)"},
		{"E3 placeholder name", validConfigYAML + "  automated_reviewer:\n    name: none\n    request: review\n", "placeholder, not an actual name"},
		{"E3 bracketed name", validConfigYAML + "  automated_reviewer:\n    name: \"<name>\"\n    request: review\n", "placeholder, not an actual name"},
		{"E8 placeholder role", strings.Replace(validConfigYAML, "role: maintainer", "role: ROLE", 1), "change_acceptor (E8).role: \"ROLE\" looks like a placeholder"},
		{"E8 bracketed role", strings.Replace(validConfigYAML, "role: maintainer", "role: \"[maintainer]\"", 1), "looks like a placeholder"},
		{"E8 placeholder member", strings.Replace(validConfigYAML, "role: maintainer", "role: maintainer\n      members: [alice, TBD]", 1), "change_acceptor (E8).members[1]: \"TBD\" looks like a placeholder"},
		{"E4 enabled missing", validConfigYAML + "  small_corrections:\n    without_issue: true\n", "enabled (E4) is required"},
		{"E4 without issue", validConfigYAML + "  small_corrections:\n    enabled: false\n    without_issue: true\n", "applies only when small corrections are enabled"},
		{"E4 classifier missing", validConfigYAML + "  small_corrections:\n    enabled: true\n", "small_correction_classifier (E8) is required"},
		{"E5 mode", strings.Replace(validConfigYAML, "implementer-judgment", "sometimes", 1), "project.discovery.mode (E5)"},
		{"E5 triggers missing", strings.Replace(validConfigYAML, "implementer-judgment", "triggers", 1), "at least one trigger"},
		{"E5 triggers with judgment", strings.Replace(validConfigYAML, "    mode: implementer-judgment\n",
			"    mode: implementer-judgment\n    triggers:\n      - {name: a, applies_when: x}\n", 1), "apply only when mode is"},
		{"E6 evidence", validConfigYAML + "  release_conditions:\n    - {name: a, applies_when: x, required_evidence: \"\"}\n", "required_evidence must not be empty"},
		{"E7 reference", validConfigYAML + "  suggestions_backlog: issue-24\n", "project.suggestions_backlog (E7)"},
		{"E7 empty reference", validConfigYAML + "  suggestions_backlog: \"\"\n", "project.suggestions_backlog (E7)"},
		{"E7 destination", validConfigYAML + "  suggestions_backlog:\n    destination: issues\n    categories:\n      - {name: ideas, applies_when: x}\n",
			"project.suggestions_backlog.destination (E7) must be \"discussions\""},
		{"E7 empty mapping", validConfigYAML + "  suggestions_backlog: {}\n", "project.suggestions_backlog.destination (E7)"},
		{"E7 no categories", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n", "categories (E7) must list at least one"},
		{"E7 empty categories", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories: []\n", "categories (E7) must list at least one"},
		{"E7 empty slug", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n      - {name: \"\", applies_when: x}\n",
			"categories (E7)[0].name must not be empty"},
		{"E7 slug with space", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n      - {name: Show and tell, applies_when: x}\n",
			"categories (E7)[0].name must be the category's slug"},
		{"E7 slug with bar", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n      - {name: \"a|b\", applies_when: x}\n",
			"categories (E7)[0].name must be the category's slug"},
		{"E7 duplicate slug", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n      - {name: ideas, applies_when: x}\n      - {name: ideas, applies_when: y}\n",
			"duplicate name"},
		{"E7 missing applies_when", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n      - {name: ideas}\n",
			"categories (E7)[0].applies_when must not be empty"},
		{"E7 too many categories", validConfigYAML + "  suggestions_backlog:\n    destination: discussions\n    categories:\n" +
			strings.Repeat("      - {name: c, applies_when: x}\n", 26), "lists 26 categories; a repository has at most 25"},
		{"E8 workflow owner", strings.Replace(validConfigYAML, "    workflow_owner:\n      role: lead maintainer\n", "", 1), "workflow_owner (E8) is required"},
		{"E8 empty role", strings.Replace(validConfigYAML, "role: maintainer", "role: \"\"", 1), "change_acceptor (E8).role must not be empty"},
		{"E8 duplicate member", strings.Replace(validConfigYAML, "role: maintainer", "role: maintainer\n      members: [a, a]", 1), "listed more than once"},
		{"E8 classifier without E4", strings.Replace(validConfigYAML, "      role: Workflow Owner\n",
			"      role: Workflow Owner\n    small_correction_classifier:\n      role: maintainer\n", 1), "applies only when small corrections are enabled"},
		{"E9 duplicate", validConfigYAML + "  user_facing_inspection:\n    additional_conditions: [x, x]\n", "(E9)"},
		{"E10 duplicate manual", validConfigYAML + "  guidance:\n    manuals:\n      - {name: go, version: \"0.1\"}\n      - {name: go, version: \"0.2\"}\n", "listed more than once"},
		{"E10 version", validConfigYAML + "  guidance:\n    manuals:\n      - {name: go, version: \"zero one\"}\n", "single word"},
		{"tooling harness", validConfigYAML + "tooling:\n  skill_targets:\n    - {harness: vim, scope: user, path: {override: x, default: y}, confirmed_version: \"1\", confirmed_on: \"2026-11-12\"}\n", "harness must be one of"},
		{"tooling path", validConfigYAML + "tooling:\n  skill_targets:\n    - {harness: codex, scope: user, path: {override: /tmp, default: /tmp}, confirmed_version: \"1\", confirmed_on: \"2026-11-12\"}\n", "confirmed rule for codex"},
		{"tooling scope", validConfigYAML + "tooling:\n  skill_targets:\n    - {harness: codex, scope: project, path: {override: $CODEX_HOME/skills, default: ~/.codex/skills}, confirmed_version: \"1\", confirmed_on: \"2026-11-12\"}\n", "scope must be \"user\""},
		{"tooling date", validConfigYAML + "tooling:\n  skill_targets:\n    - {harness: codex, scope: user, path: {override: $CODEX_HOME/skills, default: ~/.codex/skills}, confirmed_version: \"1\", confirmed_on: \"12/11/2026\"}\n", "YYYY-MM-DD"},
		{"tooling duplicate", validConfigYAML + "tooling:\n  skill_targets:\n" +
			"    - {harness: codex, scope: user, path: {override: $CODEX_HOME/skills, default: ~/.codex/skills}, confirmed_version: \"1\", confirmed_on: \"2026-11-12\"}\n" +
			"    - {harness: codex, scope: user, path: {override: $CODEX_HOME/skills, default: ~/.codex/skills}, confirmed_version: \"2\", confirmed_on: \"2026-11-12\"}\n", "listed more than once"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems := validateConfig(decodeOrFail(t, c.content))
			if problems == nil {
				t.Fatalf("expected a problem containing %q", c.want)
			}
			if !strings.Contains(problems.Error(), c.want) {
				t.Errorf("problems do not mention %q:\n%v", c.want, problems)
			}
		})
	}
}

func TestValidateReportsAllProblemsTogether(t *testing.T) {
	problems := validateConfig(decodeOrFail(t, "schema_version: 2\nproject:\n  integration_branch: \"-x\"\n  suggestions_backlog: bad\n"))
	for _, want := range []string{"(E1)", "(E5) is required", "(E7)", "workflow_owner (E8)", "change_acceptor (E8)", "product_intent_acceptor (E8)"} {
		if !strings.Contains(problems.Error(), want) {
			t.Errorf("problems do not include %q:\n%v", want, problems)
		}
	}
}

func TestCheckBranchName(t *testing.T) {
	for _, ok := range []string{"main", "staging", "release/2026-11", "feat_x"} {
		if err := checkBranchName(ok); err != nil {
			t.Errorf("checkBranchName(%q) = %v, want valid", ok, err)
		}
	}
	for _, bad := range []string{"", "-main", "a..b", "a b", "a~b", "a:b", "x.lock", "a/", "/a", ".a", "@", "a@{b", "a//b"} {
		if err := checkBranchName(bad); err == nil {
			t.Errorf("checkBranchName(%q) accepted an invalid name", bad)
		}
	}
}

func TestConfigValidateReportsAValidConfiguration(t *testing.T) {
	dir := newProjectDir(t)
	writeFile(t, configPathIn(dir), validConfigYAML)

	stdout, stderr, err := runCLI(t, "dev", "config", "validate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		"is valid (schema version 2)",
		"E1   integration branch           staging (default)",
		"E5   discovery",
		"Workflow Owner               lead maintainer",
		"skill targets: none",
		"Not certified: that configured authorities are human",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want it empty", stderr)
	}
}

func TestConfigValidateFailsWithoutConfiguration(t *testing.T) {
	newProjectDir(t)

	stdout, stderr, err := runCLI(t, "dev", "config", "validate")
	if !errors.Is(err, errNoConfig) {
		t.Fatalf("error = %v, want errNoConfig", err)
	}
	if !strings.Contains(err.Error(), "garage init") {
		t.Errorf("error = %q, want it to point to garage init", err)
	}
	if stdout != "" || !strings.Contains(stderr, "Error:") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
}

func TestConfigValidateFailsOnInvalidConfiguration(t *testing.T) {
	dir := newProjectDir(t)
	writeFile(t, configPathIn(dir), "schema_version: 2\n")

	stdout, _, err := runCLI(t, "dev", "config", "validate")
	var problems configProblems
	if !errors.As(err, &problems) {
		t.Fatalf("error = %v, want configuration problems", err)
	}
	if len(problems) != 4 {
		t.Errorf("problems = %v, want the four missing required values", problems)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want it empty on failure", stdout)
	}
}

func TestConfigValidateFailsOnUnparsableConfiguration(t *testing.T) {
	dir := newProjectDir(t)
	writeFile(t, configPathIn(dir), "schema_version: 2\nunknown: 1\n")

	if _, _, err := runCLI(t, "dev", "config", "validate"); err == nil || !strings.Contains(err.Error(), "cannot parse") {
		t.Fatalf("error = %v, want a parse error", err)
	}
}

func TestConfigValidateRefusesSymlinkedConfiguration(t *testing.T) {
	dir := newProjectDir(t)
	external := filepath.Join(t.TempDir(), "external.yaml")
	writeFile(t, external, validConfigYAML)
	if err := os.Mkdir(filepath.Join(dir, garageDirName), 0o755); err != nil {
		t.Fatalf("create %s: %v", garageDirName, err)
	}
	symlinkOrSkip(t, external, configPathIn(dir))

	if _, _, err := runCLI(t, "dev", "config", "validate"); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error = %v, want the symbolic link to be refused", err)
	}
}

func TestConfigValidateIsReadOnly(t *testing.T) {
	dir := newProjectDir(t)
	writeFile(t, configPathIn(dir), "schema_version: 1\n")

	if _, _, err := runCLI(t, "dev", "config", "validate"); err == nil {
		t.Fatal("expected a schema version 1 file to be reported as needing an upgrade")
	}
	if got := readFile(t, configPathIn(dir)); got != "schema_version: 1\n" {
		t.Errorf("validate modified the configuration: %q", got)
	}
	if got := entryNames(t, filepath.Join(dir, garageDirName)); len(got) != 1 {
		t.Errorf("validate created files: %v", got)
	}
}

func TestConfigCommandRequiresASubcommand(t *testing.T) {
	newProjectDir(t)
	stdout, _, err := runCLI(t, "dev", "config")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "validate") {
		t.Errorf("config help does not list validate:\n%s", stdout)
	}
}

// TestValidateRefusesPlaceholderReviewerNames pins the reviewer-name rule to
// guided setup's: every answer guided setup refuses is also refused by
// validation, and every answer it accepts is accepted by both.
func TestValidateRefusesPlaceholderReviewerNames(t *testing.T) {
	problemsFor := func(name string) configProblems {
		content := validConfigYAML + "  automated_reviewer:\n    name: \"" + name + "\"\n    request: review\n"
		return validateConfig(decodeOrFail(t, content))
	}
	for answer := range placeholderAnswers {
		t.Run("refused/"+answer, func(t *testing.T) {
			if err := checkNotPlaceholder(answer); err == nil {
				t.Fatalf("guided setup accepts %q", answer)
			}
			problems := problemsFor(answer)
			if problems == nil {
				t.Fatalf("validation accepts %q", answer)
			}
			if !strings.Contains(problems.Error(), "placeholder") {
				t.Errorf("problems do not call %q a placeholder:\n%v", answer, problems)
			}
			if !strings.Contains(problems.Error(), "garage config unset automated-reviewer") {
				t.Errorf("problems do not say how to have no automated reviewer:\n%v", problems)
			}
		})
	}
	for _, answer := range []string{"codex", "nonesuch"} {
		t.Run("accepted/"+answer, func(t *testing.T) {
			if err := checkNotPlaceholder(answer); err != nil {
				t.Fatalf("guided setup refuses %q: %v", answer, err)
			}
			if problems := problemsFor(answer); problems != nil {
				t.Errorf("validation refuses %q:\n%v", answer, problems)
			}
		})
	}
}

// The release branch (E11) is optional. Omitted, nothing changes; set, it
// must be a valid branch name that differs from the integration branch, the
// configured one or, when E1 is omitted, its default.
func TestReleaseBranchValidation(t *testing.T) {
	for name, c := range map[string]struct {
		extra string
		want  string // "" means valid
	}{
		"omitted":                          {"", ""},
		"differs from the default E1":      {"  release_branch: main\n", ""},
		"differs from the configured E1":   {"  integration_branch: staging\n  release_branch: main\n", ""},
		"equals the default E1":            {"  release_branch: staging\n", "must differ from the integration branch, \"staging\""},
		"equals the configured E1":         {"  integration_branch: develop\n  release_branch: develop\n", "must differ from the integration branch, \"develop\""},
		"not a branch name":                {"  release_branch: \"a..b\"\n", "project.release_branch (E11): \"a..b\" is not a valid branch name"},
		"empty":                            {"  release_branch: \"\"\n", "project.release_branch (E11): must not be empty"},
		"E1 default shifts with E1 itself": {"  integration_branch: main\n  release_branch: staging\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			problems := validateConfig(decodeOrFail(t, validConfigYAML+c.extra))
			switch {
			case c.want == "" && problems != nil:
				t.Errorf("unexpected problems: %v", problems)
			case c.want != "" && (problems == nil || !strings.Contains(problems.Error(), c.want)):
				t.Errorf("problems = %v, want one containing %q", problems, c.want)
			}
		})
	}
}

func TestConfigValidateReportsTheReleaseBranch(t *testing.T) {
	dir := newProjectDir(t)
	writeFile(t, configPathIn(dir), validConfigYAML)
	stdout, _, err := runCLI(t, "dev", "config", "validate")
	if err != nil {
		t.Fatal(err)
	}
	if want := "E11  release branch               none (default); no hotfix path"; !strings.Contains(stdout, want) {
		t.Errorf("stdout does not contain %q:\n%s", want, stdout)
	}

	writeFile(t, configPathIn(dir), validConfigYAML+"  release_branch: main\n")
	stdout, _, err = runCLI(t, "dev", "config", "validate")
	if err != nil {
		t.Fatal(err)
	}
	if want := "E11  release branch               main (hotfix-designated issues only)"; !strings.Contains(stdout, want) {
		t.Errorf("stdout does not contain %q:\n%s", want, stdout)
	}
}

func TestSuggestionsBacklogForms(t *testing.T) {
	discussions := validConfigYAML + `  suggestions_backlog:
    destination: discussions
    categories:
      - name: engineering-suggestions
        applies_when: a non-blocking improvement noticed in review
      - name: q-a
        applies_when: a question about intended behavior
`
	cases := map[string]struct {
		content    string
		ref        string
		categories []string
		omitted    bool
	}{
		"issue":       {content: validConfigYAML + "  suggestions_backlog: \"#24\"\n", ref: "#24"},
		"none":        {content: validConfigYAML + "  suggestions_backlog: none\n", ref: "none"},
		"omitted":     {content: validConfigYAML, omitted: true},
		"null":        {content: validConfigYAML + "  suggestions_backlog:\n", omitted: true},
		"discussions": {content: discussions, categories: []string{"engineering-suggestions", "q-a"}},
		// An alias to a scalar decoded before the Discussions form existed.
		"alias": {content: validConfigYAML + "  pr_review_triggers:\n    - name: &ref \"#24\"\n      applies_when: x\n  suggestions_backlog: *ref\n", ref: "#24"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := decodeOrFail(t, c.content)
			if problems := validateConfig(cfg); problems != nil {
				t.Fatalf("unexpected problems: %v", problems)
			}
			b := cfg.Project.SuggestionsBacklog
			if c.omitted {
				if b != nil {
					t.Fatalf("SuggestionsBacklog = %+v, want omitted", b)
				}
				return
			}
			if b == nil {
				t.Fatal("SuggestionsBacklog is nil")
			}
			if b.Ref != c.ref {
				t.Errorf("Ref = %q, want %q", b.Ref, c.ref)
			}
			if c.categories == nil {
				if b.Discussions != nil {
					t.Errorf("Discussions = %+v, want nil", b.Discussions)
				}
				return
			}
			if b.Discussions == nil || b.Discussions.Destination != backlogDiscussions {
				t.Fatalf("Discussions = %+v, want the discussions destination", b.Discussions)
			}
			if got := namedConditionNames(b.Discussions.Categories); strings.Join(got, ",") != strings.Join(c.categories, ",") {
				t.Errorf("categories = %v, want %v", got, c.categories)
			}
		})
	}
}

// TestSuggestionsBacklogScalarEncodesUnchanged pins that a configuration
// written before the Discussions form encodes its suggestions backlog as the
// same plain scalar.
func TestSuggestionsBacklogScalarEncodesUnchanged(t *testing.T) {
	for _, ref := range []string{"#24", "none"} {
		out, err := yaml.Marshal(struct {
			B *suggestionsBacklog `yaml:"suggestions_backlog"`
		}{&suggestionsBacklog{Ref: ref}})
		if err != nil {
			t.Fatal(err)
		}
		want, _ := yaml.Marshal(struct {
			B *string `yaml:"suggestions_backlog"`
		}{&ref})
		if string(out) != string(want) {
			t.Errorf("encoded %q as %q, want %q", ref, out, want)
		}
	}
}

// TestSuggestionsBacklogDiscussionsIsRefusedByOlderSchema shows the
// older-binary limitation: a decoder that knows E7 only as a string refuses
// the Discussions form with an explicit error.
func TestSuggestionsBacklogDiscussionsIsRefusedByOlderSchema(t *testing.T) {
	var old struct {
		B *string `yaml:"suggestions_backlog"`
	}
	err := yaml.Unmarshal([]byte("suggestions_backlog:\n  destination: discussions\n  categories:\n    - {name: ideas, applies_when: x}\n"), &old)
	if err == nil || !strings.Contains(err.Error(), "cannot unmarshal !!map into string") {
		t.Fatalf("an older string-only decoder = %v, want an explicit refusal", err)
	}
}
