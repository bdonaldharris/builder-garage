package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prePRStackIssue() (*ghItem, *projectConfig, *stackRegistry) {
	registry := stackCurrentRegistry("acme/app", 240, 3)
	stacks := []stackConfig{{RegistryIssue: 240, State: stackActive, RegistryAuthorities: []string{"lead"}}}
	item := consumerStackItem("Add a manual, mentioning #500 without declaring a PR.", "", "", stacks,
		map[int][]ghComment{240: {currentRegistryComment(registry, "lead")}})
	item.Typename, item.Number, item.Title = "Issue", registry.Entries[1].Issue, "dependent manual"
	first := registry.Entries[0]
	item.StatusPRs[801] = ghStatusPR{Number: 801, State: "OPEN", BaseRefName: "develop", HeadRefName: first.Branch,
		Body: currentDependencyBody(240, first, "develop"), BaseRepository: "acme/app", HeadRepository: "acme/app"}
	cfg := stagingConfig()
	develop := "develop"
	cfg.Project.IntegrationBranch, cfg.Project.Stacks = &develop, &stacks
	return item, cfg, registry
}

func TestPrePRIssueStackDestinations(t *testing.T) {
	item, cfg, registry := prePRStackIssue()
	text := renderItem(t, item, cfg, 2)
	assertContains(t, text, "registered in stack #240 (active), sequence 2", "registered implementation branch: stack/issue-501",
		"registered direct prerequisite: issue #500, branch stack/issue-500", "registered prerequisite PR: #801",
		"planned initial destination: stack/issue-500", "currently permitted target: stack/issue-500",
		"eligible under verified stack routing conditions only", "status does not certify these", "early/draft PR")
	assertNotContains(t, text, "must include its required stack declaration")
	// The issue's own body references do not select another registry entry.
	item.Number = registry.Entries[0].Issue
	item.StatusPRs = nil
	assertContains(t, renderItem(t, item, cfg, 1), "sequence 1", "currently permitted target: develop")
	if refs := statusReferencesToFetch(item, "github.com", "acme/app", "develop", "main"); len(refs) != 0 {
		t.Fatalf("first pre-PR issue requested references: %v", refs)
	}
	// Merging the predecessor changes the permitted target, not the plan.
	item, cfg, _ = prePRStackIssue()
	pr := item.StatusPRs[801]
	merged := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	pr.State, pr.Merged, pr.MergedAt = "MERGED", true, &merged
	item.StatusPRs[801] = pr
	assertContains(t, renderItem(t, item, cfg, 2), "planned initial destination: stack/issue-500", "currently permitted target: develop")
}

