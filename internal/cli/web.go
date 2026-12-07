package cli

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

// webServer owns one loopback-only view of one Garage project. Its only
// write is a confirmed change to the project's configuration. It
// deliberately receives a fixed project directory: requests cannot select
// another project or filesystem path.
type webServer struct {
	projectDir string
	project    string
	slug       string
	capability string
	listener   net.Listener
	env        webEnv
	tmpl       *template.Template
	// configWrite serializes configuration saves from this server.
	configWrite sync.Mutex
}

type webEnv struct {
	History historyEnv
	Status  statusEnv
	Verify  skillsEnv
	Now     func() time.Time
}

func defaultWebEnv(version string) (webEnv, error) {
	history, err := defaultHistoryEnv()
	if err != nil {
		return webEnv{}, err
	}
	status, err := defaultStatusEnv()
	if err != nil {
		return webEnv{}, err
	}
	verify, err := defaultSkillsEnv(version)
	if err != nil {
		return webEnv{}, err
	}
	return webEnv{History: history, Status: status, Verify: verify, Now: time.Now}, nil
}

func newWebCommand(version string) *cobra.Command {
	var port int
	var openBrowser bool
	cmd := &cobra.Command{
		Use:   "web",
		Short: "Serve a local view of this Garage project, with its settings",
		Long: `Serve a local interface for the Garage project in the current directory.

The server binds only to 127.0.0.1 and one project. It shows the project's
configuration, skills, workflow status, and recorded activity. It never accepts
a browser-supplied filesystem path, advances workflow, or starts a background
service.

Its only write is a change to .garage/config.yaml that the page previews and
you confirm. A change is made as "garage config" makes it: the same settings,
checks, and refusals, written atomically, and only if the file has not changed
since the preview. It changes only that file: it never commits, pushes, opens
a pull request, installs skills, or runs a workflow. The project's normal
review process governs when a change takes effect.

The printed URL does not contain the access capability. Paste the separately
printed access code into the local page, or use --open to open a one-time
fragment-based bootstrap URL.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := defaultWebEnv(version)
			if err != nil {
				return err
			}
			projectDir, err := currentDir()
			if err != nil {
				return err
			}
			server, err := newWebServer(projectDir, port, env)
			if err != nil {
				return err
			}
			defer server.listener.Close()
			base := server.url()
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Garage local interface: %s\nAccess code: %s\n", base, server.capability); err != nil {
				return err
			}
			if openBrowser {
				if err := openLocalBrowser(base + "#cap=" + url.QueryEscape(server.capability)); err != nil {
					return err
				}
			}
			return server.serve(cmd.Context())
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "bind this local TCP port (default: an OS-assigned available port)")
	cmd.Flags().BoolVar(&openBrowser, "open", false, "open the local interface with a one-time access bootstrap")
	return cmd
}

func newWebServer(projectDir string, port int, env webEnv) (*webServer, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("port must be between 0 and 65535")
	}
	projectDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project directory: %w", err)
	}
	if _, err := loadConfigForCommand(projectDir); err != nil {
		return nil, fmt.Errorf("cannot start local interface: %w", err)
	}
	project := filepath.Base(projectDir)
	slug := webSlug(project)
	capability, err := newWebCapability()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("cannot bind 127.0.0.1:%d: %w", port, err)
	}
	tmpl, err := template.New("page").Parse(webPageMarkup())
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("cannot prepare local interface: %w", err)
	}
	return &webServer{projectDir: projectDir, project: project, slug: slug, capability: capability, listener: listener, env: env, tmpl: tmpl}, nil
}

func (s *webServer) url() string { return "http://" + s.listener.Addr().String() + "/" + s.slug + "/" }

func newWebCapability() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("cannot create local access capability: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func webSlug(name string) string {
	name = strings.ToLower(name)
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	result := strings.Trim(b.String(), "-")
	if result == "" {
		return "project"
	}
	return result
}

func (s *webServer) serve(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	httpServer := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- httpServer.Serve(s.listener) }()
	select {
	case err := <-done:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return ctx.Err()
	}
}

func (s *webServer) handler() http.Handler {
	mux := http.NewServeMux()
	prefix := "/" + s.slug + "/"
	mux.HandleFunc(prefix, s.page)
	mux.HandleFunc(prefix+"configuration", s.page)
	mux.HandleFunc(prefix+"auth", s.auth)
	mux.HandleFunc(prefix+"activity", s.authorized(s.activity))
	mux.HandleFunc(prefix+"status", s.authorized(s.status))
	mux.HandleFunc(prefix+"config", s.authorized(s.config))
	mux.HandleFunc(prefix+"config/preview", s.authorized(requireOrigin(s.configPreview)))
	mux.HandleFunc(prefix+"config/save", s.authorized(requireOrigin(s.configSave)))
	return s.guard(mux)
}

func (s *webServer) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.listener.Addr().String() {
			http.Error(w, "invalid Host", http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodPost {
			origin := r.Header.Get("Origin")
			if !s.acceptsOrigin(origin) {
				http.Error(w, "invalid Origin", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// acceptsOrigin permits the listener's exact origin and the no-port loopback
// origin sent by the embedded local browser surface. The Host check above still
// requires that the request be addressed to this specific server instance.
func (s *webServer) acceptsOrigin(origin string) bool {
	return origin == "" || origin == "http://"+s.listener.Addr().String() || origin == "http://127.0.0.1"
}

func (s *webServer) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("garage_web_capability")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.capability)) != 1 {
			http.Error(w, "authorization required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *webServer) auth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid authorization", http.StatusBadRequest)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Form.Get("capability")), []byte(s.capability)) != 1 {
		http.Error(w, "authorization denied", http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "garage_web_capability", Value: s.capability, Path: "/" + s.slug + "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/"+s.slug+"/", http.StatusSeeOther)
}

type webProjectSummary struct {
	Schema            int
	IntegrationBranch string
	Manuals           []string
	Harnesses         []string
}

type webSkillTargetSummary struct {
	Harness string
	State   string
}

type webSkillSummary struct {
	Current, Stale, Missing, Collisions, Other int
	Targets                                    []webSkillTargetSummary
	Details                                    []string
	Problem                                    string
}

type webStatusLine struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

type webWorkflowStatus struct {
	Number      int             `json:"number"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	URL         string          `json:"url,omitempty"`
	Facts       []webStatusLine `json:"facts"`
	Suggestions []webStatusLine `json:"suggestions"`
	Details     []webStatusLine `json:"details"`
	Problem     string          `json:"problem,omitempty"`
}

type webPageData struct {
	Project, Root, Slug    string
	Version, ConfigProblem string
	// Configuration selects the Configuration view; otherwise the page is
	// the Overview dashboard.
	Configuration bool
	Config        webProjectSummary
	Skills        webSkillSummary
}

func (s *webServer) page(w http.ResponseWriter, r *http.Request) {
	configuration := r.URL.Path == "/"+s.slug+"/configuration"
	if r.URL.Path != "/"+s.slug+"/" && !configuration {
		http.NotFound(w, r)
		return
	}
	cookie, err := r.Cookie("garage_web_capability")
	if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.capability)) != 1 {
		io.WriteString(w, webBootstrap(s.slug))
		return
	}
	var data webPageData
	if configuration {
		data = webPageData{Project: s.project, Root: s.projectDir, Slug: s.slug, Version: s.env.Verify.GarageVersion, Configuration: true}
	} else {
		data = s.snapshot(r.Context())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.tmpl.Execute(w, data)
}

func (s *webServer) snapshot(ctx context.Context) webPageData {
	data := webPageData{Project: s.project, Root: s.projectDir, Slug: s.slug, Version: s.env.Verify.GarageVersion}
	cfg, err := loadConfigForCommand(s.projectDir)
	if err != nil {
		data.ConfigProblem = err.Error()
		return data
	}
	data.Config = configSummary(cfg)
	data.Skills = s.skillSummary(ctx, cfg)
	return data
}

func configSummary(cfg projectConfig) webProjectSummary {
	result := webProjectSummary{Schema: cfg.SchemaVersion}
	if cfg.Project != nil && cfg.Project.IntegrationBranch != nil {
		result.IntegrationBranch = *cfg.Project.IntegrationBranch
	}
	if cfg.Project != nil && cfg.Project.Guidance != nil {
		for _, m := range cfg.Project.Guidance.Manuals {
			result.Manuals = append(result.Manuals, m.Name+" "+m.Version)
		}
	}
	if cfg.Tooling != nil && cfg.Tooling.SkillTargets != nil {
		for _, t := range *cfg.Tooling.SkillTargets {
			result.Harnesses = append(result.Harnesses, t.Harness)
		}
	}
	if result.IntegrationBranch == "" {
		result.IntegrationBranch = "Not declared"
	}
	if len(result.Manuals) == 0 {
		result.Manuals = []string{"None declared"}
	}
	if len(result.Harnesses) == 0 {
		result.Harnesses = []string{"None configured"}
	}
	return result
}

