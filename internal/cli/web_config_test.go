package cli

import (
	"bytes"
	"context"
	"encoding/json"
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
	dir := t.TempDir()
	path := configPathIn(dir)
	// The server starts only on a valid file; content may be invalid.
	writeFile(t, path, validConfigYAML)
	s, err := newWebServer(dir, 0, webEnv{})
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

func (f *webConfigFixture) post(endpoint string, body any) (int, webConfigResult) {
	f.t.Helper()
	rr := f.request(http.MethodPost, endpoint, body, webRequestOptions{})
	var result webConfigResult
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		f.t.Fatalf("%s returned %d with a body that is not a result: %q", endpoint, rr.Code, rr.Body.String())
	}
	return rr.Code, result
}

// change previews req, then saves it with the preview's token.
func (f *webConfigFixture) change(req configRequest) webConfigResult {
	f.t.Helper()
	code, preview := f.post("config/preview", req)
	if code != http.StatusOK {
		f.t.Fatalf("preview %+v = %d: %s", req, code, preview.Error)
	}
	code, saved := f.post("config/save", webConfigChange{configRequest: req, Token: preview.Token})
	if code != http.StatusOK {
		f.t.Fatalf("save %+v = %d: %s", req, code, saved.Error)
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

func TestWebConfigViewOffersEveryCLISettingWithItsCommands(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	view := f.view()
	if !view.Editable || view.Problem != "" || !strings.Contains(view.Note, "does not commit, push") {
		t.Fatalf("view = editable %v, problem %q, note %q", view.Editable, view.Problem, view.Note)
	}
	offered := map[string]webConfigOption{}
	for _, s := range view.Settings {
		for _, o := range s.Options {
			offered[o.Name] = o
		}
	}
	for _, o := range allOptions() {
		got, ok := offered[o.name]
		if !ok {
			t.Errorf("the web offers no control for %s", o.name)
			continue
		}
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
	}
	if len(offered) != len(allOptions()) {
		t.Errorf("the web offers %d settings, the CLI %d", len(offered), len(allOptions()))
	}

	if o := offered["integration-branch"]; !slices.Equal(o.Values, []string{"main"}) {
		t.Errorf("integration-branch values = %v", o.Values)
	}
	if o := offered["release-branch"]; len(o.Values) != 0 || o.Default == "" {
		t.Errorf("an unset setting should show its default: %+v", o)
	}
	if o := offered["manual"]; !slices.Equal(o.Values, []string{"go@0.1"}) || !slices.Equal(o.Keys, []string{"go"}) {
		t.Errorf("manual values %v keys %v", o.Values, o.Keys)
	}
	if o := offered["small-corrections"]; !slices.Equal(o.Choices, []string{"enabled", "disabled"}) ||
		len(o.Companions) != 2 {
		t.Errorf("small-corrections = %+v", o)
	}
	if o := offered["small-correction-classifier"]; o.CompanionOf != "small-corrections" {
		t.Errorf("small-correction-classifier companion of %q", o.CompanionOf)
	}
	for _, s := range view.Settings {
		if (s.Label == "Workflow Owner" || s.Label == "Stacked pull requests") && s.ReviewNote == "" {
			t.Errorf("%s has no review note", s.Label)
		}
	}
}

func TestWebConfigPreviewWritesNothingAndSaveWritesTheChange(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	req := configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "develop"}
	code, preview := f.post("config/preview", req)
	if code != http.StatusOK || !strings.Contains(preview.Report, "integration-branch: main -> develop") || preview.Token == "" {
		t.Fatalf("preview = %d %+v", code, preview)
	}
	if readFile(t, f.path) != commentedConfigYAML {
		t.Fatal("a preview wrote the file")
	}
	if _, again := f.post("config/preview", req); again.Token != preview.Token {
		t.Error("the token changed although the file did not")
	}
	code, saved := f.post("config/save", webConfigChange{configRequest: req, Token: preview.Token})
	if code != http.StatusOK || saved.Report != preview.Report {
		t.Fatalf("save = %d %+v", code, saved)
	}
	want := strings.Replace(commentedConfigYAML, "integration_branch: main #", "integration_branch: develop #", 1)
	if got := readFile(t, f.path); got != want {
		t.Errorf("file after save:\n%s\nwant:\n%s", got, want)
	}

	code, nothing := f.post("config/preview", req)
	if code != http.StatusOK || !nothing.Nothing {
		t.Errorf("an unchanged value = %d %+v, want nothing to change", code, nothing)
	}
	assertNoDirectoryLeftovers(t, f.dir)
}

func TestWebConfigRemovesCommentsAsTheCLIReports(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	_, preview := f.post("config/preview", configRequest{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"})
	for _, want := range []string{"manual: remove go@0.1", "will be removed with them", "# Comment on the go manual."} {
		if !strings.Contains(preview.Report, want) {
			t.Errorf("preview lacks %q:\n%s", want, preview.Report)
		}
	}
}

func TestWebConfigWritesWhatTheCLIWrites(t *testing.T) {
	steps := []configRequest{
		{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "develop"},
		{Verb: verbAdd, Settings: []string{"pr-review-trigger"}, Value: "schema|a schema change"},
		{Verb: verbSet, Settings: []string{"small-corrections"}, Value: "enabled", Companions: map[string][]string{
			"small-correction-classifier": {"maintainer:alice"}, "small-corrections-without-issue": {"true"}}},
		{Verb: verbSet, Settings: []string{"discovery"}, Value: "triggers", Companions: map[string][]string{
			"discovery-trigger": {"schema|a schema change", "auth|an authorization change"}}},
		{Verb: verbSet, Settings: []string{"automated-reviewer"}, Value: "codex", Companions: map[string][]string{
			"automated-reviewer-request": {"comment @codex review"}}},
		{Verb: verbSet, Settings: []string{"workflow-owner"}, Value: "lead maintainer:alice,bob"},
		{Verb: verbAdd, Settings: []string{"stack"}, Value: "240:active:octocat"},
		{Verb: verbAdd, Settings: []string{"skill-target"}, Value: "codex"},
		{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"},
		{Verb: verbSet, Settings: []string{"discovery"}, Value: "implementer-judgment"},
		{Verb: verbUnset, Settings: []string{"small-corrections", "small-correction-classifier", "small-corrections-without-issue"}},
	}
	_, cliPath := writeConfig(t, commentedConfigYAML)
	f := newWebConfigFixture(t, commentedConfigYAML)
	for _, req := range steps {
		if _, _, err := runCLI(t, "dev", cliArgs(req)...); err != nil {
			t.Fatalf("CLI %v: %v", cliArgs(req), err)
		}
		f.change(req)
		if web, cli := readFile(t, f.path), readFile(t, cliPath); web != cli {
			t.Fatalf("after %v the web wrote:\n%s\nthe CLI wrote:\n%s", cliArgs(req), web, cli)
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
		{"unknown setting", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"integration_branch"}, Value: "x"}},
		{"wrong verb", validConfigYAML, configRequest{Verb: verbAdd, Settings: []string{"integration-branch"}, Value: "x"}},
		{"set a list", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"manual"}, Value: "go"}},
		{"retired setting set", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"conditional-guidance"}, Value: "x"}},
		{"unset a required setting", validConfigYAML, configRequest{Verb: verbUnset, Settings: []string{"discovery"}}},
		{"companion of another setting", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "main",
			Companions: map[string][]string{"discovery-trigger": {"a|b"}}}},
		{"incomplete dependent change", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"small-corrections"}, Value: "enabled"}},
		{"invalid value", validConfigYAML, configRequest{Verb: verbSet, Settings: []string{"suggestions-backlog"}, Value: "24"}},
		{"bad list item", validConfigYAML, configRequest{Verb: verbAdd, Settings: []string{"stack"}, Value: "nonsense"}},
		{"remove a missing item", validConfigYAML, configRequest{Verb: verbRemove, Settings: []string{"manual"}, Value: "go"}},
		{"invalid file", invalid, configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "main"}},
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
			code, result := f.post("config/preview", c.req)
			if code != http.StatusUnprocessableEntity || result.Changed {
				t.Errorf("preview = %d %+v, want a refusal", code, result)
			}
			if result.Error != cliErr.Error() {
				t.Errorf("web refusal:\n%s\nCLI refusal:\n%s", result.Error, cliErr.Error())
			}
			code, _ = f.post("config/save", webConfigChange{configRequest: c.req, Token: strings.Repeat("0", 64)})
			if code == http.StatusOK {
				t.Error("a save of a refused change succeeded")
			}
			if readFile(t, f.path) != c.config {
				t.Error("a refused change was written")
			}
		})
	}
}