func TestPrePRIssueStackFailuresGrantNoDestination(t *testing.T) {
	cases := map[string]struct {
		change func(*ghItem, *stackRegistry)
		want   string
	}{
		"unbound predecessor": {func(it *ghItem, r *stackRegistry) {
			r.Entries[1].DirectPrerequisite.PullRequest = nil
			it.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(r, "lead")}}
		}, "no direct-prerequisite PR"},
		"predecessor not read": {func(it *ghItem, _ *stackRegistry) { it.StatusPRs = nil }, "was not read"},
		"closed predecessor": {func(it *ghItem, _ *stackRegistry) {
			p := it.StatusPRs[801]
			p.State = "CLOSED"
			it.StatusPRs[801] = p
		}, "neither open nor merged"},
		"fork predecessor": {func(it *ghItem, _ *stackRegistry) {
			p := it.StatusPRs[801]
			p.HeadRepository = "fork/app"
			it.StatusPRs[801] = p
		}, "belongs to fork/app"},
		"bad predecessor declaration": {func(it *ghItem, _ *stackRegistry) {
			p := it.StatusPRs[801]
			p.Body = "implementation"
			it.StatusPRs[801] = p
		}, "must name exactly"},
		"wrong predecessor target": {func(it *ghItem, _ *stackRegistry) {
			p := it.StatusPRs[801]
			p.BaseRefName = "main"
			it.StatusPRs[801] = p
		}, "current permitted target"},
		"missing trust": {func(it *ghItem, _ *stackRegistry) { it.StackTrust.Fetched = false }, "not read from GitHub"},
		"untrusted local configuration": {func(it *ghItem, _ *stackRegistry) {
			it.StackConfigs[0].RegistryAuthorities = []string{"intruder"}
		}, "differ from the configuration"},
		"unauthorized registry": {func(it *ghItem, r *stackRegistry) {
			it.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(r, "intruder")}}
		}, "configured registry authority"},
		"registry wrong repository": {func(it *ghItem, r *stackRegistry) {
			r.Repository = "other/app"
			it.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(r, "lead")}}
		}, "does not match"},
		"broken registry chain": {func(it *ghItem, r *stackRegistry) {
			r.Entries[1].DirectPrerequisite.Branch = "wrong"
			it.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(r, "lead")}}
		}, "must depend directly"},
		"unreadable registry": {func(it *ghItem, _ *stackRegistry) { it.StackRegistries = nil }, "was not read"},
		"malformed registry": {func(it *ghItem, _ *stackRegistry) {
			it.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{{Body: stackRegistryMarker + "\n\n```yaml\ninvalid: [\n```", AuthorAssociation: "MEMBER", Author: &ghActor{Login: "lead"}}}}
		}, "malformed"},
		"closed issue": {func(it *ghItem, _ *stackRegistry) { it.State = "CLOSED" }, "not open"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			item, cfg, registry := prePRStackIssue()
			tc.change(item, registry)
			text := renderItem(t, item, cfg, 2)
			assertContains(t, text, "no currently eligible stack destination", tc.want)
			assertNotContains(t, text, "currently permitted target:")
		})
	}
}

func TestPrePRIssueStackMembershipBoundaries(t *testing.T) {
	for _, state := range []string{stackActive, stackSuspended, stackCompleted} {
		t.Run(state, func(t *testing.T) {
			item, cfg, _ := prePRStackIssue()
			item.StackConfigs[0].State = state
			item.StackTrust = stackTrustFor("develop", item.StackConfigs)
			if state == stackActive {
				other := stackCurrentRegistry("acme/app", 250, 3)
				item.StackConfigs = append(item.StackConfigs, stackConfig{RegistryIssue: 250, State: stackActive, RegistryAuthorities: []string{"lead"}})
				item.StackTrust = stackTrustFor("develop", item.StackConfigs)
				// An unreadable other active registry also fails closed.
				assertContains(t, renderItem(t, item, cfg, 2), "also enrolled", "unknown")
				item.StackRegistries[250] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(other, "lead")}}
				assertContains(t, renderItem(t, item, cfg, 2), "enrolled in more than one active stack")
			} else if state == stackSuspended {
				assertContains(t, renderItem(t, item, cfg, 1), "history only", "planned initial destination")
			} else {
				assertNotContains(t, renderItem(t, item, cfg, 1), "Stack enrollment and destination", "currently permitted target")
			}
			if state != stackActive && len(stackPRReferencesToFetch(item, "github.com", "acme/app", "develop", "main")) != 0 {
				t.Fatal("historical enrollment requested predecessor reads")
			}
		})
	}
	item, cfg, _ := prePRStackIssue()
	item.Number = 999 // no enrollment: retain ordinary issue output
	ordinary := renderItem(t, item, cfg, 1)
	assertNotContains(t, ordinary, "Stack enrollment and destination")
	item.StackConfigs = nil
	if withoutStacks := renderItem(t, item, cfg, 1); ordinary != withoutStacks {
		t.Fatalf("non-stack issue output changed:\n%s\nwithout stacks:\n%s", ordinary, withoutStacks)
	}
}

func TestPrePRIssueCannotSkipAnUnboundAncestor(t *testing.T) {
	item, cfg, registry := prePRStackIssue()
	item.Number = registry.Entries[2].Issue
	registry.Entries[1].DirectPrerequisite.PullRequest = nil
	item.StackRegistries[240] = stackRegistryRead{Fetched: true, Comments: []ghComment{currentRegistryComment(registry, "lead")}}
	assertContains(t, renderItem(t, item, cfg, 2), "registry entry #501 has no direct-prerequisite PR")
	assertNotContains(t, renderItem(t, item, cfg, 2), "currently permitted target:")
}