func (s *webServer) skillSummary(ctx context.Context, cfg projectConfig) webSkillSummary {
	env := s.env.Verify
	env.WorkDir = s.projectDir
	verification, err := inspectSkills(ctx, env, cfg, nil)
	if err != nil {
		return webSkillSummary{Problem: "Verification unavailable: " + err.Error()}
	}
	result := webSkillSummary{Details: []string{"Embedded skills revision: " + verification.Revision}}
	for _, target := range verification.Targets {
		worst := "Current"
		result.Details = append(result.Details, target.Target.Config.Harness+" — "+target.Target.Root)
		for _, skill := range target.Skills {
			state := skill.State.String()
			result.Details = append(result.Details, "  "+skill.Name+": "+state)
			classifyWebSkillState(&result, state, &worst)
		}
		for _, manual := range target.Manuals {
			state := manual.State.String()
			result.Details = append(result.Details, "  "+manual.Name+": "+describeManualState(manual, verification.Repository))
			classifyWebSkillState(&result, state, &worst)
		}
		for _, collision := range target.Collisions {
			result.Collisions++
			worst = "Collisions"
			result.Details = append(result.Details, "  collision: "+collision.describe(target.Target.Config.Harness))
		}
		result.Other += len(target.Extras)
		for _, coverage := range target.Coverage {
			result.Other++
			if worst == "Current" {
				worst = "Other"
			}
			result.Details = append(result.Details, "  "+coverage)
		}
		result.Targets = append(result.Targets, webSkillTargetSummary{Harness: target.Target.Config.Harness, State: worst})
	}
	if len(result.Targets) == 0 {
		result.Problem = "No configured skill targets were available for verification."
	}
	return result
}

func classifyWebSkillState(summary *webSkillSummary, state string, worst *string) {
	switch state {
	case "Current":
		summary.Current++
	case "Stale":
		summary.Stale++
		if *worst == "Current" {
			*worst = "Stale"
		}
	case "Missing":
		summary.Missing++
		if *worst == "Current" || *worst == "Stale" {
			*worst = "Missing"
		}
	default:
		summary.Other++
		if *worst == "Current" {
			*worst = "Other"
		}
	}
}

const webActivityPageSize = 25

// webActivity is the browser read model for persisted local history. It
// deliberately contains only fields the local history already stores.
type webActivity struct {
	Events     []webActivityEvent `json:"events"`
	NextOffset int                `json:"nextOffset"`
	Discarded  int                `json:"discarded"`
}

type webActivityEvent struct {
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Number  int    `json:"number"`
	Type    string `json:"type"`
	Outcome string `json:"outcome"`
	URL     string `json:"url,omitempty"`
	Role    string `json:"role,omitempty"`
}

type webActivityFilter struct {
	Number  int
	Type    string
	Outcome string
	Offset  int
}

func (s *webServer) activitySnapshot(ctx context.Context, filter webActivityFilter) (webActivity, error) {
	env := s.env.History
	env.WorkDir = s.projectDir
	repo, err := identifyRepository(ctx, env.WorkDir, env.Git)
	if err != nil {
		return webActivity{}, err
	}
	cacheDir, err := historyCacheDir(env)
	if err != nil {
		return webActivity{}, err
	}
	events, discarded, err := readHistory(historyPath(cacheDir, repo.Key))
	if err != nil {
		return webActivity{}, err
	}
	matching := make([]historyEvent, 0, len(events))
	for _, event := range events {
		if filter.Number != 0 && event.Number != filter.Number {
			continue
		}
		if filter.Type != "" && event.Type != filter.Type {
			continue
		}
		if filter.Outcome != "" && event.Outcome != filter.Outcome {
			continue
		}
		matching = append(matching, event)
	}
	sort.SliceStable(matching, func(i, j int) bool { return matching[i].Time > matching[j].Time })
	if filter.Offset >= len(matching) {
		return webActivity{Events: []webActivityEvent{}, NextOffset: -1, Discarded: discarded}, nil
	}
	end := filter.Offset + webActivityPageSize
	if end > len(matching) {
		end = len(matching)
	}
	result := webActivity{Events: make([]webActivityEvent, 0, end-filter.Offset), NextOffset: -1, Discarded: discarded}
	for _, event := range matching[filter.Offset:end] {
		result.Events = append(result.Events, webActivityEvent{Time: event.Time, Kind: event.Kind, Number: event.Number, Type: event.Type, Outcome: event.Outcome, URL: event.URL, Role: event.Role})
	}
	if end < len(matching) {
		result.NextOffset = end
	}
	return result, nil
}

func (s *webServer) statusSummary(ctx context.Context, number int) webWorkflowStatus {
	env := s.env.Status
	env.WorkDir = s.projectDir
	report, err := statusReportFor(ctx, number, env)
	result := webWorkflowStatus{Number: number}
	if report == nil {
		if err != nil {
			result.Problem = "Status unavailable: " + err.Error()
		} else {
			result.Problem = "Status unavailable: no recorded status was returned."
		}
		return result
	}
	for i, line := range report.header {
		if i == 0 {
			result.Title = line
			result.Kind = "Recorded status"
		} else if strings.HasPrefix(line, "https://") {
			result.URL = line
		}
	}
	for _, section := range report.sections {
		for _, line := range section.lines {
			item := webStatusLine{Label: line.label, Text: line.text}
			result.Details = append(result.Details, item)
			if strings.Contains(strings.ToLower(section.heading), "suggest") {
				result.Suggestions = append(result.Suggestions, item)
			} else if len(result.Facts) < 2 {
				result.Facts = append(result.Facts, item)
			}
		}
	}
	if err != nil {
		result.Problem = err.Error()
		// Carry the reason status printed, such as a refused origin host
		// (#243), so the view states the same cause as the CLI.
		for _, line := range report.header {
			if reason, ok := strings.CutPrefix(line, notConsultedPrefix); ok {
				result.Problem = "GitHub was not consulted: " + strings.TrimSuffix(reason, ".")
				break
			}
		}
	}
	return result
}

func (s *webServer) activity(w http.ResponseWriter, r *http.Request) {
	filter, err := parseWebActivityFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	activity, err := s.activitySnapshot(r.Context(), filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(activity); err != nil {
		return
	}
}

func parseWebActivityFilter(r *http.Request) (webActivityFilter, error) {
	filter := webActivityFilter{Offset: 0}
	if raw := r.URL.Query().Get("number"); raw != "" {
		number, err := strconv.Atoi(raw)
		if err != nil || number < 1 || number > maxTargetNumber {
			return webActivityFilter{}, errors.New("number must be a positive issue or pull request number")
		}
		filter.Number = number
	}
	if raw := r.URL.Query().Get("type"); raw != "" {
		if !contains(historyEventTypes, raw) {
			return webActivityFilter{}, fmt.Errorf("unknown activity type %q", raw)
		}
		filter.Type = raw
	}
	if raw := r.URL.Query().Get("outcome"); raw != "" {
		if !contains(historyOutcomes, raw) {
			return webActivityFilter{}, fmt.Errorf("unknown activity outcome %q", raw)
		}
		filter.Outcome = raw
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 || offset >= historyEventLimit {
			return webActivityFilter{}, fmt.Errorf("offset must be between 0 and %d", historyEventLimit-1)
		}
		filter.Offset = offset
	}
	return filter, nil
}
func (s *webServer) status(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("number"))
	if err != nil || n < 1 {
		http.Error(w, "number must be a positive issue or pull request number", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s.statusSummary(r.Context(), n))
}

func openLocalBrowser(rawURL string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.Command("xdg-open", rawURL)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot open local browser: %w", err)
	}
	return nil
}

const webBootstrapPage = `<!doctype html><title>Garage local access</title><h1>Garage local access</h1><form method="post" action="auth"><label>Access code <input name="capability" autocomplete="off"></label><button>Open project</button></form><script>const c=new URL(location).hash.slice(1);if(c.startsWith('cap=')){document.querySelector('input').value=decodeURIComponent(c.slice(4));history.replaceState(null,'',location.pathname);document.querySelector('form').requestSubmit()}</script>`

func webBootstrap(slug string) string {
	return strings.Replace(webBootstrapPage, "action=\"auth\"", "action=\"/"+slug+"/auth\"", 1)
}

