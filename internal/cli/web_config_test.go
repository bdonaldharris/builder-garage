package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type webConfigFixture struct {
	t    *testing.T
	s    *webServer
	dir  string
	path string
}

// newWebConfigFixture serves a project holding content. It does not change
// the working directory, so a CLI fixture can be used alongside it.
func newWebConfigFixture(t *testing.T, content string) *webConfigFixture {
	t.Helper()
	return newWebConfigFixtureWith(t, content, webEnv{})
}

func newWebConfigFixtureWith(t *testing.T, content string, env webEnv) *webConfigFixture {
	t.Helper()
	dir := t.TempDir()
	path := configPathIn(dir)
	// The server starts only on a valid file; content may be invalid.
	writeFile(t, path, validConfigYAML)
	s, err := newWebServer(dir, 0, env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	writeFile(t, path, content)
	return &webConfigFixture{t: t, s: s, dir: dir, path: path}
}

type webRequestOptions struct {
	noCapability bool
	origin       *string
	contentType  string
	rawBody      []byte
}

func (f *webConfigFixture) request(method, endpoint string, body any, o webRequestOptions) *httptest.ResponseRecorder {
	f.t.Helper()
	var reader *bytes.Reader
	switch {
	case o.rawBody != nil:
		reader = bytes.NewReader(o.rawBody)
	case body != nil:
		data, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	default:
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, f.s.url()+endpoint, reader)
	req.Host = f.s.listener.Addr().String()
	if !o.noCapability {
		req.AddCookie(&http.Cookie{Name: "garage_web_capability", Value: f.s.capability})
	}
	origin := "http://" + f.s.listener.Addr().String()
	if o.origin != nil {
		origin = *o.origin
	}
	if method == http.MethodPost && origin != "" {
		req.Header.Set("Origin", origin)
	}
	contentType := "application/json"
	if o.contentType != "" {
		contentType = o.contentType
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", contentType)
	}
	rr := httptest.NewRecorder()
	f.s.handler().ServeHTTP(rr, req)
	return rr
}

func (f *webConfigFixture) post(endpoint string, body webConfigChange) (int, webConfigResult) {
	f.t.Helper()
	rr := f.request(http.MethodPost, endpoint, body, webRequestOptions{})
	var result webConfigResult
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		f.t.Fatalf("%s returned %d with a body that is not a result: %q", endpoint, rr.Code, rr.Body.String())
	}
	return rr.Code, result
}

func (f *webConfigFixture) preview(reqs ...configRequest) (int, webConfigResult) {
	f.t.Helper()
	return f.post("config/preview", webConfigChange{Changes: reqs})
}

// change previews reqs as one consolidated change, then saves it with the
// preview's token.
func (f *webConfigFixture) change(reqs ...configRequest) webConfigResult {
	f.t.Helper()
	code, preview := f.preview(reqs...)
	if code != http.StatusOK {
		f.t.Fatalf("preview %+v = %d: %s", reqs, code, preview.Error)
	}
	code, saved := f.post("config/save", webConfigChange{Changes: reqs, Token: preview.Token})
	if code != http.StatusOK {
		f.t.Fatalf("save %+v = %d: %s", reqs, code, saved.Error)
	}
	return saved
}

func (f *webConfigFixture) view() webConfigView {
	f.t.Helper()
	rr := f.request(http.MethodGet, "config", nil, webRequestOptions{})
	if rr.Code != http.StatusOK {
		f.t.Fatalf("config = %d: %s", rr.Code, rr.Body.String())
	}
	var view webConfigView
	if err := json.Unmarshal(rr.Body.Bytes(), &view); err != nil {
		f.t.Fatal(err)
	}
	return view
}

// options returns every option the view offers, by name, and each one's
// category.
func viewOptions(view webConfigView) (map[string]webConfigOption, map[string]string) {
	options, categories := map[string]webConfigOption{}, map[string]string{}
	for _, c := range view.Categories {
		for _, s := range c.Settings {
			for _, o := range s.Options {
				options[o.Name] = o
				categories[o.Name] = c.ID
			}
		}
	}
	return options, categories
}

