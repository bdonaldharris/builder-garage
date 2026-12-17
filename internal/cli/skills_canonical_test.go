package cli

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bdonaldharris/builder-garage/skills"
)

// canonicalRoles are the Technician roles of the canonical skills (#33
// decision 3, #57 decision 2, #65 decision, #149 decision 4, #142 decision 1,
// #218 decision D1 and follow-up item 1).
var canonicalRoles = map[string]string{
	"application-implementation-workflow": "implementer",
	"engineering-discovery-workflow":      "discovery",
	"implementation-knowledge-workflow":   "knowledge",
	"implementation-readiness-workflow":   "readiness",
	"independent-implementation-review":   "reviewer",
	"integration-pr-review":               "implementer",
	"issue-authoring-workflow":            "planner",
	"project-spec-workflow":               "planner",
	"prompt-authoring-workflow":           "planner",
}

// authoringSkills may author issues, each from its own evidence, and the
// planner from consolidated evidence or a decision (#57 decision 1). Each
// records this position in its authoring record.
var authoringSkills = map[string]string{
	"engineering-discovery-workflow":      "none",
	"application-implementation-workflow": "Agent #1",
	"independent-implementation-review":   "Agent #2",
	"issue-authoring-workflow":            "none",
}

const (
	authoringSectionStart = "# Issue authoring\n"
	authoringSectionEnd   = "## What this skill may author\n"
	authoringTemplate     = "templates/issue.md"
)

func TestCanonicalSkillsDeclareTheirTechnicianRoles(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	if got := skillNames(set); len(got) != len(canonicalRoles) {
		t.Fatalf("embedded skills = %v, want the %d canonical skills", got, len(canonicalRoles))
	}
	for _, s := range set {
		want, ok := canonicalRoles[s.Name]
		if !ok {
			t.Errorf("unexpected embedded skill %s", s.Name)
			continue
		}
		fm, err := parseSkillFrontmatter(findSkillFile(s.Files, skillEntryFile).Data)
		if err != nil {
			t.Errorf("%s: %v", s.Name, err)
			continue
		}
		if fm.Name != s.Name || fm.Metadata["garage-role"] != want {
			t.Errorf("%s: name %q, garage-role %q; want %q", s.Name, fm.Name, fm.Metadata["garage-role"], want)
		}
	}
}

// The "Issue authoring" section and the fallback template are byte-identical
// in every skill that may author, and absent from the others, because each
// installed skill must stand alone.
func TestAuthoringSkillsShareOneProcedureAndTemplate(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section, template string
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		position, authors := authoringSkills[s.Name]
		start := strings.Index(text, authoringSectionStart)
		if !authors {
			if start >= 0 || findSkillFile(s.Files, authoringTemplate) != nil {
				t.Errorf("%s may not author issues, but carries the authoring section or template", s.Name)
			}
			continue
		}
		end := strings.Index(text, authoringSectionEnd)
		if start < 0 || end < start {
			t.Errorf("%s: no %q section followed by %q", s.Name, strings.TrimSpace(authoringSectionStart), strings.TrimSpace(authoringSectionEnd))
			continue
		}
		got := text[start:end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the Issue authoring section differs from the other authoring skills'", s.Name)
		}
		tf := findSkillFile(s.Files, authoringTemplate)
		if tf == nil {
			t.Errorf("%s: no %s", s.Name, authoringTemplate)
		} else {
			switch {
			case template == "":
				template = string(tf.Data)
			case string(tf.Data) != template:
				t.Errorf("%s: %s differs from the other authoring skills'", s.Name, authoringTemplate)
			}
		}
		// Its own table names its role and position for the authoring record.
		table := text[end:]
		want := "`technician: " + canonicalRoles[s.Name] + "` and `position: " + position + "`"
		if !strings.Contains(table, want) {
			t.Errorf("%s: its \"What this skill may author\" section does not state %s", s.Name, want)
		}
	}
	if section == "" || template == "" {
		t.Fatal("no authoring skill was found")
	}
}

const (
	outputFenceOpen  = "```markdown\n"
	outputFenceClose = "\n```\n"
)