// webPageMarkup adds the activity-role presentation without changing the
// stored template's data or its browser navigation behavior. Roles arrive
// only from the persisted history event; a missing role stays missing until
// the browser renders the explicit fallback.
func webPageMarkup() string {
	page := strings.Replace(webPage, "</style>", `.event-subject{min-width:0}.role{display:flex;align-items:center;gap:4px;margin-top:3px;color:#465978;font-size:12px;white-space:nowrap}.role-icon{width:13px;height:13px;flex:0 0 13px;fill:none;stroke:currentColor;stroke-width:1.7}</style>`, 1)
	return strings.Replace(page, `row.append(target);const stage`, `const subject=document.createElement('div');subject.className='event-subject';subject.append(target);const role=document.createElement('span');role.className='role';const icon=document.createElementNS('http://www.w3.org/2000/svg','svg');icon.classList.add('role-icon');icon.setAttribute('aria-hidden','true');icon.setAttribute('viewBox','0 0 16 16');const head=document.createElementNS('http://www.w3.org/2000/svg','circle');head.setAttribute('cx','8');head.setAttribute('cy','5');head.setAttribute('r','2.5');const body=document.createElementNS('http://www.w3.org/2000/svg','path');body.setAttribute('d','M3 14c.5-3 2.2-4.5 5-4.5s4.5 1.5 5 4.5');icon.append(head,body);role.append(icon,document.createTextNode(e.role||'Agent not recorded'));subject.append(role);row.append(subject);const stage`, 1)
}

