package cli

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// The pr46 fixture's head; its author is set by each test.
const acceptanceHead = "e2af732b6e65658c6d60ed3611d104b581e3befb"

const earlierHead = "1111111111111111111111111111111111111111"

// acceptanceBody returns a maintainer-acceptance record with the given YAML
// lines, followed by the disclosure an agent-posted record carries.
func acceptanceBody(yamlLines ...string) string {
	return "[MAINTAINER — ACCEPTANCE]\n\n```yaml\n" + strings.Join(yamlLines, "\n") +
		"\n```\n\nPosted on behalf of the accepting human following their authorization.\n"
}

func validAcceptanceLines(overrides map[string]string) []string {
	fields := []struct{ key, value string }{
		{"garage_acceptance", "1"},
		{"pull_request", "46"},
		{"head", acceptanceHead},
		{"accepted_by", "maintainer"},
		{"acceptance", "accepted"},
		{"recorded_by", "human"},
	}
	var lines []string
	for _, f := range fields {
		value, ok := overrides[f.key]
		if !ok {
			value = f.value
		}
		if value == "<omit>" {
			continue
		}
		lines = append(lines, f.key+": "+value)
	}
	return lines
}

type acceptanceComment struct {
	body        string
	login       string
	typename    string
	association string
	edited      bool
}

// acceptanceFixture returns pr46 authored by prAuthor ("" for a deleted
// account), with the comments appended to its conversation and its
// approving reviews removed.
func acceptanceFixture(t *testing.T, prAuthor string, comments ...acceptanceComment) []byte {
	t.Helper()
	return editFixture(t, "pr46", func(item map[string]any) {
		if prAuthor != "" {
			item["author"] = map[string]any{"login": prAuthor, "__typename": "User"}
		}
		if reviews, ok := item["reviews"].(map[string]any); ok {
			reviews["nodes"] = []any{}
		}
		c := item["comments"].(map[string]any)
		nodes := c["nodes"].([]any)
		for i, ac := range comments {
			typename := ac.typename
			if typename == "" {
				typename = "User"
			}
			association := ac.association
			if association == "" {
				association = "OWNER"
			}
			node := map[string]any{
				"url":               fmt.Sprintf("https://github.com/o/r/pull/46#issuecomment-9%d", i),
				"body":              ac.body,
				"createdAt":         "2026-11-13T12:40:00Z",
				"lastEditedAt":      nil,
				"authorAssociation": association,
				"author":            map[string]any{"login": ac.login, "__typename": typename},
			}
			if ac.edited {
				node["lastEditedAt"] = "2026-11-13T12:45:00Z"
			}
			nodes = append(nodes, node)
		}
		c["nodes"] = nodes
		c["totalCount"] = len(nodes)
	})
}

func TestStatusQueryReadsThePullRequestAuthor(t *testing.T) {
	pr := statusQuery[strings.Index(statusQuery, "... on PullRequest {"):]
	if !strings.Contains(pr, "author { login __typename }") {
		t.Fatal("the primary query does not read the pull request's author")
	}
}

