package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
)

// The local interface changes the configuration only as "garage config"
// does: each save is a list of configuration commands, each built by
// buildConfigChange, previewed together by planConfigChange, and written by
// confirmConfigChange.

// webConfigSaveNote states what a save does and does not do.
const webConfigSaveNote = "Saving changes only " + garageDirName + "/" + configFileName +
	" on this computer. It does not commit, push, open a pull request, install skills, or run a workflow. " +
	"The project's normal review process governs when a change takes effect."

// webConfigBodyLimit bounds a change request's body.
const webConfigBodyLimit = 64 << 10

type webConfigView struct {
	Problem    string              `json:"problem,omitempty"`
	Editable   bool                `json:"editable"`
	Note       string              `json:"note"`
	Categories []webConfigCategory `json:"categories"`
	// Manuals and Harnesses are what this Garage can adopt and install for.
	Manuals   []webConfigChoice `json:"manuals"`
	Harnesses []webConfigChoice `json:"harnesses"`
	// Branches are suggestions for the branch settings; any valid name may
	// be entered.
	Branches []string `json:"branches"`
}

type webConfigCategory struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Heading     string             `json:"heading"`
	Description string             `json:"description"`
	Settings    []webConfigSetting `json:"settings"`
}

type webConfigChoice struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
}

type webConfigSetting struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Description string            `json:"description"`
	Summary     string            `json:"summary,omitempty"`
	ReviewNote  string            `json:"reviewNote,omitempty"`
	Configured  bool              `json:"configured"`
	Options     []webConfigOption `json:"options"`
}