const webPage = `{{define "config-problem"}}<p><strong>Configuration unavailable</strong></p><p class="diagnostic">{{.ConfigProblem}}</p>{{end}}<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Project}} — Builder Garage</title><style>
:root{font:15px/1.35 system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#132b4d;background:#eef3f9}*{box-sizing:border-box}html,body{margin:0;height:100%}button,input,select{font:inherit}button{cursor:pointer}.shell{height:100dvh;min-height:600px;display:grid;grid-template-rows:56px 82px minmax(0,1fr) 28px;overflow:hidden}.top{background:#132b4d;color:white;display:flex;align-items:center;justify-content:space-between;padding:0 24px;font-weight:700}.identity,.dashboard,.foot{padding-left:22px;padding-right:22px}.identity{display:flex;align-items:center;justify-content:space-between;min-width:0}.identity h1{font-size:30px;line-height:1;margin:0}.root{margin:5px 0 0;overflow-wrap:anywhere;color:#465978}.updated{white-space:nowrap;color:#465978}.dashboard{min-height:0;display:grid;grid-template-columns:minmax(0,1fr) minmax(0,2fr);gap:16px;padding-top:12px;padding-bottom:8px}.left{min-height:0;display:grid;grid-template-rows:minmax(0,.92fr) minmax(0,1.12fr) minmax(0,.96fr);gap:16px}.card{min-height:0;background:#fff;border:1px solid #cbd7e8;border-radius:12px;padding:16px;box-shadow:0 1px 2px #132b4d0d;overflow:hidden}.card h2{font-size:21px;line-height:1.2;margin:0 0 12px}.row{display:flex;align-items:center;gap:8px;border-bottom:1px solid #e2e9f3;padding:7px 0}.row:last-child{border:0}.row strong{min-width:115px}.chip,.badge{display:inline-flex;align-items:center;border-radius:7px;padding:3px 8px;background:#e8eef7;color:#243a58;font-size:13px;white-space:nowrap}.branch{background:#dbeafe;color:#075be8}.badge.Current,.badge.ready,.badge.approved,.badge.complete,.badge.merged{background:#d8f4df;color:#155b32}.badge.Stale{background:#fff0ca;color:#8a5200}.badge.Missing,.badge.Collisions{background:#fee1e3;color:#a82836}.badge.Other{background:#e8eef7}.harnesses{display:flex;flex-wrap:wrap;gap:6px}.counts{display:grid;grid-template-columns:repeat(4,1fr);gap:8px;text-align:center}.counts span{font-size:12px}.counts b{display:inline-block;margin-top:4px;padding:4px 9px;border-radius:7px;background:#e8eef7}.targets{margin-top:10px}.target{display:flex;justify-content:space-between;border-top:1px solid #e2e9f3;padding:6px 0;font-size:14px}.details-button,.secondary{border:0;background:transparent;color:#075be8;font-weight:700;padding:0}.workflow{display:flex;flex-direction:column}.lookup{display:grid;grid-template-columns:1fr auto;gap:8px}.lookup input,.filters input,.filters select{border:1px solid #b8c9df;border-radius:7px;padding:8px;min-width:0}.primary{border:1px solid #075be8;background:#075be8;color:white;border-radius:7px;padding:8px 12px;font-weight:700}.workflow-result{margin-top:10px;font-size:14px}.workflow-result p{margin:5px 0}.external::after{content:" ↗"}.activity{display:grid;grid-template-rows:auto auto auto minmax(0,1fr) auto;gap:10px}.activity-head{display:flex;justify-content:space-between;align-items:flex-start;gap:12px}.activity-head h2{margin-bottom:2px}.subtle{margin:0;color:#465978}.pause{border:1px solid #b8c9df;background:#f5f8fc;color:#132b4d;border-radius:7px;padding:8px 12px;white-space:nowrap}.filters{display:grid;grid-template-columns:1fr 1fr 1fr;gap:10px}.filters label{display:grid;gap:4px;font-size:13px;font-weight:700}.activity-state{margin:0;min-height:20px;color:#465978;font-size:14px}.activity-state.error{color:#a82836}.activity-list{min-height:0;overflow-y:auto;border-top:1px solid #dbe4f0}.date{position:sticky;top:0;background:#fff;color:#465978;font-size:12px;font-weight:700;padding:7px 0;border-bottom:1px solid #e2e9f3}.event{display:grid;grid-template-columns:minmax(0,1fr) minmax(8rem,1fr) 8.5rem 95px;gap:10px;align-items:center;border-bottom:1px solid #e2e9f3;padding:9px 0}.event a{color:#075be8;font-weight:700}.event time{color:#465978;font-size:13px;text-align:right}.activity-footer{display:flex;justify-content:center}.load{width:100%;border:1px solid #b8c9df;background:#f5f8fc;color:#075be8;border-radius:7px;padding:8px;font-weight:700}.foot{display:flex;align-items:center;justify-content:space-between;color:#465978;font-size:12px}.drawer{width:min(680px,calc(100vw - 32px));max-height:min(78vh,680px);border:1px solid #cbd7e8;border-radius:12px;color:#132b4d;padding:0;box-shadow:0 20px 50px #132b4d44}.drawer::backdrop{background:#132b4d66}.drawer-head{display:flex;justify-content:space-between;align-items:center;padding:16px;border-bottom:1px solid #dbe4f0}.drawer-body{max-height:calc(min(78vh,680px) - 70px);overflow:auto;padding:16px}.drawer pre{white-space:pre-wrap;overflow-wrap:anywhere;margin:0;font:13px/1.4 ui-monospace,SFMono-Regular,Menlo,monospace}.close{border:0;background:transparent;font-size:20px}@media(max-width:800px){.shell{height:auto;min-height:100vh;display:block;overflow:visible}.top{height:56px}.identity{padding-top:18px;padding-bottom:18px}.updated{display:none}.dashboard{display:block;padding-bottom:16px}.left{display:grid;grid-template-rows:none;margin-bottom:16px}.card{min-height:auto}.activity{min-height:600px}.activity-list{min-height:360px}.foot{height:36px}.filters{grid-template-columns:1fr}.event{grid-template-columns:1fr 1fr}.event time{text-align:left}.event .stage{grid-column:1}.identity h1{font-size:27px}}@media(max-height:720px) and (min-width:801px){.shell{height:auto;overflow:visible}.dashboard{min-height:620px}.activity-list{min-height:300px}}
@media(min-width:801px){.event .badge{justify-self:end}.event-subject,.event .stage{overflow-wrap:anywhere}.event .role{white-space:normal}}
.card.config-error{overflow:auto;overflow-wrap:anywhere}.diagnostic{white-space:pre-wrap}
[hidden]{display:none!important}.card-head{display:flex;justify-content:space-between;align-items:start;gap:8px}
.brand-nav{display:flex;align-items:stretch;gap:64px;height:100%}.brand-nav strong{display:flex;align-items:center}.views{display:flex;gap:30px}.views a{display:flex;align-items:center;color:#c9d6e8;text-decoration:none;font-weight:600;font-size:17px;border-bottom:3px solid transparent;border-top:3px solid transparent}.views a:hover{color:#fff}.views a[aria-current=page]{color:#fff;font-weight:700;border-bottom-color:#5aa8ff}
.shell.shell-config{grid-template-rows:56px 82px minmax(0,1fr);height:100dvh;overflow:hidden}.config-layout{min-height:0;display:grid;grid-template-columns:minmax(250px,355px) minmax(0,1fr);gap:16px;padding:12px 22px 20px}.config-layout h2{font-size:28px;line-height:1.15;margin:0 0 6px}.config-layout .subtle{font-size:16px}.config-side{display:flex;flex-direction:column;gap:16px;min-height:0}.config-nav-card,.config-file-card{padding:18px 16px}.config-file-card h2{font-size:23px}.category-note{margin:8px 0 0;font-size:14px;color:#8a5200}
.config-nav ul{list-style:none;margin:22px 0 0;padding:0}.config-nav li{border-bottom:1px solid #e2e9f3}.config-nav li:last-child{border-bottom:0}.config-nav li.current{border-bottom-color:transparent}.config-nav button{width:100%;display:flex;justify-content:space-between;align-items:center;text-align:left;border:0;background:transparent;color:#132b4d;font-size:17px;font-weight:600;padding:11px 16px;border-radius:8px}.config-nav button:hover{background:#eef4fc}.config-nav button[aria-current=true]{background:#dbe9fd;font-weight:700}.nav-pending{min-width:22px;height:22px;border-radius:11px;background:#fff0ca;color:#8a5200;font-size:12px;display:inline-grid;place-items:center;padding:0 6px}
.config-file{margin:14px 0 10px}.config-file code{display:block;border:1px solid #cbd7e8;border-radius:7px;padding:10px 12px;background:#f8fafd;font:14px/1.3 ui-monospace,SFMono-Regular,Menlo,monospace}
.config-panel{display:flex;flex-direction:column;padding:0;min-height:0}.config-panel-head{padding:22px 28px 18px}.config-panel-head h2{font-size:30px}.config-rows{flex:1 1 auto;min-height:0;overflow:auto;margin:0 22px;border-top:1px solid #dbe4f0}.config-row{display:grid;grid-template-columns:minmax(0,1fr) minmax(240px,380px) 118px;gap:22px;align-items:start;padding:18px 8px;border-bottom:1px solid #e2e9f3}.config-row h3{margin:0 0 4px;font-size:19px;line-height:1.25}.config-row .desc{margin:0;color:#465978;font-size:15px;max-width:34rem}.config-row .note{margin:6px 0 0;font-size:13px;color:#8a5200}.config-row .summary{margin:6px 0 0;font-size:13px;color:#465978}
.config-control{display:grid;gap:8px;min-width:0}.config-control input[type=text],.config-control input[type=number],.config-control select{width:100%;border:1px solid #b8c9df;border-radius:7px;padding:9px 12px;font-size:16px;font-weight:600;color:#132b4d;background-color:#fff;min-width:0}.config-control select,.config-control input.branch{appearance:none;background-image:linear-gradient(45deg,transparent 50%,#132b4d 50%),linear-gradient(135deg,#132b4d 50%,transparent 50%);background-position:calc(100% - 18px) 50%,calc(100% - 13px) 50%;background-size:5px 5px,5px 5px;background-repeat:no-repeat;padding-right:34px}.config-control input::placeholder{font-weight:400;color:#7488a6}.config-control input:disabled,.config-control select:disabled{background-color:#f3f6fa;color:#5b6e8a}.config-control .sub{font-size:13px;font-weight:700;display:grid;gap:4px}
.check{display:flex;gap:10px;align-items:flex-start;font-size:15px;font-weight:600}.check input{margin-top:3px;width:17px;height:17px}.check span small{display:block;font-weight:400;color:#465978;font-size:13px}.items{display:grid;gap:10px}.item{display:grid;gap:6px;border:1px solid #e2e9f3;border-radius:8px;padding:10px;background:#fbfcfe}.item-fields{display:grid;gap:6px}.item-actions{display:flex;justify-content:flex-end}.link-button{border:0;background:transparent;color:#075be8;font-weight:700;padding:0;justify-self:start}.remove-button{border:0;background:transparent;color:#a82836;font-weight:700;padding:0}
.state-badge{justify-self:start;margin-top:4px;border-radius:7px;padding:5px 12px;font-size:15px;background:#e8eef7;color:#243a58;white-space:nowrap}.state-badge.configured{background:#d8f4df;color:#155b32}.state-badge.pending{background:#fff0ca;color:#8a5200}
.config-notice{margin:0 22px 14px;border-radius:9px;padding:12px 14px;border:1px solid #cbd7e8;background:#f5f8fc;display:grid;gap:6px}.config-notice.success{background:#eefaf1;border-color:#9fd8b0}.config-notice.error{background:#fdecee;border-color:#f3c3c9}.config-notice pre,.review-dialog pre{white-space:pre-wrap;overflow-wrap:anywhere;margin:0;font:13px/1.4 ui-monospace,SFMono-Regular,Menlo,monospace}.config-notice .close{justify-self:end}
.config-status{margin:16px 22px 0;display:flex;align-items:center;gap:18px;background:#e9f6ec;border:1px solid #cfe9d6;border-radius:10px;padding:12px 18px;font-size:17px;min-height:54px}.config-status.invalid{background:#fdecee;border-color:#f3c3c9}.config-status.checking{background:#f5f8fc;border-color:#dbe4f0}.config-validity{display:flex;align-items:center;gap:12px;font-weight:700;color:#155b32}.config-validity::before{content:"\2713";display:inline-grid;place-items:center;width:28px;height:28px;border-radius:50%;background:#1f8a43;color:#fff;font-size:16px;flex:0 0 28px}.invalid .config-validity{color:#a82836}.invalid .config-validity::before{content:"!";background:#c62f3e}.checking .config-validity{color:#465978}.checking .config-validity::before{content:"\2026";background:#8aa0bd}.config-divider{width:1px;align-self:stretch;background:#a9cdb3}.invalid .config-divider{background:#e9a9b1}
.config-problems{margin:8px 22px 0;color:#a82836;font-size:14px;white-space:pre-wrap;overflow:auto;max-height:8.5em}.config-actions{display:flex;justify-content:flex-end;gap:16px;padding:14px 22px 0;margin-top:14px;border-top:1px solid #dbe4f0}.secondary-button{border:1px solid #b8c9df;background:#fff;color:#132b4d;border-radius:8px;padding:10px 30px;font-weight:600;font-size:17px}.config-actions .primary{padding:10px 30px;font-size:17px;border-radius:8px}.config-actions button:disabled{opacity:.45;cursor:not-allowed}.config-footnote{margin:12px 22px 16px;color:#465978;font-size:14px}
.review-dialog{width:min(760px,calc(100vw - 32px))}.review-dialog .drawer-body{display:grid;gap:12px}.review-actions{display:flex;gap:12px;justify-content:flex-end}.sr-only{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
@media(max-width:800px){.brand-nav{gap:18px}.views{gap:16px}.views a{font-size:15px}.top{height:auto;min-height:56px;flex-wrap:wrap;padding:6px 16px;gap:2px 12px}.shell.shell-config{display:block;height:auto;overflow:visible}.config-layout{display:block;padding:12px}.config-side{margin-bottom:16px}.config-nav ul{display:flex;overflow-x:auto;gap:6px;margin-top:12px}.config-nav li{border:0;flex:0 0 auto}.config-nav button{white-space:nowrap;padding:8px 12px;font-size:15px}.config-file-card{display:none}.config-panel-head{padding:18px 16px 12px}.config-panel-head h2{font-size:24px}.config-rows{margin:0 12px;overflow:visible}.config-row{grid-template-columns:1fr;gap:10px;padding:16px 4px}.config-status,.config-problems,.config-notice{margin-left:12px;margin-right:12px}.config-actions{padding:12px;flex-wrap:wrap}.config-actions button{flex:1 1 10rem;padding:10px 12px}.config-footnote{margin:10px 12px 16px}}
@media(max-height:720px) and (min-width:801px){.shell.shell-config{height:100dvh;min-height:600px;overflow:hidden}.config-layout h2{font-size:24px}.config-panel-head{padding:16px 24px 12px}.config-nav ul{margin-top:12px}.config-nav button{padding:8px 14px}}
</style></head><body><div class="shell{{if .Configuration}} shell-config{{end}}"><header class="top"><div class="brand-nav"><strong>BUILDER GARAGE</strong><nav class="views" aria-label="Views"><a href="./"{{if not .Configuration}} aria-current="page"{{end}}>Overview</a><a href="configuration"{{if .Configuration}} aria-current="page"{{end}}>Configuration</a></nav></div><span>Garage {{.Version}} · Local{{if .Configuration}} · Configuration editing{{end}}</span></header><section class="identity"><div><h1>{{.Project}}</h1><p class="root">{{.Root}}</p></div>{{if not .Configuration}}<span class="updated">Updated while open</span>{{end}}</section>{{if .Configuration}}<main class="config-layout"><aside class="config-side"><section class="card config-nav-card"><h2>Configuration</h2><p class="subtle">Manage project settings.</p><nav class="config-nav" aria-label="Configuration categories"><ul id="config-categories"></ul></nav></section><section class="card config-file-card"><h2>Configuration file</h2><p class="config-file"><code>.garage/config.yaml</code></p><p class="subtle">Local changes only.</p></section></aside><section class="card config-panel" aria-labelledby="config-heading"><header class="config-panel-head"><h2 id="config-heading">Configuration</h2><p id="config-description" class="subtle">Loading settings…</p></header><div id="config-notice" class="config-notice" hidden></div><datalist id="branch-suggestions"></datalist><div id="config-rows" class="config-rows" role="region" aria-labelledby="config-heading" tabindex="0"></div><div id="config-status" class="config-status checking" role="status" aria-live="polite"><span id="config-validity" class="config-validity">Checking configuration…</span><span class="config-divider" aria-hidden="true"></span><span id="config-pending">No unsaved changes</span></div><div id="config-problems" class="config-problems" hidden></div><div class="config-actions"><button id="config-discard" class="secondary-button" type="button" disabled>Discard changes</button><button id="config-review" class="primary" type="button" disabled>Review changes</button></div><p id="config-footnote" class="config-footnote"></p></section></main></div><dialog id="review-dialog" class="drawer review-dialog" aria-labelledby="review-title"><div class="drawer-head"><strong id="review-title">Review changes</strong><button id="review-close" class="close" type="button" aria-label="Close review">×</button></div><div id="review-body" class="drawer-body"></div></dialog><script>
const C={view:null,cat:'',drafts:new Map(),commands:new Map(),seq:0,timer:0,valid:true,settings:new Map()};
const cats=document.querySelector('#config-categories'),rows=document.querySelector('#config-rows'),heading=document.querySelector('#config-heading'),description=document.querySelector('#config-description'),notice=document.querySelector('#config-notice'),statusBox=document.querySelector('#config-status'),validity=document.querySelector('#config-validity'),pendingText=document.querySelector('#config-pending'),problems=document.querySelector('#config-problems'),discardButton=document.querySelector('#config-discard'),reviewButton=document.querySelector('#config-review'),footnote=document.querySelector('#config-footnote'),reviewDialog=document.querySelector('#review-dialog'),reviewBody=document.querySelector('#review-body'),branchList=document.querySelector('#branch-suggestions');
function el(tag,cls,text){const e=document.createElement(tag);if(cls)e.className=cls;if(text!==undefined)e.textContent=text;return e}
function button(cls,text,action){const b=el('button',cls,text);b.type='button';b.addEventListener('click',action);return b}
function opt(s,name){return s.options.find(o=>o.name===name)}
function first(o){return o&&o.values.length?o.values[0]:''}
function cmd(o,verb,value){const c={verb:verb,settings:[o.name],order:o.order,rank:verb==='remove'?1:verb==='add'?2:0};if(value!==undefined)c.value=value;return c}
function textInput(value,label,placeholder,cls){const i=el('input',cls);i.type='text';i.autocomplete='off';i.value=value||'';i.setAttribute('aria-label',label);if(placeholder)i.placeholder=placeholder;return i}
function selectInput(choices,value,label){const s=el('select');s.setAttribute('aria-label',label);for(const [v,l] of choices){const o=el('option',null,l);o.value=v;s.append(o)}s.value=value;return s}
function sub(label,input){const l=el('label','sub',label);l.append(input);return l}
function splitFields(v,n){const parts=v.split('|');if(n===2)return [parts[0],parts.slice(1).join('|')];const out=parts.slice(0,n-1);out.push(parts.slice(n-1).join('|'));while(out.length<n)out.push('');return out}
function diffList(o,saved,keys,wanted){const out=[];saved.forEach((v,i)=>{if(!wanted.includes(v))out.push(cmd(o,'remove',keys[i]))});wanted.forEach(v=>{if(!saved.includes(v))out.push(cmd(o,'add',v))});return out}
function listEditor(d,fields,label,update){const box=el('div','items');function draw(){box.replaceChildren();d.items.forEach((item,i)=>{const card=el('div','item'),grid=el('div','item-fields');fields.forEach((f,j)=>{const input=f.choices?selectInput(f.choices,item[j]||f.choices[0][0],f.label):textInput(item[j],f.label,f.placeholder);if(f.number){input.type='number';input.min='1'}input.addEventListener('input',()=>{item[j]=input.value;update()});input.addEventListener('change',()=>{item[j]=input.value;update()});grid.append(sub(f.label,input))});card.append(grid);const actions=el('div','item-actions');actions.append(button('remove-button','Remove',()=>{d.items.splice(i,1);draw();update()}));card.append(actions);box.append(card)});box.append(button('link-button','+ Add '+label,()=>{d.items.push(fields.map(f=>f.choices?f.choices[0][0]:''));draw();update();const last=box.querySelectorAll('.item');if(last.length)last[last.length-1].querySelector('input,select').focus()}))}draw();return box}
function rowValues(d,n){return d.items.map(r=>r.map(x=>(x||'').trim())).filter(r=>r.some(x=>x!=='')).map(r=>r.slice(0,n).join('|'))}
const kinds={
branch:{init(s){return{value:first(s.options[0])}},ui(s,d,u){const o=s.options[0],i=textInput(d.value,s.label,'Default: '+o.default,'branch');i.setAttribute('list','branch-suggestions');i.addEventListener('input',()=>{d.value=i.value;u()});return i},commands(s,d){const o=s.options[0],v=d.value.trim();if(v==='')return o.values.length?[cmd(o,'unset')]:[];return v!==first(o)?[cmd(o,'set',v)]:[]}},
discovery:{init(s){const m=opt(s,'discovery'),t=opt(s,'discovery-trigger');return{mode:first(m)||'implementer-judgment',items:t.values.map(v=>splitFields(v,2))}},ui(s,d,u){const wrap=el('div','config-control'),sel=selectInput([['implementer-judgment','Implementer judgment'],['triggers','Required by triggers']],d.mode,s.label),list=el('div');function show(){list.replaceChildren();if(d.mode==='triggers')list.append(listEditor(d,[{label:'Trigger name',placeholder:'schema'},{label:'Applies when',placeholder:'a change alters the schema'}],'trigger',u))}sel.addEventListener('change',()=>{d.mode=sel.value;show();u()});show();wrap.append(sel,list);return wrap},commands(s,d){const m=opt(s,'discovery'),t=opt(s,'discovery-trigger'),out=[];if(d.mode!==first(m))out.push(cmd(m,'set',d.mode));if(d.mode==='triggers'){const saved=first(m)==='triggers'?t.values:[];out.push(...diffList(t,saved,t.keys,rowValues(d,2)))}return out}},
small:{init(s){const sc=opt(s,'small-corrections'),wi=opt(s,'small-corrections-without-issue');return{mode:first(sc),without:first(wi)==='true'}},ui(s,d,u){const wrap=el('div','config-control'),sel=selectInput([['','Disabled (default)'],['enabled','Enabled'],['disabled','Disabled']],d.mode,s.label),check=el('label','check'),box=el('input');box.type='checkbox';box.checked=d.without;check.append(box,el('span',null,'May be proposed without an issue'));function show(){check.hidden=d.mode!=='enabled'}sel.addEventListener('change',()=>{d.mode=sel.value;show();u()});box.addEventListener('change',()=>{d.without=box.checked;u()});show();wrap.append(sel,check);return wrap},commands(s,d){const sc=opt(s,'small-corrections'),wi=opt(s,'small-corrections-without-issue'),out=[],saved=first(sc);if(d.mode!==saved)out.push(d.mode===''?cmd(sc,'unset'):cmd(sc,'set',d.mode));if(d.mode==='enabled'){const current=saved==='enabled'&&first(wi)==='true';if(d.without!==current)out.push(cmd(wi,'set',String(d.without)))}return out}},
authority:{init(s){const v=first(s.options[0]),i=v.indexOf(':');return i<0?{role:v,members:''}:{role:v.slice(0,i),members:v.slice(i+1).split(',').join(', ')}},ui(s,d,u){const wrap=el('div','config-control'),o=s.options[0],role=textInput(d.role,s.label+' role',o.required?'Role, for example maintainer':'Not assigned (default)'),members=textInput(d.members,s.label+' members','Members (optional), comma-separated');role.addEventListener('input',()=>{d.role=role.value;u()});members.addEventListener('input',()=>{d.members=members.value;u()});wrap.append(sub('Role',role),sub('Members',members));return wrap},commands(s,d){const o=s.options[0],role=d.role.trim(),m=d.members.split(',').map(x=>x.trim()).filter(Boolean);if(role===''&&m.length===0&&!o.required)return o.values.length?[cmd(o,'unset')]:[];const v=m.length?role+':'+m.join(','):role;return v!==first(o)?[cmd(o,'set',v)]:[]}},
manuals:{init(s){return{checked:new Set(opt(s,'manual').keys||[])}},ui(s,d,u){const o=opt(s,'manual'),wrap=el('div','config-control'),names=new Set(C.view.manuals.map(m=>m.value));const entries=C.view.manuals.map(m=>({value:m.value,label:m.label+' '+m.version,small:m.description}));(o.keys||[]).forEach((k,i)=>{if(!names.has(k))entries.push({value:k,label:o.values[i],small:'Not delivered by this Garage'})});o.values.forEach((v,i)=>{const m=C.view.manuals.find(x=>x.value===o.keys[i]);if(m&&v!==m.value+'@'+m.version){const e=entries.find(x=>x.value===m.value);e.small='Adopted '+v.split('@').pop()+'; this Garage delivers '+m.version+'. '+(m.description||'')}});if(!entries.length)wrap.append(el('p','desc','This Garage carries no manuals.'));for(const e of entries){const l=el('label','check'),box=el('input'),text=el('span',null,e.label);box.type='checkbox';box.checked=d.checked.has(e.value);if(e.small)text.append(el('small',null,e.small));box.addEventListener('change',()=>{box.checked?d.checked.add(e.value):d.checked.delete(e.value);u()});l.append(box,text);wrap.append(l)}return wrap},commands(s,d){const o=opt(s,'manual'),have=new Set(o.keys||[]),out=[];for(const k of have)if(!d.checked.has(k))out.push(cmd(o,'remove',k));for(const k of d.checked)if(!have.has(k))out.push(cmd(o,'add',k));return out}},
harnesses:{init(s){return{checked:new Set(s.options[0].keys||[])}},ui(s,d,u){const wrap=el('div','config-control');for(const h of C.view.harnesses){const l=el('label','check'),box=el('input'),text=el('span',null,h.label);box.type='checkbox';box.checked=d.checked.has(h.value);text.append(el('small',null,'Skills installed at '+h.description));box.addEventListener('change',()=>{box.checked?d.checked.add(h.value):d.checked.delete(h.value);u()});l.append(box,text);wrap.append(l)}return wrap},commands(s,d){const o=s.options[0],have=new Set(o.keys||[]),out=[];for(const k of have)if(!d.checked.has(k))out.push(cmd(o,'remove',k));for(const k of d.checked)if(!have.has(k))out.push(cmd(o,'add',k));return out}},
stacks:{init(s){return{items:s.options[0].values.map(v=>{const p=v.split(':');return [p[0],p[1],(p[2]||'').split(',').join(', ')]})}},ui(s,d,u){return listEditor(d,[{label:'Registry issue',placeholder:'240',number:true},{label:'State',choices:[['active','Active'],['suspended','Suspended'],['completed','Completed']]},{label:'Registry authorities',placeholder:'GitHub logins, comma-separated'}],'stack',u)},commands(s,d){const o=s.options[0],wanted=d.items.map(r=>r.map(x=>(x||'').trim())).filter(r=>r[0]!==''||r[2]!=='').map(r=>r[0].replace('#','')+':'+r[1]+':'+r[2].split(',').map(x=>x.trim()).filter(Boolean).join(','));return diffList(o,o.values,o.keys,wanted)}},
conditions:{fields:[{label:'Name',placeholder:'schema'},{label:'Applies when',placeholder:'a change alters the schema'}],init(s){return{items:s.options[0].values.map(v=>splitFields(v,this.fields.length))}},ui(s,d,u){return listEditor(d,this.fields,'condition',u)},commands(s,d){const o=s.options[0];return diffList(o,o.values,o.keys,rowValues(d,this.fields.length))}},
release:{fields:[{label:'Name',placeholder:'migration'},{label:'Applies when',placeholder:'a change alters the schema'},{label:'Required evidence',placeholder:'a tested rollback'}]},
inspection:{fields:[{label:'Condition',placeholder:'a change alters a public page'}]},
reviewer:{init(s){return{name:first(opt(s,'automated-reviewer')),request:first(opt(s,'automated-reviewer-request'))}},ui(s,d,u){const wrap=el('div','config-control'),name=textInput(d.name,'Automated reviewer name','None (default)'),request=textInput(d.request,'How its review is requested','For example: comment @codex review');name.addEventListener('input',()=>{d.name=name.value;u()});request.addEventListener('input',()=>{d.request=request.value;u()});wrap.append(sub('Reviewer',name),sub('Review request',request));return wrap},commands(s,d){const n=opt(s,'automated-reviewer'),r=opt(s,'automated-reviewer-request'),name=d.name.trim(),req=d.request.trim(),out=[];if(name===''&&req==='')return n.values.length?[cmd(n,'unset')]:[];if(name!==first(n))out.push(cmd(n,'set',name));if(req!==first(r))out.push(cmd(r,'set',req));return out}},
backlog:{init(s){const o=opt(s,'suggestions-backlog'),c=opt(s,'suggestions-category'),v=first(o);return{mode:v===''?'':v==='none'?'none':v==='discussions'?'discussions':'issue',number:v.startsWith('#')?v.slice(1):'',items:c.values.map(x=>splitFields(x,2))}},ui(s,d,u){const o=opt(s,'suggestions-backlog'),wrap=el('div','config-control'),sel=selectInput([['','Default: '+o.default],['issue','A specific issue'],['none','None; keep them in the review record'],['discussions','GitHub Discussions, in existing categories']],d.mode,s.label),num=textInput(d.number,'Suggestions issue number','Issue number, for example 24'),note=el('p','subtle','Categories are created in the repository\u2019s GitHub settings. Garage names each by its slug and never creates one or checks that it exists.'),list=el('div');num.type='number';num.min='1';function show(){num.hidden=d.mode!=='issue';note.hidden=d.mode!=='discussions';list.replaceChildren();if(d.mode==='discussions')list.append(listEditor(d,[{label:'Category slug',placeholder:'engineering-suggestions'},{label:'Applies when',placeholder:'a non-blocking improvement noticed in review'}],'category',u))}sel.addEventListener('change',()=>{d.mode=sel.value;show();u()});num.addEventListener('input',()=>{d.number=num.value;u()});show();wrap.append(sel,num,note,list);return wrap},commands(s,d){const o=opt(s,'suggestions-backlog'),c=opt(s,'suggestions-category'),saved=first(o);if(d.mode==='')return saved?[cmd(o,'unset')]:[];if(d.mode==='discussions'){const out=[];if(saved!=='discussions')out.push(cmd(o,'set','discussions'));const kept=saved==='discussions'?c.values:[];out.push(...diffList(c,kept,c.keys,rowValues(d,2)));return out}const v=d.mode==='none'?'none':'#'+d.number.trim().replace('#','');return v!==saved?[cmd(o,'set',v)]:[]}},
retired:{init(){return{remove:false}},ui(s,d,u){const l=el('label','check'),box=el('input');box.type='checkbox';box.checked=d.remove;l.append(box,el('span',null,'Remove this retired setting ('+s.options[0].values.join(', ')+')'));box.addEventListener('change',()=>{d.remove=box.checked;u()});return l},commands(s,d){return d.remove?[cmd(s.options[0],'unset')]:[]}},
generic:{init(s){return{values:s.options.map(o=>o.kind==='list'?o.values.join('\n'):first(o))}},ui(s,d,u){const wrap=el('div','config-control');s.options.forEach((o,i)=>{if(o.kind==='retired')return;const input=o.kind==='list'?el('textarea'):textInput(d.values[i],o.name,o.format);if(o.kind==='list'){input.rows=3;input.value=d.values[i];input.placeholder=o.format+', one per line'}input.addEventListener('input',()=>{d.values[i]=input.value;u()});wrap.append(sub(o.name+' ('+o.format+')',input))});return wrap},commands(s,d){const out=[];s.options.forEach((o,i)=>{if(o.kind==='list'){out.push(...diffList(o,o.values,o.keys||o.values,d.values[i].split('\n').map(x=>x.trim()).filter(Boolean)))}else if(o.kind==='value'){const v=d.values[i].trim();if(v===''&&!o.required){if(o.values.length)out.push(cmd(o,'unset'))}else if(v!==first(o))out.push(cmd(o,'set',v))}});return out}}};
for(const k of ['release','inspection'])Object.assign(kinds[k],{init:kinds.conditions.init,ui:kinds.conditions.ui,commands:kinds.conditions.commands});
const settingKinds={'project.integration_branch':'branch','project.release_branch':'branch','project.discovery':'discovery','project.small_corrections':'small','project.authorities.workflow_owner':'authority','project.authorities.change_acceptor':'authority','project.authorities.product_intent_acceptor':'authority','project.authorities.small_correction_classifier':'authority','project.guidance#manual':'manuals','tooling.skill_targets':'harnesses','project.stacks':'stacks','project.pr_review_triggers':'conditions','project.release_conditions':'release','project.user_facing_inspection':'inspection','project.automated_reviewer':'reviewer','project.suggestions_backlog':'backlog','project.guidance#conditional-guidance':'retired'};
function kindOf(s){return kinds[settingKinds[s.id]||'generic']}
function draftOf(s){if(!C.drafts.has(s.id))C.drafts.set(s.id,kindOf(s).init(s));return C.drafts.get(s.id)}
function allCommands(){const list=[];for(const c of C.commands.values())list.push(...c);return list.sort((a,b)=>a.order-b.order||a.rank-b.rank).map(({order,rank,...c})=>c)}
function badge(s){const b=el('span','state-badge');if(C.commands.has(s.id)){b.classList.add('pending');b.textContent='Changed'}else if(s.configured){b.classList.add('configured');b.textContent='Configured'}else b.textContent='Default';return b}
function visible(s){return settingKinds[s.id]!=='retired'||s.options[0].values.length>0}
function renderRow(s){const row=el('div','config-row'),text=el('div'),k=kindOf(s),d=draftOf(s),editable=C.view.editable||settingKinds[s.id]==='retired';row.dataset.setting=s.id;text.append(el('h3',null,s.label),el('p','desc',s.description));if(s.id==='project.small_corrections')text.append(el('p','summary','Enabling them also needs a small-correction classifier under Human authorities.'));const control=el('div','config-control');const b=badge(s);control.append(k.ui.call(k,s,d,()=>changed(s)));if(!editable)control.querySelectorAll('input,select,textarea,button').forEach(x=>x.disabled=true);row.append(text,control,b);return row}
function changed(s){const c=kindOf(s).commands.call(kindOf(s),s,draftOf(s));if(c.length)C.commands.set(s.id,c);else C.commands.delete(s.id);const row=rows.querySelector('[data-setting="'+CSS.escape(s.id)+'"]');if(row){row.querySelector('.state-badge').replaceWith(badge(s))}renderNav();scheduleValidate()}
function category(){return C.view.categories.find(c=>c.id===C.cat)||C.view.categories[0]}
function pendingIn(cat){return cat.settings.filter(s=>C.commands.has(s.id)).length}
function renderNav(){cats.replaceChildren();for(const cat of C.view.categories){const li=el('li'),b=button('',cat.title,()=>selectCategory(cat.id));if(cat.id===C.cat){b.setAttribute('aria-current','true');li.className='current'}const n=pendingIn(cat);if(n){const dot=el('span','nav-pending',String(n));dot.title=n+' unsaved';b.append(dot)}li.append(b);cats.append(li)}}
function selectCategory(id){C.cat=id;history.replaceState(null,'','#'+id);renderNav();renderRows();rows.scrollTop=0}
function renderRows(){const cat=category();heading.textContent=cat.heading;description.textContent=cat.description;const notes=[...new Set(cat.settings.map(s=>s.reviewNote).filter(Boolean))];document.querySelectorAll('.category-note').forEach(n=>n.remove());for(const n of notes)description.after(el('p','category-note',n));rows.replaceChildren();const list=cat.settings.filter(visible);if(!list.length)rows.append(el('p','desc','No settings in this category apply to this project.'));for(const s of list)rows.append(renderRow(s))}
function showNotice(kind,title,text){notice.className='config-notice '+kind;notice.replaceChildren(el('strong',null,title));if(text)notice.append(el('pre',null,text));notice.append(button('close','×',()=>{notice.hidden=true}));notice.lastChild.setAttribute('aria-label','Dismiss');notice.hidden=false}
function setStatus(state,label,detail){statusBox.className='config-status '+state;validity.textContent=label;const n=C.commands.size;pendingText.textContent=n?n+' unsaved change'+(n===1?'':'s'):'No unsaved changes';problems.hidden=!detail;problems.textContent=detail||'';discardButton.disabled=n===0;reviewButton.disabled=n===0||state!=='valid'}
async function postConfig(path,body){const r=await fetch(path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});let d={};try{d=await r.json()}catch(e){d={error:r.statusText||'Request failed'}}if(!r.ok){const err=new Error(d.error||'Request failed');err.changed=!!d.changed;throw err}return d}
function scheduleValidate(){clearTimeout(C.timer);setStatus('checking','Checking changes…');C.timer=setTimeout(validate,350)}
async function validate(){const seq=++C.seq,changes=allCommands();if(!changes.length){if(C.view.problem)setStatus('invalid','Configuration invalid',C.view.problem);else setStatus('valid','Configuration valid');return}try{await postConfig('config/preview',{changes:changes});if(seq===C.seq)setStatus('valid','Configuration valid')}catch(e){if(seq===C.seq)setStatus('invalid',e.changed?'Configuration file changed':'Changes not valid',e.message)}}
function discard(){C.drafts.clear();C.commands.clear();renderNav();renderRows();validate()}
function reviewMessage(nodes){reviewBody.replaceChildren(...nodes);if(!reviewDialog.open)reviewDialog.showModal()}
async function review(){const changes=allCommands();if(!changes.length)return;reviewMessage([el('p','subtle','Preparing the change preview…')]);try{const d=await postConfig('config/preview',{changes:changes});if(d.nothing){reviewMessage([el('p',null,'Nothing to change; the configuration already has these values.'),button('secondary-button','Close',()=>reviewDialog.close())]);return}const write=button('primary','Write changes',()=>save(changes,d.token)),actions=el('div','review-actions');actions.append(button('secondary-button','Cancel',()=>reviewDialog.close()),write);reviewMessage([el('strong',null,'These changes will be written to .garage/config.yaml:'),el('pre',null,d.report),el('p','subtle',C.view.note),actions]);write.focus()}catch(e){failure(e)}}
function failure(e){const actions=el('div','review-actions');if(e.changed){actions.append(button('secondary-button','Reload settings, discarding my changes',()=>{C.commands.clear();location.reload()}),button('primary','Review again',review))}else actions.append(button('secondary-button','Close',()=>reviewDialog.close()));reviewMessage([el('strong',null,e.changed?'The configuration file changed after the preview':'Nothing was written'),el('pre',null,e.message),actions])}
async function save(changes,token){reviewMessage([el('p','subtle','Writing changes…')]);try{const d=await postConfig('config/save',{changes:changes,token:token});sessionStorage.setItem('garage-config-saved',d.nothing?'Nothing to change; the configuration already has these values.':d.report);C.commands.clear();location.reload()}catch(e){failure(e)}}
async function loadConfig(){try{const r=await fetch('config');if(!r.ok)throw new Error(await r.text()||'Settings unavailable');C.view=await r.json()}catch(e){description.textContent='';showNotice('error','Settings unavailable',e.message);setStatus('invalid','Settings unavailable');return}footnote.textContent=C.view.note;branchList.replaceChildren(...C.view.branches.map(b=>{const o=el('option');o.value=b;return o}));const wanted=location.hash.slice(1);C.cat=C.view.categories.some(c=>c.id===wanted)?wanted:C.view.categories[0].id;if(C.view.problem)showNotice('error','The configuration cannot be changed until it is valid',C.view.problem);const saved=sessionStorage.getItem('garage-config-saved');if(saved!==null){sessionStorage.removeItem('garage-config-saved');showNotice('success','Saved. Updated .garage/config.yaml:',saved)}renderNav();renderRows();validate()}
discardButton.addEventListener('click',discard);reviewButton.addEventListener('click',review);document.querySelector('#review-close').addEventListener('click',()=>reviewDialog.close());
addEventListener('beforeunload',e=>{if(C.commands.size){e.preventDefault();e.returnValue=''}});
loadConfig();
</script>{{else}}<main class="dashboard"><aside class="left"><section class="card{{if .ConfigProblem}} config-error{{end}}"><div class="card-head"><h2>Project overview</h2><a class="details-button" href="configuration">View and change settings</a></div>{{if .ConfigProblem}}
{{template "config-problem" .}}
<p>If the diagnostic names an unknown field, compare the Garage version above with the output of <code>garage version</code> from the executable that validated this project.</p>
<p>Using that executable’s full path, run <code>garage config validate</code>. If it succeeds, stop this server, run <code>garage web</code> using the same path, and open the newly printed URL.</p>
{{else}}<div class="row"><strong>Integration branch</strong><span class="chip branch">{{.Config.IntegrationBranch}}</span></div><div class="row"><strong>Manuals</strong><span>{{range $i,$m:=.Config.Manuals}}{{if $i}}, {{end}}{{$m}}{{end}}</span></div><div class="row"><strong>Harnesses</strong><span class="harnesses">{{range .Config.Harnesses}}<span class="chip">{{.}}</span>{{end}}</span></div>{{end}}</section><section class="card{{if .ConfigProblem}} config-error{{end}}"><div style="display:flex;justify-content:space-between;align-items:start"><h2>Skills &amp; manuals</h2>{{if .Skills.Details}}<button class="details-button" type="button" data-drawer="skills">View details</button>{{end}}</div>{{if .ConfigProblem}}{{template "config-problem" .}}{{else if .Skills.Problem}}<p>{{.Skills.Problem}}</p>{{else}}<div class="counts"><span>Current<br><b class="badge Current">{{.Skills.Current}}</b></span><span>Stale<br><b class="badge Stale">{{.Skills.Stale}}</b></span><span>Missing<br><b class="badge Missing">{{.Skills.Missing}}</b></span><span>Collisions<br><b class="badge Collisions">{{.Skills.Collisions}}</b></span></div><div class="targets">{{range .Skills.Targets}}<div class="target"><span>{{.Harness}}</span><span class="badge {{.State}}">{{.State}}</span></div>{{end}}{{if .Skills.Other}}<div class="target"><span>Additional states</span><span class="badge Other">{{.Skills.Other}}</span></div>{{end}}</div>{{end}}</section><section class="card workflow"><h2>Workflow status</h2><form id="workflow-form" class="lookup"><input id="workflow-number" inputmode="numeric" placeholder="#165" aria-label="Issue or pull request number"><button class="primary">Look up</button></form><div id="workflow-result" class="workflow-result"><p class="subtle">Look up an issue or pull request for recorded GitHub facts and suggested next actions.</p></div></section></aside><section class="card activity"><div class="activity-head"><div><h2>Recorded activity</h2><p class="subtle">Local Garage events — not live agent execution or a transcript.</p></div><button id="pause" class="pause" type="button" aria-pressed="false">Pause</button></div><div class="filters" aria-label="Activity filters"><label>Issue or PR<input id="number-filter" inputmode="numeric" placeholder="All issues"></label><label>Workflow stage<select id="type-filter"><option value="">All stages</option><option>discovery</option><option>readiness</option><option>implementation</option><option>correction</option><option>review</option><option>pr-review</option><option>finalization</option></select></label><label>Outcome<select id="outcome-filter"><option value="">All outcomes</option><option>ready</option><option>not-ready</option><option>blocked</option><option>approved</option><option>changes-required</option><option>complete</option><option>merged</option></select></label></div><p id="activity-state" class="activity-state" role="status">Loading recorded events…</p><div id="activity-list" class="activity-list" tabindex="0" aria-label="Recorded Garage events"></div><div id="activity-footer" class="activity-footer" hidden><button id="older" class="load" type="button">Load older events</button></div></section></main><footer class="foot"><span>GitHub records remain authoritative.</span><span>Local dashboard · settings changes stay on this computer</span></footer></div><dialog id="details" class="drawer" aria-labelledby="drawer-title"><div class="drawer-head"><strong id="drawer-title">Details</strong><button id="close-drawer" class="close" type="button" aria-label="Close details">×</button></div><div id="drawer-body" class="drawer-body"></div></dialog><template id="skills-details">{{range .Skills.Details}}{{.}}
{{end}}</template><script>
const list=document.querySelector('#activity-list'),state=document.querySelector('#activity-state'),footer=document.querySelector('#activity-footer'),older=document.querySelector('#older'),pause=document.querySelector('#pause'),numberFilter=document.querySelector('#number-filter'),typeFilter=document.querySelector('#type-filter'),outcomeFilter=document.querySelector('#outcome-filter'),drawer=document.querySelector('#details'),drawerTitle=document.querySelector('#drawer-title'),drawerBody=document.querySelector('#drawer-body'),workflowForm=document.querySelector('#workflow-form'),workflowNumber=document.querySelector('#workflow-number'),workflowResult=document.querySelector('#workflow-result');let paused=false,nextOffset=-1,newest='',rendered=new Set();
function external(a,label){a.target='_blank';a.rel='noopener noreferrer';a.classList.add('external');a.setAttribute('aria-label',label+' (opens in a new tab)');return a}function filters(offset){const q=new URLSearchParams();if(numberFilter.value.trim())q.set('number',numberFilter.value.trim());if(typeFilter.value)q.set('type',typeFilter.value);if(outcomeFilter.value)q.set('outcome',outcomeFilter.value);if(offset)q.set('offset',offset);return q}function key(e){return[e.time,e.kind,e.number,e.type,e.outcome,e.url].join('|')}function label(e){return e.kind==='pr'?'PR #'+e.number:'Issue #'+e.number}function stamp(v){const d=new Date(v);return Number.isNaN(d.getTime())?v:d.toLocaleString()}function date(v){const d=new Date(v);return Number.isNaN(d.getTime())?'Recorded events':d.toLocaleDateString(undefined,{weekday:'long',month:'short',day:'numeric'})}
function position(){const a=document.activeElement,r=a instanceof Element?a.closest('[data-event-key]'):null;return{top:list.scrollTop,key:r?.dataset.eventKey||'',link:a?.tagName==='A'}}function restore(p){list.scrollTop=p.top;if(!p.key)return;const r=[...list.children].find(n=>n.dataset?.eventKey===p.key),target=p.link?r?.querySelector('a'):r;target?.focus({preventScroll:true})}function render(events,append){const p=append?null:position();if(!append){list.replaceChildren();rendered=new Set()}if(!events.length&&!append){list.innerHTML='<p class="subtle" style="padding:12px 0">No recorded Garage events match these filters.</p>';return}let last='';for(const e of events){const d=date(e.time);if(d!==last){const h=document.createElement('div');h.className='date';h.textContent=d;list.append(h);last=d}const row=document.createElement('article');row.className='event';row.dataset.eventKey=key(e);const target=e.url?external(document.createElement('a'),label(e)):document.createElement('span');target.textContent=label(e);if(e.url)target.href=e.url;row.append(target);const stage=document.createElement('span');stage.className='stage';stage.textContent=e.type;row.append(stage);const outcome=document.createElement('span');outcome.className='badge '+e.outcome;outcome.textContent=e.outcome;row.append(outcome);const time=document.createElement('time');time.dateTime=e.time;time.title=stamp(e.time);time.textContent=stamp(e.time);row.append(time);list.append(row);rendered.add(key(e))}if(p)restore(p)}
async function load(o={}){const append=!!o.append,auto=!!o.auto,offset=append?nextOffset:0;if(offset<0&&append)return;try{const r=await fetch('activity?'+filters(offset));if(!r.ok)throw new Error(await r.text()||'Activity unavailable');const data=await r.json(),incoming=data.events||[];if(auto&&list.scrollTop>8&&incoming.length&&newest&&key(incoming[0])!==newest){state.textContent='New recorded events available. Return to the top or change a filter to refresh.';return}render(incoming,append);nextOffset=data.nextOffset;footer.hidden=nextOffset<0;if(incoming.length&&!append)newest=key(incoming[0]);state.className='activity-state';state.textContent=(paused?'Automatic refresh paused. ':'Refreshing every 15 seconds. ')+'Updated '+new Date().toLocaleTimeString()+'.'}catch(e){state.className='activity-state error';state.textContent='Activity unavailable: '+e.message;footer.hidden=true}}function reset(){nextOffset=-1;newest='';load()}[numberFilter,typeFilter,outcomeFilter].forEach(x=>x.addEventListener('change',reset));older.addEventListener('click',()=>load({append:true}));pause.addEventListener('click',()=>{paused=!paused;pause.setAttribute('aria-pressed',String(paused));pause.textContent=paused?'Resume':'Pause';state.textContent=paused?'Automatic refresh paused.':'Automatic refresh resumed.'});setInterval(()=>{if(!paused)load({auto:true})},15000);load();
function openDetails(title,content){drawerTitle.textContent=title;drawerBody.replaceChildren();const pre=document.createElement('pre');pre.textContent=content;drawerBody.append(pre);drawer.showModal()}document.querySelectorAll('[data-drawer]').forEach(b=>b.addEventListener('click',()=>openDetails('Skills & manuals details',document.querySelector('#skills-details').content.textContent)));document.querySelector('#close-drawer').addEventListener('click',()=>drawer.close());drawer.addEventListener('click',e=>{if(e.target===drawer)drawer.close()});
workflowForm.addEventListener('submit',async e=>{e.preventDefault();const n=workflowNumber.value.trim().replace(/^#/,'');if(!/^[1-9][0-9]*$/.test(n)){workflowResult.textContent='Enter a positive issue or pull request number.';return}workflowResult.textContent='Loading recorded status…';try{const r=await fetch('status?number='+encodeURIComponent(n));if(!r.ok)throw new Error(await r.text());const d=await r.json();workflowResult.replaceChildren();const title=document.createElement('strong');title.textContent=d.title||d.kind;workflowResult.append(title);for(const fact of d.facts||[]){const p=document.createElement('p');p.textContent=fact.label+': '+fact.text;workflowResult.append(p)}if(d.url){const a=external(document.createElement('a'),'Open '+(d.kind||'record'));a.href=d.url;a.textContent=d.url.includes('/pull/')?'Open PR':'Open issue';workflowResult.append(a)}if((d.suggestions||[]).length){const p=document.createElement('p');p.textContent='Suggestions: '+d.suggestions.map(x=>x.text).join(' ');workflowResult.append(p)}if((d.details||[]).length){const b=document.createElement('button');b.className='details-button';b.type='button';b.textContent='View evidence';b.addEventListener('click',()=>openDetails('Workflow status details',d.details.map(x=>x.label+': '+x.text).join('\n')));workflowResult.append(document.createTextNode(' '),b)}if(d.problem){const p=document.createElement('p');p.className='subtle';p.textContent='Status limitation: '+d.problem;workflowResult.append(p)}}catch(err){workflowResult.textContent='Status unavailable: '+err.message}});
</script>{{end}}</body></html>`
