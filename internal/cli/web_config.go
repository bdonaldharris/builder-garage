package cli

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
)

// The local interface changes the configuration only as "garage config"
// does: each save is one configuration command, built by buildConfigChange,
// previewed by planConfigChange, and written by confirmConfigChange.

// webConfigSaveNote states what a save does and does not do.
const webConfigSaveNote = "Saving changes only " + garageDirName + "/" + configFileName +
	" on this computer. It does not commit, push, open a pull request, install skills, or run a workflow. " +
	"The project's normal review process governs when a change takes effect."

// webConfigBodyLimit bounds a change request's body.
const webConfigBodyLimit = 64 << 10

type webConfigView struct {
	Problem  string             `json:"problem,omitempty"`
	Editable bool               `json:"editable"`
	Note     string             `json:"note"`
	Settings []webConfigSetting `json:"settings"`
}

type webConfigSetting struct {
	Label      string            `json:"label"`
	Summary    string            `json:"summary,omitempty"`
	ReviewNote string            `json:"reviewNote,omitempty"`
	Options    []webConfigOption `json:"options"`
}

type webConfigOption struct {
	Name     string   `json:"name"`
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

// configView describes every setting with its current value, in the terms
// "garage config" uses.
func (s *webServer) configView() webConfigView {
	view := webConfigView{Note: webConfigSaveNote, Settings: []webConfigSetting{}}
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
	for _, setting := range configSettings {
		ws := webConfigSetting{Label: setting.label, Summary: summaries[setting.options[0].name], ReviewNote: webReviewNote(setting.path)}
		for _, o := range setting.options {
			wo := webConfigOption{
				Name: o.name, Kind: webOptionKinds[o.kind], Format: o.format, About: o.about,
				Default: o.def, Required: o.required, Values: o.get(&cfg),
				Choices: webOptionChoices(o), Verbs: webOptionVerbs(o), CompanionOf: setCompanions[o.name],
			}
			if wo.Values == nil {
				wo.Values = []string{}
			}
			if o.keys != nil {
				wo.Keys = o.keys(&cfg)
			}
			companions := owners[o.name]
			sort.Strings(companions)
			for _, name := range companions {
				c, _ := optionByName(name)
				wo.Companions = append(wo.Companions, webConfigCompanion{
					Name: c.name, Kind: webOptionKinds[c.kind], Format: c.format, About: c.about, Choices: webOptionChoices(c),
				})
			}
			ws.Options = append(ws.Options, wo)
		}
		view.Settings = append(view.Settings, ws)
	}
	return view
}

func (s *webServer) config(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeWebJSON(w, http.StatusOK, s.configView())
}

// webConfigChange is a change request: one configuration command, and for a
// save, the token of the preview that was confirmed.
type webConfigChange struct {
	configRequest
	Token string `json:"token,omitempty"`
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
	change, err := buildConfigChange(req.configRequest)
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