func TestWebConfigSaveRefusesAChangeMadeAfterThePreview(t *testing.T) {
	f := newWebConfigFixture(t, commentedConfigYAML)
	req := configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "develop"}
	_, preview := f.post("config/preview", req)

	concurrent := strings.Replace(commentedConfigYAML, "main #", "trunk #", 1)
	writeFile(t, f.path, concurrent)

	code, result := f.post("config/save", webConfigChange{configRequest: req, Token: preview.Token})
	if code != http.StatusConflict || !result.Changed || !strings.Contains(result.Error, "preview the change again") {
		t.Fatalf("save after a concurrent change = %d %+v, want a conflict", code, result)
	}
	if got := readFile(t, f.path); got != concurrent {
		t.Errorf("the concurrent change was not preserved:\n%s", got)
	}

	// Previewed again, the change applies to the current content.
	f.change(req)
	if got := readFile(t, f.path); !strings.Contains(got, "integration_branch: develop #") {
		t.Errorf("the re-previewed change was not written:\n%s", got)
	}
	assertNoDirectoryLeftovers(t, f.dir)
}

func TestWebConfigRequestBoundaries(t *testing.T) {
	f := newWebConfigFixture(t, validConfigYAML)
	req := configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "develop"}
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
		{"preview without capability", http.MethodPost, "config/preview", req, webRequestOptions{noCapability: true}, http.StatusUnauthorized},
		{"save without capability", http.MethodPost, "config/save", webConfigChange{configRequest: req, Token: "x"}, webRequestOptions{noCapability: true}, http.StatusUnauthorized},
		{"preview without Origin", http.MethodPost, "config/preview", req, webRequestOptions{origin: &empty}, http.StatusForbidden},
		{"save without Origin", http.MethodPost, "config/save", webConfigChange{configRequest: req, Token: "x"}, webRequestOptions{origin: &empty}, http.StatusForbidden},
		{"foreign Origin", http.MethodPost, "config/preview", req, webRequestOptions{origin: &foreign}, http.StatusForbidden},
		{"embedded loopback Origin", http.MethodPost, "config/preview", req, webRequestOptions{origin: &embedded}, http.StatusOK},
		{"form body", http.MethodPost, "config/preview", req, webRequestOptions{contentType: "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"oversized body", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"verb":"set","value":"` + strings.Repeat("x", webConfigBodyLimit) + `"}`)}, http.StatusRequestEntityTooLarge},
		{"unknown field", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"verb":"set","path":"/etc"}`)}, http.StatusBadRequest},
		{"two objects", http.MethodPost, "config/preview", nil, webRequestOptions{rawBody: []byte(`{"verb":"unset","settings":["manual"]}{}`)}, http.StatusBadRequest},
		{"save without token", http.MethodPost, "config/save", req, webRequestOptions{}, http.StatusBadRequest},
		{"preview with token", http.MethodPost, "config/preview", webConfigChange{configRequest: req, Token: "x"}, webRequestOptions{}, http.StatusBadRequest},
		{"view by POST", http.MethodPost, "config", req, webRequestOptions{}, http.StatusMethodNotAllowed},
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
	t.Run("only the retired setting may be removed", func(t *testing.T) {
		f := newWebConfigFixture(t, validConfigYAML)
		writeFile(t, f.path, retiredConfigYAML)
		view := f.view()
		if view.Editable || !strings.Contains(view.Problem, "garage config unset conditional-guidance") {
			t.Fatalf("view = editable %v, problem %q", view.Editable, view.Problem)
		}
		var retired *webConfigOption
		for _, s := range view.Settings {
			for i := range s.Options {
				if s.Options[i].Name == "conditional-guidance" {
					retired = &s.Options[i]
				}
			}
		}
		if retired == nil || len(retired.Values) == 0 {
			t.Fatalf("the retired setting is not shown: %+v", retired)
		}
		if code, _ := f.post("config/preview", configRequest{Verb: verbSet, Settings: []string{"integration-branch"}, Value: "main"}); code != http.StatusUnprocessableEntity {
			t.Errorf("a change to an invalid file = %d", code)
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
		if view.Editable || len(view.Settings) != 0 || !strings.Contains(view.Problem, "future_option") {
			t.Errorf("view = editable %v, %d settings, problem %q", view.Editable, len(view.Settings), view.Problem)
		}
		if rr := f.request(http.MethodGet, "activity", nil, webRequestOptions{}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"number":12`) {
			t.Errorf("activity with an unreadable configuration = %d: %s", rr.Code, rr.Body.String())
		}
	})
}

func TestWebPageNoLongerClaimsToBeReadOnly(t *testing.T) {
	f := newWebConfigFixture(t, validConfigYAML)
	rr := f.request(http.MethodGet, "", nil, webRequestOptions{})
	body := rr.Body.String()
	if strings.Contains(strings.ToLower(body), "read only") || strings.Contains(strings.ToLower(body), "read-only") {
		t.Error("the page still describes itself as read-only")
	}
	for _, want := range []string{`id="open-config"`, `id="config-dialog"`, "settings changes stay on this computer"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}