// Each output template is a copy of the structure its skill embeds under an
// output section, which stays authoritative so the installed skill stands
// alone: the readiness report (#103) and the project spec (#149). The
// template holds exactly the lines inside that section's first markdown
// fence, each ending in a newline, so it ends with one trailing newline.
func TestOutputTemplatesMatchTheirSkillsOutputStructure(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		skill, section, template string
	}{
		{"implementation-readiness-workflow", "# Readiness output\n", "templates/readiness-report.md"},
		{"project-spec-workflow", "# Spec output\n", "templates/project-spec.md"},
	} {
		t.Run(tc.skill, func(t *testing.T) {
			var skill *canonicalSkill
			for i := range set {
				if set[i].Name == tc.skill {
					skill = &set[i]
				}
			}
			if skill == nil {
				t.Fatalf("no embedded %s skill", tc.skill)
			}
			text := string(findSkillFile(skill.Files, skillEntryFile).Data)
			section := strings.Index(text, tc.section)
			if section < 0 {
				t.Fatalf("%s: no %q section", tc.skill, strings.TrimSpace(tc.section))
			}
			open := strings.Index(text[section:], outputFenceOpen)
			if open < 0 {
				t.Fatalf("%s: no %q fence under %q", tc.skill, strings.TrimSpace(outputFenceOpen), strings.TrimSpace(tc.section))
			}
			body := text[section+open+len(outputFenceOpen):]
			end := strings.Index(body, outputFenceClose)
			if end < 0 {
				t.Fatalf("%s: the fence under %q is not closed", tc.skill, strings.TrimSpace(tc.section))
			}
			want := body[:end+1]
			tf := findSkillFile(skill.Files, tc.template)
			if tf == nil {
				t.Fatalf("%s: no %s", tc.skill, tc.template)
			}
			if got := string(tf.Data); got != want {
				t.Errorf("%s: %s differs from the structure under %q; keep the two identical", tc.skill, tc.template, strings.TrimSpace(tc.section))
			}
		})
	}
}

func TestCanonicalSkillsDoNotNameAWorkflowOrchestrator(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range set {
		for _, f := range s.Files {
			if strings.Contains(string(f.Data), "workflow orchestrator") {
				t.Errorf("%s/%s still says \"workflow orchestrator\"; the reader is the Builder", s.Name, f.Path)
			}
		}
	}
}

// hotfixSkills apply the release branch (E11) to a hotfix-designated issue
// (#139). Each carries the same Hotfixes section, so the designation rule
// has one wording wherever it is checked.
var hotfixSkills = []string{
	"application-implementation-workflow",
	"independent-implementation-review",
	"integration-pr-review",
}

const (
	hotfixSectionStart = "# Hotfixes (E11)\n"
	hotfixSectionEnd   = "\n---\n"
)

func TestHotfixSkillsShareOneHotfixSection(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section string
	seen := 0
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		start := strings.Index(text, hotfixSectionStart)
		applies := false
		for _, name := range hotfixSkills {
			applies = applies || name == s.Name
		}
		if !applies {
			if start >= 0 || strings.Contains(text, "release_branch") {
				t.Errorf("%s does not apply the release branch, but carries the Hotfixes section or E11", s.Name)
			}
			continue
		}
		seen++
		if start < 0 {
			t.Errorf("%s: no %q section", s.Name, strings.TrimSpace(hotfixSectionStart))
			continue
		}
		end := strings.Index(text[start:], hotfixSectionEnd)
		if end < 0 {
			t.Errorf("%s: the Hotfixes section does not end with a rule", s.Name)
			continue
		}
		got := text[start : start+end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the Hotfixes section differs from the other hotfix skills'", s.Name)
		}
		for _, want := range []string{
			"| E11 release branch (`release_branch`) |",
			"[WORKFLOW OWNER — HOTFIX DESIGNATION]",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not contain %q", s.Name, want)
			}
		}
	}
	if seen != len(hotfixSkills) {
		t.Errorf("found %d of the %d hotfix skills", seen, len(hotfixSkills))
	}
}