type webConfigOption struct {
	Name string `json:"name"`
	// Order is the option's position in the registry. A consolidated change
	// applies its commands in this order, as the CLI's companion settings
	// expect.
	Order    int      `json:"order"`
	Kind     string   `json:"kind"`
	Format   string   `json:"format"`
	About    string   `json:"about"`
	Default  string   `json:"default"`
	Required bool     `json:"required"`
	Values   []string `json:"values"`
	// Keys are, for a list, the name remove takes for each value.
	Keys    []string `json:"keys,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Verbs   []string `json:"verbs"`
	// Companions are the settings set together with this one.
	Companions  []webConfigCompanion `json:"companions,omitempty"`
	CompanionOf string               `json:"companionOf,omitempty"`
}

type webConfigCompanion struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Format  string   `json:"format"`
	About   string   `json:"about"`
	Choices []string `json:"choices,omitempty"`
}

var webOptionKinds = map[optionKind]string{optionValue: "value", optionList: "list", optionRetired: "retired"}

// webOptionVerbs are the configuration commands that change an option.
func webOptionVerbs(o configOption) []string {
	switch o.kind {
	case optionList:
		return []string{verbAdd, verbRemove, verbUnset}
	case optionRetired:
		return []string{verbUnset}
	}
	if o.required {
		return []string{verbSet}
	}
	return []string{verbSet, verbUnset}
}

// webOptionChoices returns the fixed values an option's format lists, such
// as enabled|disabled, or nil when the format describes free input.
func webOptionChoices(o configOption) []string {
	if o.kind != optionValue || !strings.Contains(o.format, "|") || strings.ContainsAny(o.format, "#ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return nil
	}
	return strings.Split(o.format, "|")
}

// webReviewNote is shown with the settings whose effect on workflow
// authority depends most on the project's review of the change.
func webReviewNote(path []string) string {
	switch {
	case len(path) == 3 && path[1] == "authorities":
		return "Who holds this responsibility changes only once the project's normal review accepts the configuration change."
	case slices.Equal(path, []string{"project", "stacks"}):
		return "Stack changes are trusted only from the reviewed configuration on the integration branch."
	}
	return ""
}

// webCategories place every option of the registry in one category of the
// Configuration view, in display order. An entry is a setting's path, or
// path#option for one option of a setting shown on its own. A test checks
// that each option appears exactly once.
var webCategories = []struct {
	id, title, heading, description string
	settings                        []string
}{
	{"workflow", "Workflow", "Workflow settings", "Configure the engineering workflow for this project.", []string{
		"project.integration_branch", "project.release_branch", "project.discovery", "project.small_corrections"}},
	{"authorities", "Human authorities", "Human authorities", "Who holds each human responsibility in the workflow.", []string{
		"project.authorities.workflow_owner", "project.authorities.change_acceptor",
		"project.authorities.product_intent_acceptor", "project.authorities.small_correction_classifier"}},
	{"manuals", "Manuals", "Manuals", "Guidance manuals this project adopts. Each is delivered to agents as a skill.", []string{
		"project.guidance#manual"}},
	{"harnesses", "Harnesses", "Harnesses", "Agent tools whose skills Garage installs and verifies.", []string{
		"tooling.skill_targets"}},
	{"stacks", "Stacked PRs", "Stacked pull requests", "Stacked pull-request initiatives, their state, and who may write their registries.", []string{
		"project.stacks"}},
	{"advanced", "Advanced", "Advanced settings", "Additional reviews, release conditions, and other workflow options.", []string{
		"project.pr_review_triggers", "project.automated_reviewer", "project.release_conditions",
		"project.suggestions_backlog", "project.user_facing_inspection", "project.guidance#conditional-guidance"}},
}

// webSettingLabels rename a setting where the Configuration view uses the
// approved design's wording.
var webSettingLabels = map[string]string{
	"project.release_branch":                "Hotfix destination",
	"project.discovery":                     "Discovery policy",
	"project.guidance#manual":               "Adopted manuals",
	"project.guidance#conditional-guidance": "Conditional guidance (retired)",
	"tooling.skill_targets":                 "Agent tools",
}

// sentence makes a registry description a sentence.
func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// configView describes every setting with its current value, in the terms
// "garage config" uses, grouped as the Configuration view shows them.
func (s *webServer) configView(ctx context.Context) webConfigView {
	view := webConfigView{Note: webConfigSaveNote, Categories: []webConfigCategory{},
		Manuals: []webConfigChoice{}, Harnesses: []webConfigChoice{}, Branches: s.branchSuggestions(ctx)}
	if catalog, err := embeddedManualCatalog(); err == nil {
		for _, m := range catalog {
			view.Manuals = append(view.Manuals, webConfigChoice{Value: m.Name, Label: m.Name, Version: m.Version, Description: m.Description})
		}
	}
	for _, h := range supportedHarnesses {
		label := harnessNames[h]
		if label == "" {
			label = h
		}
		view.Harnesses = append(view.Harnesses, webConfigChoice{Value: h, Label: label, Description: supportedSkillTargets[h].Default})
	}
	cfg, decoded, err := readConfigForCommand(s.projectDir)
	if err != nil {
		view.Problem = err.Error()
	}
	if !decoded {
		return view
	}
	view.Editable = err == nil

	summaries := map[string]string{}
	for _, line := range describeConfiguration(cfg) {
		summaries[line.name] = line.value
	}
	owners := map[string][]string{}
	for companion, owner := range setCompanions {
		owners[owner] = append(owners[owner], companion)
	}
	order := map[string]int{}
	for i, o := range allOptions() {
		order[o.name] = i
	}
	for _, category := range webCategories {
		wc := webConfigCategory{ID: category.id, Title: category.title, Heading: category.heading, Description: category.description}
		for _, entry := range category.settings {
			path, only, _ := strings.Cut(entry, "#")
			setting := settingByPath(strings.Split(path, "."))
			label := webSettingLabels[entry]
			if label == "" {
				label = setting.label
			}
			ws := webConfigSetting{
				ID: entry, Label: label, Description: sentence(setting.options[0].about),
				Summary: summaries[setting.options[0].name], ReviewNote: webReviewNote(setting.path),
				Configured: setting.get(&cfg) != nil,
			}
			if only != "" {
				// The summary describes the whole setting, so it is kept
				// only with the setting's own first option.
				if only != setting.options[0].name {
					ws.Summary = ""
				}
				setting.options = slices.DeleteFunc(slices.Clone(setting.options), func(o configOption) bool { return o.name != only })
				ws.Description = sentence(setting.options[0].about)
				ws.Configured = len(setting.options[0].get(&cfg)) > 0
			}
			ws.Options = webSettingOptions(setting, &cfg, owners, order)
			wc.Settings = append(wc.Settings, ws)
		}
		view.Categories = append(view.Categories, wc)
	}
	return view
}

// webSettingOptions describes a setting's command-line options.
func webSettingOptions(setting configSetting, cfg *projectConfig, owners map[string][]string, order map[string]int) []webConfigOption {
	var options []webConfigOption
	for _, o := range setting.options {
		wo := webConfigOption{
			Name: o.name, Order: order[o.name], Kind: webOptionKinds[o.kind], Format: o.format, About: o.about,
			Default: o.def, Required: o.required, Values: o.get(cfg),
			Choices: webOptionChoices(o), Verbs: webOptionVerbs(o), CompanionOf: setCompanions[o.name],
		}
		if wo.Values == nil {
			wo.Values = []string{}
		}
		if o.keys != nil {
			wo.Keys = o.keys(cfg)
		}
		companions := slices.Clone(owners[o.name])
		sort.Strings(companions)
		for _, name := range companions {
			c, _ := optionByName(name)
			wo.Companions = append(wo.Companions, webConfigCompanion{
				Name: c.name, Kind: webOptionKinds[c.kind], Format: c.format, About: c.about, Choices: webOptionChoices(c),
			})
		}
		options = append(options, wo)
	}
	return options
}

// branchSuggestions lists the project's local and remote-tracking branch
// names, without remote prefixes, read from local Git only. Without Git or a
// repository there are none, and branch settings remain free text.
func (s *webServer) branchSuggestions(ctx context.Context) []string {
	branches := []string{}
	git := s.env.History.Git
	if git == nil {
		return branches
	}
	out, err := git(ctx, s.projectDir, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	if err != nil {
		return branches
	}
	seen := map[string]bool{}
	for _, ref := range strings.Split(string(out), "\n") {
		var name string
		if local, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			name = local
		} else if remote, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
			_, name, _ = strings.Cut(remote, "/")
		}
		if name == "" || name == "HEAD" || seen[name] || checkBranchName(name) != nil {
			continue
		}
		seen[name] = true
		branches = append(branches, name)
	}
	sort.Strings(branches)
	return branches
}

func (s *webServer) config(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeWebJSON(w, http.StatusOK, s.configView(r.Context()))
}

// webConfigChange is a consolidated change request: configuration commands
// applied in order, and for a save, the token of the preview that was
// confirmed.
type webConfigChange struct {
	Changes []configRequest `json:"changes"`
	Token   string          `json:"token,omitempty"`
}

type webConfigResult struct {
	Report  string `json:"report,omitempty"`
	Nothing bool   `json:"nothing,omitempty"`
	Token   string `json:"token,omitempty"`
	Error   string `json:"error,omitempty"`
	// Changed reports that the file changed and the change must be
	// previewed again.
	Changed bool `json:"changed,omitempty"`
}

func (s *webServer) configPreview(w http.ResponseWriter, r *http.Request) {
	req, change, ok := readWebConfigChange(w, r)
	if !ok {
		return
	}
	if req.Token != "" {
		writeWebJSON(w, http.StatusBadRequest, webConfigResult{Error: "a preview takes no token"})
		return
	}
	plan, err := planConfigChange(s.projectDir, change)
	if err != nil {
		writeWebConfigError(w, err)
		return
	}
	writeWebJSON(w, http.StatusOK, webConfigResult{Report: plan.report, Nothing: plan.nothing, Token: plan.token()})
}

func (s *webServer) configSave(w http.ResponseWriter, r *http.Request) {
	req, change, ok := readWebConfigChange(w, r)
	if !ok {
		return
	}
	if req.Token == "" {
		writeWebJSON(w, http.StatusBadRequest, webConfigResult{Error: "a save needs the token of the confirmed preview"})
		return
	}
	s.configWrite.Lock()
	defer s.configWrite.Unlock()
	plan, err := confirmConfigChange(s.projectDir, change, req.Token)
	if err != nil {
		writeWebConfigError(w, err)
		return
	}
	writeWebJSON(w, http.StatusOK, webConfigResult{Report: plan.report, Nothing: plan.nothing})
}

// readWebConfigChange reads one bounded JSON change request and builds its
// change, answering the request itself when it is refused.
func readWebConfigChange(w http.ResponseWriter, r *http.Request) (webConfigChange, configChange, bool) {
	var req webConfigChange
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return req, configChange{}, false
	}
	if mediaType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(mediaType) != "application/json" {
		writeWebJSON(w, http.StatusUnsupportedMediaType, webConfigResult{Error: "a change request must be JSON"})
		return req, configChange{}, false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, webConfigBodyLimit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err == nil && decoder.Decode(&struct{}{}) != io.EOF {
		err = errors.New("a change request must be one JSON object")
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeWebJSON(w, http.StatusRequestEntityTooLarge, webConfigResult{Error: "the change request is too large"})
		} else {
			writeWebJSON(w, http.StatusBadRequest, webConfigResult{Error: "invalid change request: " + err.Error()})
		}
		return req, configChange{}, false
	}
	change, err := buildConfigChanges(req.Changes)
	if err != nil {
		writeWebJSON(w, http.StatusUnprocessableEntity, webConfigResult{Error: err.Error()})
		return req, configChange{}, false
	}
	return req, change, true
}

func writeWebConfigError(w http.ResponseWriter, err error) {
	if errors.Is(err, errConfigEditChanged) || errors.Is(err, errConfigPreviewStale) {
		writeWebJSON(w, http.StatusConflict, webConfigResult{Error: err.Error(), Changed: true})
		return
	}
	writeWebJSON(w, http.StatusUnprocessableEntity, webConfigResult{Error: err.Error()})
}

func writeWebJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// requireOrigin refuses a request that does not name its origin. The guard
// accepts only this server's own origins; a change additionally may not omit
// the header, which every browser sends with a POST from a page.
func requireOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") == "" {
			http.Error(w, "a configuration change needs an Origin", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