func TestPrePRIssueStatusUsesAtMostTwoQueries(t *testing.T) {
	for _, scenario := range []struct {
		sequence int
		failRead bool
	}{{1, false}, {2, false}, {3, false}, {3, true}} {
		t.Run(fmt.Sprintf("sequence-%d/failure-%v", scenario.sequence, scenario.failRead), func(t *testing.T) {
			sequence := scenario.sequence
			dir := newGitRepo(t, "https://github.com/acme/app.git")
			isolateUserCache(t)
			config := strings.Replace(validConfigYAML, "project:\n", "project:\n  integration_branch: develop\n  stacks:\n    - registry_issue: 240\n      state: active\n      registry_authorities: [lead]\n", 1)
			writeFile(t, filepath.Join(dir, ".garage", "config.yaml"), config)
			registry := stackCurrentRegistry("acme/app", 240, 3)
			comment := currentRegistryComment(registry, "lead")
			file := func(text string) map[string]any {
				return map[string]any{"file": map[string]any{"object": map[string]any{"text": text}}}
			}
			empty := map[string]any{"totalCount": 0, "nodes": []any{}}
			primary, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{
				"defaultBranchRef":    map[string]any{"name": "main", "stackConfig": file("schema_version: 2\nproject:\n  integration_branch: develop\n")},
				"stackIntegrationRef": map[string]any{"target": file(config)},
				"stackRegistry0":      map[string]any{"__typename": "Issue", "comments": map[string]any{"nodes": []any{map[string]any{"url": comment.URL, "body": comment.Body, "authorAssociation": "MEMBER", "author": map[string]any{"login": "lead"}}}}},
				"issueOrPullRequest":  map[string]any{"__typename": "Issue", "number": registry.Entries[sequence-1].Issue, "title": "before implementation", "state": "OPEN", "body": "No PR exists", "comments": empty, "timelineItems": empty},
			}}})
			var calls []string
			gh := func(_ context.Context, args ...string) ([]byte, []byte, error) {
				joined := strings.Join(args, " ")
				calls = append(calls, joined)
				if len(calls) == 1 {
					return primary, nil, nil
				}
				if scenario.failRead {
					return nil, nil, fmt.Errorf("predecessor read unavailable")
				}
				fields := map[string]any{}
				for i, arg := range args {
					if i == 0 || args[i-1] != "-F" || !strings.HasPrefix(arg, "n") {
						continue
					}
					alias, value, _ := strings.Cut(arg, "=")
					for j := 0; j < sequence-1; j++ {
						if value != fmt.Sprint(801+j) {
							continue
						}
						entry := registry.Entries[j]
						fields["i"+strings.TrimPrefix(alias, "n")] = map[string]any{"__typename": "PullRequest", "number": 801 + j, "state": "OPEN", "body": currentDependencyBody(240, entry, entry.DirectPrerequisite.Branch), "baseRefName": entry.DirectPrerequisite.Branch, "headRefName": entry.Branch, "baseRepository": map[string]any{"nameWithOwner": "acme/app"}, "headRepository": map[string]any{"nameWithOwner": "acme/app"}}
					}
				}
				followup, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": fields}})
				return followup, nil, nil
			}
			var out strings.Builder
			if err := runStatus(context.Background(), registry.Entries[sequence-1].Issue, statusTestEnv(t, dir, gh), &out); err != nil {
				t.Fatal(err)
			}
			want := 2
			if sequence == 1 {
				want = 1
			}
			if len(calls) != want {
				t.Fatalf("reads = %d, want %d", len(calls), want)
			}
			if scenario.failRead {
				assertContains(t, out.String(), "no currently eligible stack destination", "was not read")
				assertNotContains(t, out.String(), "currently permitted target:")
			} else {
				assertContains(t, out.String(), "currently permitted target: "+registry.Entries[sequence-1].DirectPrerequisite.Branch)
			}
			assertContains(t, calls[0], "stackRegistry0", "includeStacks=true")
		})
	}
}