// stackSkills apply stacked pull requests (E12, #224). Each carries the same
// section, so the stack rules have one wording wherever they are checked.
var stackSkills = []string{
	"application-implementation-workflow",
	"independent-implementation-review",
	"integration-pr-review",
}

const stackSectionStart = "# Stacked pull requests (E12)\n"

func TestStackSkillsShareOneStackSection(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section string
	seen := 0
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		start := strings.Index(text, stackSectionStart)
		if !slices.Contains(stackSkills, s.Name) {
			if start >= 0 {
				t.Errorf("%s does not apply stacks, but carries the stack section", s.Name)
			}
			continue
		}
		seen++
		if start < 0 {
			t.Errorf("%s: no %q section", s.Name, strings.TrimSpace(stackSectionStart))
			continue
		}
		end := strings.Index(text[start:], hotfixSectionEnd)
		if end < 0 {
			t.Errorf("%s: the stack section does not end with a rule", s.Name)
			continue
		}
		got := text[start : start+end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the stack section differs from the other stack skills'", s.Name)
		}
		for _, want := range []string{"| E12 stacked pull requests (`stacks`) |", "[WORKFLOW OWNER — STACK REGISTRY]",
			"[WORKFLOW OWNER — STACK COMPLETION]"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not contain %q", s.Name, want)
			}
		}
		for _, stale := range []string{"Scoped GitLab feature stack", "maintenance/stack-192", "the six"} {
			if strings.Contains(text, stale) {
				t.Errorf("%s still contains %q", s.Name, stale)
			}
		}
	}
	if seen != len(stackSkills) {
		t.Errorf("found %d of the %d stack skills", seen, len(stackSkills))
	}
}

// loopSkills govern the review–correction loop (#236, #205 D1–D10). Each
// carries the same correction-loop investigation section, so the cycle
// count, the fixed trigger, and the resumption rules have one wording.
var loopSkills = []string{
	"application-implementation-workflow",
	"independent-implementation-review",
	"integration-pr-review",
}

const loopSectionStart = "# Correction-loop investigation\n"

func TestLoopSkillsShareOneInvestigationSection(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section string
	seen := 0
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		start := strings.Index(text, loopSectionStart)
		if !slices.Contains(loopSkills, s.Name) {
			if start >= 0 {
				t.Errorf("%s does not govern the correction loop, but carries its investigation section", s.Name)
			}
			continue
		}
		seen++
		if start < 0 {
			t.Errorf("%s: no %q section", s.Name, strings.TrimSpace(loopSectionStart))
			continue
		}
		end := strings.Index(text[start:], hotfixSectionEnd)
		if end < 0 {
			t.Errorf("%s: the investigation section does not end with a rule", s.Name)
			continue
		}
		got := text[start : start+end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the investigation section differs from the other loop skills'", s.Name)
		}
		for _, want := range []string{
			"fixed at three completed correction cycles",
			"## Correction-loop investigation\n",
			"[Correction-loop investigation](#correction-loop-investigation)",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not contain %q", s.Name, want)
			}
		}
	}
	if seen != len(loopSkills) {
		t.Errorf("found %d of the %d loop skills", seen, len(loopSkills))
	}
}

// Skills are installed into consumers' skill directories, away from this
// repository. A relative link may therefore point only at another installed
// skill file; a link into this repository's documents would be broken (#224).
func TestEmbeddedSkillsLinkOnlyWithinTheSkillSet(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	for _, s := range set {
		for _, f := range s.Files {
			files[s.Name+"/"+f.Path] = true
		}
	}
	link := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, s := range set {
		for _, f := range s.Files {
			if !strings.HasSuffix(f.Path, ".md") {
				continue
			}
			for _, m := range link.FindAllStringSubmatch(string(f.Data), -1) {
				target, _, _ := strings.Cut(m[1], "#")
				if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				resolved := path.Clean(path.Join(s.Name, path.Dir(f.Path), target))
				if !files[resolved] {
					t.Errorf("%s/%s links to %q, which is not an installed skill file", s.Name, f.Path, m[1])
				}
			}
		}
	}
}