func viewSetting(view webConfigView, id string) (webConfigSetting, bool) {
	for _, c := range view.Categories {
		for _, s := range c.Settings {
			if s.ID == id {
				return s, true
			}
		}
	}
	return webConfigSetting{}, false
}

// cliArgs is the "garage config" command for req.
func cliArgs(req configRequest) []string {
	args := append([]string{"config", req.Verb}, req.Settings...)
	if req.Verb != verbUnset {
		args = append(args, req.Value)
	}
	names := make([]string, 0, len(req.Companions))
	for name := range req.Companions {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		for _, v := range req.Companions[name] {
			args = append(args, "--"+name+"="+v)
		}
	}
	return append(args, "--yes")
}

func set(name, value string) configRequest {
	return configRequest{Verb: verbSet, Settings: []string{name}, Value: value}
}

func TestWebConfigViewPlacesEveryCLISettingInOneCategory(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	view := f.view()
	if !view.Editable || view.Problem != "" || !strings.Contains(view.Note, "does not commit, push") {
		t.Fatalf("view = editable %v, problem %q, note %q", view.Editable, view.Problem, view.Note)
	}
	var ids []string
	for _, c := range view.Categories {
		ids = append(ids, c.ID)
		if c.Title == "" || c.Heading == "" || c.Description == "" || len(c.Settings) == 0 {
			t.Errorf("category %+v is incomplete", c)
		}
	}
	if want := []string{"workflow", "authorities", "manuals", "harnesses", "stacks", "advanced"}; !slices.Equal(ids, want) {
		t.Errorf("categories = %v, want the approved design's %v", ids, want)
	}

	seen := map[string]int{}
	for _, c := range view.Categories {
		for _, s := range c.Settings {
			for _, o := range s.Options {
				seen[o.Name]++
			}
		}
	}
	options, categories := viewOptions(view)
	for i, o := range allOptions() {
		if seen[o.name] != 1 {
			t.Errorf("%s appears %d times in the categories, want once", o.name, seen[o.name])
			continue
		}
		got := options[o.name]
		var want []string
		switch {
		case o.kind == optionList:
			want = []string{"add", "remove", "unset"}
		case o.kind == optionRetired:
			want = []string{"unset"}
		case o.required:
			want = []string{"set"}
		default:
			want = []string{"set", "unset"}
		}
		if !slices.Equal(got.Verbs, want) {
			t.Errorf("%s offers %v, want the CLI's %v", o.name, got.Verbs, want)
		}
		if got.Order != i {
			t.Errorf("%s order = %d, want its registry position %d", o.name, got.Order, i)
		}
	}
	if len(seen) != len(allOptions()) {
		t.Errorf("the view offers %d options, the CLI %d", len(seen), len(allOptions()))
	}
	for name, want := range map[string]string{
		"integration-branch": "workflow", "release-branch": "workflow", "discovery": "workflow", "small-corrections": "workflow",
		"workflow-owner": "authorities", "small-correction-classifier": "authorities",
		"manual": "manuals", "skill-target": "harnesses", "stack": "stacks",
		"pr-review-trigger": "advanced", "automated-reviewer": "advanced", "conditional-guidance": "advanced",
	} {
		if categories[name] != want {
			t.Errorf("%s is in %q, want %q", name, categories[name], want)
		}
	}

	if o := options["integration-branch"]; !slices.Equal(o.Values, []string{"main"}) {
		t.Errorf("integration-branch values = %v", o.Values)
	}
	if s, _ := viewSetting(view, "project.integration_branch"); !s.Configured || s.Label != "Integration branch" || s.Description == "" {
		t.Errorf("integration branch setting = %+v", s)
	}
	if s, _ := viewSetting(view, "project.release_branch"); s.Configured || s.Label != "Hotfix destination" || s.Options[0].Default == "" {
		t.Errorf("an unset setting should be Default with its default shown: %+v", s)
	}
	if s, _ := viewSetting(view, "project.guidance#manual"); !s.Configured || len(s.Options) != 1 ||
		!slices.Equal(s.Options[0].Values, []string{"go@0.1"}) || !slices.Equal(s.Options[0].Keys, []string{"go"}) {
		t.Errorf("manuals setting = %+v", s)
	}
	if s, _ := viewSetting(view, "project.guidance#conditional-guidance"); s.Configured || len(s.Options) != 1 {
		t.Errorf("the absent retired setting = %+v", s)
	}
	for _, id := range []string{"project.authorities.workflow_owner", "project.stacks"} {
		if s, _ := viewSetting(view, id); s.ReviewNote == "" {
			t.Errorf("%s has no review note", id)
		}
	}
	catalog, _ := embeddedManualCatalog()
	if len(view.Manuals) != len(catalog) || len(view.Harnesses) != len(supportedHarnesses) {
		t.Errorf("choices: %d manuals (catalog %d), %d harnesses", len(view.Manuals), len(catalog), len(view.Harnesses))
	}
}