func TestMaintainerAcceptanceForTheHead(t *testing.T) {
	data := acceptanceFixture(t, "maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(nil)...), login: "maintainer"})
	text := reportText(t, data, testConfig())
	assertContains(t, text,
		"[GitHub, checked]       maintainer-acceptance record accepting the head, posted by the pull request author maintainer as accepted_by: https://github.com/o/r/pull/46#issuecomment-90",
		"[GitHub, asserted]        recorded by maintainer, the accepting human",
		"[information only]        not a GitHub approving review, and it satisfies no branch-protection approval requirement",
	)
	assertNotContains(t, text, "NOT EVIDENCED", "NOT EVIDENCE:")
}

func TestMaintainerAcceptanceRecordedByAnAgent(t *testing.T) {
	data := acceptanceFixture(t, "Maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"recorded_by": "agent_on_behalf"})...), login: "maintainer"})
	text := reportText(t, data, testConfig())
	assertContains(t, text,
		"[GitHub, checked]       maintainer-acceptance record accepting the head",
		"[GitHub, asserted]        recorded by an agent on maintainer's behalf, following their explicit acceptance; status does not verify that authorization",
	)
	assertNotContains(t, text, "NOT EVIDENCED")
}

func TestMaintainerAcceptanceOfAnEarlierCommit(t *testing.T) {
	data := acceptanceFixture(t, "maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"head": earlierHead})...), login: "maintainer"})
	text := reportText(t, data, testConfig())
	assertContains(t, text,
		"maintainer-acceptance record accepting earlier commit 1111111, not the head",
		"human acceptance by the change acceptor (maintainer): NOT EVIDENCED (no approving GitHub review, and no valid maintainer-acceptance record for the head",
	)
}

func TestMaintainerAcceptanceEditedIsFlagged(t *testing.T) {
	data := acceptanceFixture(t, "maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(nil)...), login: "maintainer", edited: true})
	text := reportText(t, data, testConfig())
	assertContains(t, text,
		"maintainer-acceptance record accepting the head",
		"[GitHub, checked]         edited after posting, last at 2026-11-13T12:45:00Z",
	)
}

func TestMaintainerAcceptanceRejections(t *testing.T) {
	valid := acceptanceBody(validAcceptanceLines(nil)...)
	cases := []struct {
		name     string
		prAuthor string
		comment  acceptanceComment
		reason   string
	}{
		{"no YAML block", "maintainer", acceptanceComment{body: "[MAINTAINER — ACCEPTANCE]\n\nAccepted.", login: "maintainer"}, "it has no fenced YAML block"},
		{"malformed YAML", "maintainer", acceptanceComment{body: acceptanceBody("garage_acceptance: [1"), login: "maintainer"}, "its block is not valid"},
		{"unknown field", "maintainer", acceptanceComment{body: acceptanceBody(append(validAcceptanceLines(nil), "approved: true")...), login: "maintainer"}, "its block is not valid"},
		{"wrong version", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"garage_acceptance": "2"})...), login: "maintainer"}, "garage_acceptance is 2, not 1"},
		{"missing pull_request", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"pull_request": "<omit>"})...), login: "maintainer"}, "pull_request is missing"},
		{"other pull request", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"pull_request": "45"})...), login: "maintainer"}, "it names pull request #45, not #46"},
		{"short head", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"head": "e2af732"})...), login: "maintainer"}, "head is not a full commit SHA"},
		{"missing accepted_by", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"accepted_by": "<omit>"})...), login: "maintainer"}, "accepted_by is missing"},
		{"not accepted", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"acceptance": "withdrawn"})...), login: "maintainer"}, `acceptance "withdrawn" is not accepted`},
		{"bad recorded_by", "maintainer", acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"recorded_by": "agent"})...), login: "maintainer"}, `recorded_by "agent" is not human or agent_on_behalf`},
		{"uncounted association", "maintainer", acceptanceComment{body: valid, login: "maintainer", association: "CONTRIBUTOR"}, "its author's association CONTRIBUTOR does not count"},
		{"bot poster", "maintainer", acceptanceComment{body: valid, login: "maintainer", typename: "Bot"}, "it was posted by a bot account"},
		{"poster is not accepted_by", "maintainer", acceptanceComment{body: valid, login: "other"}, "it was posted by other, not by accepted_by maintainer"},
		{"accepted_by is not the PR author", "other", acceptanceComment{body: valid, login: "maintainer"}, "accepted_by maintainer is not the pull request author other"},
		{"unknown PR author", "", acceptanceComment{body: valid, login: "maintainer"}, "the pull request author is unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := reportText(t, acceptanceFixture(t, tc.prAuthor, tc.comment), testConfig())
			assertContains(t, text,
				"[GitHub, checked]       maintainer-acceptance record NOT EVIDENCE: "+tc.reason,
				"human acceptance by the change acceptor (maintainer): NOT EVIDENCED",
			)
		})
	}
}

// D2: an unstructured acceptance comment is not recognized, and a marker
// that is not the first line is not a record.
func TestUnstructuredAcceptanceIsNotRecognized(t *testing.T) {
	data := acceptanceFixture(t, "maintainer",
		acceptanceComment{body: "Maintainer acceptance (sole maintainer): accepted for merge at e2af732.", login: "maintainer"},
		acceptanceComment{body: "Accepted.\n\n" + acceptanceBody(validAcceptanceLines(nil)...), login: "maintainer"},
	)
	text := reportText(t, data, testConfig())
	assertContains(t, text, "human acceptance by the change acceptor (maintainer): NOT EVIDENCED")
	assertNotContains(t, text, "maintainer-acceptance record accepting", "maintainer-acceptance record NOT EVIDENCE:")
}