// groundingSkills carry the shared evidence-grounding procedure (#218
// decision D4, shared #217/#218 decision). Each carries the same section, so
// the evidence categories and grounding requirements have one wording
// wherever they are applied; a later documentation skill (#217) joins this
// set unchanged.
var groundingSkills = []string{
	"implementation-knowledge-workflow",
}

const groundingSectionStart = "# Evidence grounding\n"

func TestGroundingSkillsShareOneEvidenceGroundingSection(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section string
	seen := 0
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		start := strings.Index(text, groundingSectionStart)
		if !slices.Contains(groundingSkills, s.Name) {
			if start >= 0 {
				t.Errorf("%s does not apply evidence grounding, but carries the Evidence grounding section", s.Name)
			}
			continue
		}
		seen++
		if start < 0 {
			t.Errorf("%s: no %q section", s.Name, strings.TrimSpace(groundingSectionStart))
			continue
		}
		end := strings.Index(text[start:], hotfixSectionEnd)
		if end < 0 {
			t.Errorf("%s: the Evidence grounding section does not end with a rule", s.Name)
			continue
		}
		got := text[start : start+end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the Evidence grounding section differs from the other grounding skills'", s.Name)
		}
		for _, want := range []string{"| **Intended** |", "| **Implemented** |", "| **Verified** |",
			"| **Documented rationale** |", "| **Inference** |", "| **Unavailable** |",
			"An independent review verdict is an asserted review disposition."} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the Evidence grounding section does not contain %q", s.Name, want)
			}
		}
		// The section is shared, so it names no skill or role that carries it.
		for _, specific := range []string{"Implementation Knowledge", "implementation-knowledge", "knowledge Technician"} {
			if strings.Contains(got, specific) {
				t.Errorf("%s: the Evidence grounding section names %q; keep it free of any one skill", s.Name, specific)
			}
		}
	}
	if seen != len(groundingSkills) {
		t.Errorf("found %d of the %d grounding skills", seen, len(groundingSkills))
	}
}

// dispositionSkills record and read suggestion dispositions (#292, #289
// decision D2 and D3): the three skills that route non-blocking observations
// and the planner, which authors promoted suggestions. Each carries the same
// section, so the vocabulary and who decides have one wording.
var dispositionSkills = []string{
	"application-implementation-workflow",
	"independent-implementation-review",
	"integration-pr-review",
	"issue-authoring-workflow",
}

// discussionsSkills route non-blocking observations to a GitHub Discussions
// suggestions backlog (#292, #289 decision D5 and D7). Each carries the same
// section, so the routing steps and failure behavior have one wording.
var discussionsSkills = []string{
	"application-implementation-workflow",
	"independent-implementation-review",
	"integration-pr-review",
}

const (
	dispositionSectionStart = "# Suggestion dispositions (E7)\n"
	discussionsSectionStart = "# Suggestions in GitHub Discussions (E7)\n"
	discussionsRecipe       = "references/github-discussions.md"
)

// checkSharedSection reports a skill outside names that carries the section
// starting at start, a skill in names that lacks it, and any difference
// between the copies, and returns the shared text.
func checkSharedSection(t *testing.T, names []string, start, label string) string {
	t.Helper()
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var section string
	seen := 0
	for _, s := range set {
		text := string(findSkillFile(s.Files, skillEntryFile).Data)
		i := strings.Index(text, start)
		if !slices.Contains(names, s.Name) {
			if i >= 0 {
				t.Errorf("%s carries the %s section, but is not one of its skills", s.Name, label)
			}
			continue
		}
		seen++
		if i < 0 {
			t.Errorf("%s: no %q section", s.Name, strings.TrimSpace(start))
			continue
		}
		end := strings.Index(text[i:], hotfixSectionEnd)
		if end < 0 {
			t.Errorf("%s: the %s section does not end with a rule", s.Name, label)
			continue
		}
		got := text[i : i+end]
		switch {
		case section == "":
			section = got
		case got != section:
			t.Errorf("%s: the %s section differs from the other skills'", s.Name, label)
		}
	}
	if seen != len(names) {
		t.Errorf("found %d of the %d skills with the %s section", seen, len(names), label)
	}
	return section
}