func TestWebConfigBranchSuggestionsComeFromLocalGit(t *testing.T) {
	var gotArgs []string
	git := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("refs/heads/staging\nrefs/heads/issue-1\nrefs/remotes/origin/HEAD\nrefs/remotes/origin/main\nrefs/remotes/origin/staging\nrefs/remotes/upstream/release/v1\n"), nil
	}
	f := newWebConfigFixtureWith(t, validConfigYAML, webEnv{History: historyEnv{Git: git}})
	if got, want := f.view().Branches, []string{"issue-1", "main", "release/v1", "staging"}; !slices.Equal(got, want) {
		t.Errorf("branches = %v, want %v", got, want)
	}
	if len(gotArgs) == 0 || gotArgs[0] != "for-each-ref" {
		t.Errorf("git was run with %v, want a local for-each-ref", gotArgs)
	}

	failing := func(context.Context, string, ...string) ([]byte, error) {
		return nil, errors.New("not a git repository")
	}
	for name, env := range map[string]webEnv{"no git": {}, "git fails": {History: historyEnv{Git: failing}}} {
		f := newWebConfigFixtureWith(t, validConfigYAML, env)
		if got := f.view(); got.Branches == nil || len(got.Branches) != 0 || !got.Editable {
			t.Errorf("%s: branches = %v, editable %v; want none, still editable", name, got.Branches, got.Editable)
		}
	}
}

func TestWebConfigPreviewWritesNothingAndSaveWritesTheChange(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	req := set("integration-branch", "develop")
	code, preview := f.preview(req)
	if code != http.StatusOK || !strings.Contains(preview.Report, "integration-branch: main -> develop") || preview.Token == "" {
		t.Fatalf("preview = %d %+v", code, preview)
	}
	if readFile(t, f.path) != commentedConfigYAML {
		t.Fatal("a preview wrote the file")
	}
	if _, again := f.preview(req); again.Token != preview.Token {
		t.Error("the token changed although the file did not")
	}
	code, saved := f.post("config/save", webConfigChange{Changes: []configRequest{req}, Token: preview.Token})
	if code != http.StatusOK || saved.Report != preview.Report {
		t.Fatalf("save = %d %+v", code, saved)
	}
	want := strings.Replace(commentedConfigYAML, "integration_branch: main #", "integration_branch: develop #", 1)
	if got := readFile(t, f.path); got != want {
		t.Errorf("file after save:\n%s\nwant:\n%s", got, want)
	}
	if s, _ := viewSetting(f.view(), "project.integration_branch"); s.Options[0].Values[0] != "develop" {
		t.Errorf("the view does not show the saved value: %+v", s)
	}

	code, nothing := f.preview(req)
	if code != http.StatusOK || !nothing.Nothing {
		t.Errorf("an unchanged value = %d %+v, want nothing to change", code, nothing)
	}
	assertNoDirectoryLeftovers(t, f.dir)
}