// The marker is never a workflow record, so workflow-record reporting is
// unchanged by its presence.
func TestMaintainerAcceptanceIsNotAWorkflowRecord(t *testing.T) {
	if _, _, ok := workflowMarker(acceptanceBody(validAcceptanceLines(nil)...)); ok {
		t.Fatal("the maintainer-acceptance marker was read as a workflow marker")
	}
	before := reportText(t, acceptanceFixture(t, "maintainer"), testConfig())
	after := reportText(t, acceptanceFixture(t, "maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(nil)...), login: "maintainer"}), testConfig())
	strip := func(text string) string {
		var kept []string
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "maintainer-acceptance") || strings.Contains(line, "human acceptance") ||
				strings.Contains(line, "approving review, and it satisfies") || strings.Contains(line, "recorded by maintainer") ||
				strings.Contains(line, "the change acceptor's approval") || strings.Contains(line, "Next eligible") ||
				strings.Contains(line, "none: the pull request") {
				continue
			}
			kept = append(kept, line)
		}
		return strings.Join(kept, "\n")
	}
	if strip(before) != strip(after) {
		t.Errorf("a maintainer-acceptance record changed other status output:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// Approving GitHub reviews keep their existing reporting beside a record.
func TestApprovingReviewReportingIsUnchanged(t *testing.T) {
	data := editFixture(t, "pr46", func(item map[string]any) {
		item["reviews"] = map[string]any{"nodes": []any{map[string]any{
			"state": "APPROVED", "submittedAt": "2026-11-13T12:00:00Z", "url": "https://github.com/o/r/pull/46#pullrequestreview-1",
			"authorAssociation": "MEMBER", "author": map[string]any{"login": "reviewer", "__typename": "User"},
			"commit": map[string]any{"oid": acceptanceHead}, "comments": map[string]any{"totalCount": 0},
		}}}
	})
	text := reportText(t, data, testConfig())
	assertContains(t, text, "[GitHub, checked]       approving GitHub review by reviewer on the head: https://github.com/o/r/pull/46#pullrequestreview-1")
	assertNotContains(t, text, "NOT EVIDENCED", "maintainer-acceptance record accepting", "maintainer-acceptance record NOT EVIDENCE:")
}

// The dashboard's status view carries the same acceptance lines, with the
// same labels, as the CLI report.
func TestWebStatusSummaryReportsMaintainerAcceptance(t *testing.T) {
	fixture := acceptanceFixture(t, "maintainer",
		acceptanceComment{body: acceptanceBody(validAcceptanceLines(map[string]string{"recorded_by": "agent_on_behalf"})...), login: "maintainer"})
	project := newGitRepo(t, "https://github.com/o/r.git")
	isolateUserCache(t)
	s := webServer{projectDir: project, env: webEnv{Status: statusTestEnv(t, project, fixtureGH(t, fixture))}}

	got := s.statusSummary(context.Background(), 46)
	if got.Problem != "" {
		t.Fatalf("status unavailable: %s", got.Problem)
	}
	want := map[string]string{
		"maintainer-acceptance record accepting the head, posted by the pull request author maintainer as accepted_by: https://github.com/o/r/pull/46#issuecomment-90": labelChecked,
		"  recorded by an agent on maintainer's behalf, following their explicit acceptance; status does not verify that authorization":                                labelAsserted,
	}
	for _, d := range got.Details {
		if label, ok := want[d.Text]; ok {
			if d.Label != label {
				t.Errorf("%q is labelled %q, want %q", d.Text, d.Label, label)
			}
			delete(want, d.Text)
		}
		if strings.Contains(d.Text, "NOT EVIDENCED") {
			t.Errorf("the dashboard reports acceptance as not evidenced: %q", d.Text)
		}
	}
	for text := range want {
		t.Errorf("the dashboard status view is missing %q", text)
	}
}