func TestSuggestionSkillsShareOneDispositionsSection(t *testing.T) {
	section := checkSharedSection(t, dispositionSkills, dispositionSectionStart, "Suggestion dispositions")
	for _, want := range []string{
		"| Recorded |", "| Promoted |", "| Deferred |", "| Declined |", "| Resolved |", "| Superseded |",
		"decided by the Workflow Owner (E8), a human",
		"It never establishes or authorizes one.",
		"**In a GitHub Discussions backlog.** These rules apply only when the backlog is GitHub Discussions",
		"only by an explicit Workflow Owner decision",
		"](" + discussionsRecipe + "#discussion-lifecycle)",
		"reference each other",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the Suggestion dispositions section does not contain %q", want)
		}
	}
}

func TestDiscussionsSkillsShareOneRoutingSection(t *testing.T) {
	section := checkSharedSection(t, discussionsSkills, discussionsSectionStart, "Suggestions in GitHub Discussions")
	for _, want := range []string{
		"](" + discussionsRecipe + ")",
		"**Check availability, read-only.**",
		"Never use a category that is not configured.",
		"**Read it back.**",
		"Never create a category, change a repository setting",
		"keep the observation in the follow-up section of the record that raised it",
		"never route it to another destination, and never discard it",
		"a routing failure is never a material workflow blocker",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the Suggestions in GitHub Discussions section does not contain %q", want)
		}
	}
	// Each skill's backlog list sends a Discussions destination to the section.
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range set {
		if slices.Contains(discussionsSkills, s.Name) {
			text := string(findSkillFile(s.Files, skillEntryFile).Data)
			if !strings.Contains(text, "- when it names a GitHub Discussions destination, route them as [Suggestions in GitHub Discussions (E7)](#suggestions-in-github-discussions-e7) describes.\n") {
				t.Errorf("%s: its suggestions backlog list does not route a Discussions destination", s.Name)
			}
		}
	}
}

// The Discussions recipe is a file of every skill that links it, identical in
// each, because each installed skill must stand alone.
func TestDiscussionsRecipeIsIdenticalInEverySkillThatLinksIt(t *testing.T) {
	set, err := loadSkillSet(skills.FS())
	if err != nil {
		t.Fatal(err)
	}
	var recipe string
	seen := 0
	for _, s := range set {
		f := findSkillFile(s.Files, discussionsRecipe)
		links := strings.Contains(string(findSkillFile(s.Files, skillEntryFile).Data), "]("+discussionsRecipe+")")
		if !slices.Contains(dispositionSkills, s.Name) {
			if f != nil || links {
				t.Errorf("%s carries or links %s, but is not a suggestion skill", s.Name, discussionsRecipe)
			}
			continue
		}
		seen++
		if f == nil || !links {
			t.Errorf("%s: carries %s: %v; links it: %v; want both", s.Name, discussionsRecipe, f != nil, links)
			continue
		}
		switch {
		case recipe == "":
			recipe = string(f.Data)
		case string(f.Data) != recipe:
			t.Errorf("%s: %s differs from the other skills'", s.Name, discussionsRecipe)
		}
	}
	if seen != len(dispositionSkills) {
		t.Errorf("found %d of the %d suggestion skills", seen, len(dispositionSkills))
	}
	for _, op := range []string{"hasDiscussionsEnabled", "search(type: DISCUSSION", "gh search issues", "createDiscussion(",
		"addDiscussionComment(", "replyToId", "node(id: $id)", "#discussioncomment-", "addLabelsToLabelable(", "removeLabelsFromLabelable(", "closeDiscussion(", "reopenDiscussion(",
		"## Permissions", "## Discussion lifecycle", "Closed: `DUPLICATE`", "no disposition label"} {
		if !strings.Contains(recipe, op) {
			t.Errorf("%s does not cover %q", discussionsRecipe, op)
		}
	}
}