func TestWebConfigConsolidatesChangesAcrossCategories(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	batch := []configRequest{
		set("integration-branch", "develop"),
		set("small-corrections", "enabled"),
		set("small-corrections-without-issue", "true"),
		set("small-correction-classifier", "maintainer:alice"),
		{Verb: verbAdd, Settings: []string{"skill-target"}, Value: "codex"},
		{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"},
	}
	code, preview := f.preview(batch...)
	if code != http.StatusOK {
		t.Fatalf("preview = %d: %s", code, preview.Error)
	}
	for _, want := range []string{"integration-branch: main -> develop", "small-corrections: disabled (default) -> enabled",
		"small-correction-classifier: none (default) -> maintainer:alice", "skill-target: add codex", "manual: remove go@0.1",
		"# Comment on the go manual."} {
		if !strings.Contains(preview.Report, want) {
			t.Errorf("the consolidated preview lacks %q:\n%s", want, preview.Report)
		}
	}
	f.change(batch...)
	cfg := assertValidFile(t, f.path)
	if *cfg.Project.IntegrationBranch != "develop" || !*cfg.Project.SmallCorrections.Enabled ||
		formatAuthority(*cfg.Project.Authorities.SmallCorrectionClassifier) != "maintainer:alice" ||
		len(*cfg.Tooling.SkillTargets) != 1 || cfg.Project.Guidance != nil {
		t.Errorf("the consolidated change was not written as previewed: %+v", cfg.Project)
	}

	// The same batch, one edit at a time, is refused at the first step: the
	// CLI validates each command, a consolidated change only its result.
	g := newWebConfigFixture(t, commentedConfigYAML)
	if code, result := g.preview(batch[1]); code != http.StatusUnprocessableEntity ||
		!strings.Contains(result.Error, "small-correction-classifier is required when small-corrections is enabled") {
		t.Errorf("enabling small corrections alone = %d %q", code, result.Error)
	}
}

func TestWebConfigWritesWhatTheCLIWrites(t *testing.T) {
	steps := [][]configRequest{
		{set("integration-branch", "develop")},
		{{Verb: verbAdd, Settings: []string{"pr-review-trigger"}, Value: "schema|a schema change"}},
		{{Verb: verbSet, Settings: []string{"small-corrections"}, Value: "enabled", Companions: map[string][]string{
			"small-correction-classifier": {"maintainer:alice"}, "small-corrections-without-issue": {"true"}}}},
		{{Verb: verbSet, Settings: []string{"discovery"}, Value: "triggers", Companions: map[string][]string{
			"discovery-trigger": {"schema|a schema change", "auth|an authorization change"}}}},
		{{Verb: verbSet, Settings: []string{"automated-reviewer"}, Value: "codex", Companions: map[string][]string{
			"automated-reviewer-request": {"comment @codex review"}}}},
		{set("workflow-owner", "lead maintainer:alice,bob")},
		// A consolidated change whose steps are each valid writes what the
		// same commands write in sequence.
		{
			{Verb: verbAdd, Settings: []string{"stack"}, Value: "240:active:octocat"},
			{Verb: verbAdd, Settings: []string{"skill-target"}, Value: "codex"},
			{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"},
			set("release-branch", "main"),
		},
		{set("discovery", "implementer-judgment")},
		{{Verb: verbUnset, Settings: []string{"small-corrections", "small-correction-classifier", "small-corrections-without-issue"}}},
		{{Verb: verbSet, Settings: []string{"suggestions-backlog"}, Value: "discussions", Companions: map[string][]string{
			"suggestions-category": {"engineering-suggestions|a non-blocking improvement", "q-a|a question about intended behavior"}}}},
		{{Verb: verbAdd, Settings: []string{"suggestions-category"}, Value: "design-ideas|a design idea"}},
		{{Verb: verbRemove, Settings: []string{"suggestions-category"}, Value: "q-a"}},
		{set("suggestions-backlog", "#24")},
	}
	_, cliPath := writeConfig(t, commentedConfigYAML)
	f := newWebConfigFixture(t, commentedConfigYAML)
	for _, batch := range steps {
		for _, req := range batch {
			if _, _, err := runCLI(t, "dev", cliArgs(req)...); err != nil {
				t.Fatalf("CLI %v: %v", cliArgs(req), err)
			}
		}
		f.change(batch...)
		if web, cli := readFile(t, f.path), readFile(t, cliPath); web != cli {
			t.Fatalf("after %+v the web wrote:\n%s\nthe CLI wrote:\n%s", batch, web, cli)
		}
	}
	assertValidFile(t, f.path)
}

func TestWebConfigRefusesWhatTheCLIRefuses(t *testing.T) {
	invalid := validConfigYAML + "  small_corrections:\n    enabled: true\n"
	cases := []struct {
		name   string
		config string
		req    configRequest
	}{
		{"unknown setting", validConfigYAML, set("integration_branch", "x")},
		{"wrong verb", validConfigYAML, configRequest{Verb: verbAdd, Settings: []string{"integration-branch"}, Value: "x"}},
		{"set a list", validConfigYAML, set("manual", "go")},
		{"retired setting set", validConfigYAML, set("conditional-guidance", "x")},
		{"unset a required setting", validConfigYAML, configRequest{Verb: verbUnset, Settings: []string{"discovery"}}},
		{"companion of another setting", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "main",
			Companions: map[string][]string{"discovery-trigger": {"a|b"}}}},
		{"incomplete dependent change", validConfigYAML, set("small-corrections", "enabled")},
		{"invalid value", validConfigYAML, set("suggestions-backlog", "24")},
		{"discussions without a category", validConfigYAML, set("suggestions-backlog", "discussions")},
		{"a category without discussions", validConfigYAML, configRequest{Verb: verbAdd, Settings: []string{"suggestions-category"}, Value: "ideas|an idea"}},
		{"bad list item", validConfigYAML, configRequest{Verb: verbAdd, Settings: []string{"stack"}, Value: "nonsense"}},
		{"remove a missing item", validConfigYAML, configRequest{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"}},
		{"invalid file", invalid, set("integration-branch", "main")},
		{"retired with another setting", retiredConfigYAML, configRequest{Verb: verbUnset, Settings: []string{"conditional-guidance", "integration-branch"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			writeConfig(t, c.config)
			_, _, cliErr := runCLI(t, "dev", cliArgs(c.req)...)
			if cliErr == nil {
				t.Fatalf("the CLI accepted %v", cliArgs(c.req))
			}
			f := newWebConfigFixture(t, c.config)
			for name, batch := range map[string][]configRequest{
				"alone": {c.req},
				// A refused edit refuses the whole consolidated change.
				"in a consolidated change": {set("release-branch", "release"), c.req},
			} {
				code, result := f.preview(batch...)
				if code != http.StatusUnprocessableEntity || result.Changed {
					t.Errorf("%s: preview = %d %+v, want a refusal", name, code, result)
				}
				if name == "alone" && result.Error != cliErr.Error() {
					t.Errorf("web refusal:\n%s\nCLI refusal:\n%s", result.Error, cliErr.Error())
				}
				code, _ = f.post("config/save", webConfigChange{Changes: batch, Token: strings.Repeat("0", 64)})
				if code == http.StatusOK {
					t.Errorf("%s: a save of a refused change succeeded", name)
				}
			}
			if readFile(t, f.path) != c.config {
				t.Error("a refused change was written")
			}
		})
	}

	t.Run("a per-edit refusal keeps the CLI's wording inside a consolidated change", func(t *testing.T) {
		f := newWebConfigFixture(t, validConfigYAML)
		_, single := f.preview(configRequest{Verb: verbUnset, Settings: []string{"discovery"}})
		_, batch := f.preview(set("integration-branch", "develop"), configRequest{Verb: verbUnset, Settings: []string{"discovery"}})
		if single.Error == "" || batch.Error != single.Error {
			t.Errorf("batch refusal %q, single refusal %q", batch.Error, single.Error)
		}
	})
}

func TestWebConfigSaveRefusesAChangeMadeAfterThePreview(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	batch := []configRequest{set("integration-branch", "develop"), {Verb: verbAdd, Settings: []string{"skill-target"}, Value: "codex"}}
	_, preview := f.preview(batch...)

	concurrent := strings.Replace(commentedConfigYAML, "main #", "trunk #", 1)
	writeFile(t, f.path, concurrent)

	code, result := f.post("config/save", webConfigChange{Changes: batch, Token: preview.Token})
	if code != http.StatusConflict || !result.Changed || !strings.Contains(result.Error, "preview the change again") {
		t.Fatalf("save after a concurrent change = %d %+v, want a conflict", code, result)
	}
	if got := readFile(t, f.path); got != concurrent {
		t.Errorf("the concurrent change was not preserved:\n%s", got)
	}

	// Previewed again, the change applies to the current content.
	f.change(batch...)
	if got := readFile(t, f.path); !strings.Contains(got, "integration_branch: develop #") || !strings.Contains(got, "harness: codex") {
		t.Errorf("the re-previewed change was not written:\n%s", got)
	}
	assertNoDirectoryLeftovers(t, f.dir)
}

func TestWebConfigRequestBoundaries(t *testing.T) {
	f := newWebConfigFixture(t, validConfigYAML)
	one := webConfigChange{Changes: []configRequest{set("integration-branch", "develop")}}
	withToken := webConfigChange{Changes: one.Changes, Token: "x"}
	tooMany := webConfigChange{}
	for i := 0; i <= maxConfigBatch; i++ {
		tooMany.Changes = append(tooMany.Changes, set("integration-branch", "develop"))
	}
	empty, foreign, embedded := "", "http://localhost", "http://127.0.0.1"
	cases := []struct {
		name     string
		method   string
		endpoint string
		body     any
		opts     webRequestOptions
		want     int
	}{
		{"view without capability", http.MethodGet, "config", nil, webRequestOptions{noCapability: true}, http.StatusUnauthorized},
		{"preview without capability", http.MethodPost, "config/preview", one, webRequestOptions{noCapability: true}, http.StatusUnauthorized},
		{"save without capability", http.MethodPost, "config/save", withToken, webRequestOptions{noCapability: true}, http.StatusUnauthorized},
		{"preview without Origin", http.MethodPost, "config/preview", one, webRequestOptions{origin: &empty}, http.StatusForbidden},
		{"save without Origin", http.MethodPost, "config/save", withToken, webRequestOptions{origin: &empty}, http.StatusForbidden},
		{"foreign Origin", http.MethodPost, "config/preview", one, webRequestOptions{origin: &foreign}, http.StatusForbidden},
		{"embedded loopback Origin", http.MethodPost, "config/preview", one, webRequestOptions{origin: &embedded}, http.StatusOK},
		{"form body", http.MethodPost, "config/preview", one, webRequestOptions{contentType: "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"oversized body", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"changes":[{"verb":"set","value":"` + strings.Repeat("x", webConfigBodyLimit) + `"}]}`)}, http.StatusRequestEntityTooLarge},
		{"unknown field", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"changes":[],"path":"/etc"}`)}, http.StatusBadRequest},
		{"unknown command field", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"changes":[{"verb":"set","path":"/etc"}]}`)}, http.StatusBadRequest},
		{"two objects", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"changes":[]}{}`)}, http.StatusBadRequest},
		{"no changes", http.MethodPost, "config/preview", webConfigChange{}, webRequestOptions{}, http.StatusUnprocessableEntity},
		{"too many changes", http.MethodPost, "config/preview", tooMany, webRequestOptions{}, http.StatusUnprocessableEntity},
		{"save without token", http.MethodPost, "config/save", one, webRequestOptions{}, http.StatusBadRequest},
		{"preview with token", http.MethodPost, "config/preview", withToken, webRequestOptions{}, http.StatusBadRequest},
		{"view by POST", http.MethodPost, "config", one, webRequestOptions{}, http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rr := f.request(c.method, c.endpoint, c.body, c.opts)
			if rr.Code != c.want {
				t.Errorf("status = %d, want %d: %s", rr.Code, c.want, rr.Body.String())
			}
		})
	}
	if readFile(t, f.path) != validConfigYAML {
		t.Error("a refused request wrote the file")
	}
}

func TestWebConfigInvalidConfiguration(t *testing.T) {
	t.Run("only the retired setting may be removed, on its own", func(t *testing.T) {
		f := newWebConfigFixture(t, retiredConfigYAML)
		view := f.view()
		if view.Editable || !strings.Contains(view.Problem, "garage config unset conditional-guidance") {
			t.Fatalf("view = editable %v, problem %q", view.Editable, view.Problem)
		}
		if s, ok := viewSetting(view, "project.guidance#conditional-guidance"); !ok || !s.Configured || len(s.Options[0].Values) == 0 {
			t.Fatalf("the retired setting is not shown: %+v", s)
		}
		if code, _ := f.preview(set("integration-branch", "main")); code != http.StatusUnprocessableEntity {
			t.Errorf("a change to an invalid file = %d", code)
		}
		if code, _ := f.preview(configRequest{Verb: verbUnset, Settings: []string{"conditional-guidance"}}, set("integration-branch", "main")); code != http.StatusUnprocessableEntity {
			t.Errorf("the retired removal with another change = %d, want a refusal", code)
		}
		f.change(configRequest{Verb: verbUnset, Settings: []string{"conditional-guidance"}})
		assertValidFile(t, f.path)
		if view := f.view(); !view.Editable || view.Problem != "" {
			t.Errorf("after the removal: editable %v, problem %q", view.Editable, view.Problem)
		}
	})

	t.Run("an unreadable file shows its diagnostic and activity still works", func(t *testing.T) {
		project := webProject(t)
		cacheDir := t.TempDir()
		git := func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "rev-parse" {
				return []byte(project + "\n" + filepath.Join(project, ".git") + "\n"), nil
			}
			return []byte("https://github.com/example/activity.git\n"), nil
		}
		repo, err := identifyRepository(context.Background(), project, git)
		if err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(historyEvent{Version: historySchemaVersion, Time: "2026-11-20T10:00:00Z", Repo: repo.Key, Kind: "issue", Number: 12, Type: "discovery", Outcome: "complete"})
		if err != nil {
			t.Fatal(err)
		}
		writeHistoryFile(t, filepath.Join(cacheDir, historyAppDir, historySubDir), repo.Key, string(line))
		s, err := newWebServer(project, 0, webEnv{History: historyEnv{WorkDir: project, CacheDir: func() (string, error) { return cacheDir, nil }, Git: git}})
		if err != nil {
			t.Fatal(err)
		}
		defer s.listener.Close()
		f := &webConfigFixture{t: t, s: s, dir: project, path: configPathIn(project)}
		if err := os.WriteFile(f.path, []byte(validConfigYAML+"future_option: true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		view := f.view()
		if view.Editable || len(view.Categories) != 0 || !strings.Contains(view.Problem, "future_option") {
			t.Errorf("view = editable %v, %d categories, problem %q", view.Editable, len(view.Categories), view.Problem)
		}
		if rr := f.request(http.MethodGet, "activity", nil, webRequestOptions{}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"number":12`) {
			t.Errorf("activity with an unreadable configuration = %d: %s", rr.Code, rr.Body.String())
		}
	})
}

func TestWebConfigurationViewAndNavigation(t *testing.T) {
	f := newWebConfigFixture(t, validConfigYAML)
	f.s.env.Verify.GarageVersion = "v9.9.9-test"
	page := func(endpoint string, o webRequestOptions) string {
		t.Helper()
		rr := f.request(http.MethodGet, endpoint, nil, o)
		if rr.Code != http.StatusOK {
			t.Fatalf("%q = %d", endpoint, rr.Code)
		}
		return rr.Body.String()
	}

	if body := page("configuration", webRequestOptions{noCapability: true}); !strings.Contains(body, "Garage local access") || strings.Contains(body, "config-layout") {
		t.Error("the Configuration view without the capability is not the access bootstrap")
	}

	overview := page("", webRequestOptions{})
	configuration := page("configuration", webRequestOptions{})
	for name, body := range map[string]string{"overview": overview, "configuration": configuration} {
		lower := strings.ToLower(body)
		if strings.Contains(lower, "read only") || strings.Contains(lower, "read-only") {
			t.Errorf("the %s page describes itself as read-only", name)
		}
		for _, want := range []string{`<nav class="views"`, `href="./"`, `href="configuration"`, "Garage v9.9.9-test · Local"} {
			if !strings.Contains(body, want) {
				t.Errorf("the %s page lacks %q", name, want)
			}
		}
		if strings.Contains(body, `id="config-dialog"`) {
			t.Errorf("the %s page still has the settings modal", name)
		}
	}
	for _, want := range []string{`href="./" aria-current="page"`, `id="activity-list"`, `<a class="details-button" href="configuration">`} {
		if !strings.Contains(overview, want) {
			t.Errorf("overview lacks %q", want)
		}
	}
	if strings.Contains(overview, `class="config-layout"`) {
		t.Error("overview contains the Configuration view")
	}
	for _, want := range []string{`href="configuration" aria-current="page"`, "Configuration editing", `class="config-layout"`,
		`id="config-categories"`, `id="config-rows"`, `id="config-status"`, "Discard changes", "Review changes",
		`<code>.garage/config.yaml</code>`, "Local changes only.", `id="review-dialog"`} {
		if !strings.Contains(configuration, want) {
			t.Errorf("the Configuration view lacks %q", want)
		}
	}
	if strings.Contains(configuration, `id="activity-list"`) {
		t.Error("the Configuration view contains the Overview dashboard")
	}
	if rr := f.request(http.MethodGet, "configuration/x", nil, webRequestOptions{}); rr.Code != http.StatusNotFound {
		t.Errorf("an unknown view = %d, want 404", rr.Code)
	}
}

// TestWebConfigChoosesDiscussionsAsTheEditorDoes sends the commands the
// dashboard's suggestions control sends when Discussions is chosen: the
// destination, then each category, as one consolidated change. It writes what
// the CLI writes when the categories are set together with the destination.
func TestWebConfigChoosesDiscussionsAsTheEditorDoes(t *testing.T) {
	_, cliPath := writeConfig(t, commentedConfigYAML)
	if _, _, err := runCLI(t, "dev", "config", "set", "suggestions-backlog", "discussions",
		"--suggestions-category", "engineering-suggestions|a non-blocking improvement",
		"--suggestions-category", "q-a|a question about intended behavior", "--yes"); err != nil {
		t.Fatalf("CLI: %v", err)
	}
	f := newWebConfigFixture(t, commentedConfigYAML)
	f.change(
		set("suggestions-backlog", "discussions"),
		configRequest{Verb: verbAdd, Settings: []string{"suggestions-category"}, Value: "engineering-suggestions|a non-blocking improvement"},
		configRequest{Verb: verbAdd, Settings: []string{"suggestions-category"}, Value: "q-a|a question about intended behavior"},
	)
	if web, cli := readFile(t, f.path), readFile(t, cliPath); web != cli {
		t.Fatalf("the web wrote:\n%s\nthe CLI wrote:\n%s", web, cli)
	}
	assertValidFile(t, f.path)

	options, _ := viewOptions(f.view())
	if got := options["suggestions-backlog"].Values; !slices.Equal(got, []string{"discussions"}) {
		t.Errorf("suggestions-backlog values = %v", got)
	}
	if got := options["suggestions-category"].Values; len(got) != 2 {
		t.Errorf("suggestions-category values = %v", got)
	}
}
