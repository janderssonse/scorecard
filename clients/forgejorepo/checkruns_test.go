// Copyright 2026 OpenSSF Scorecard Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package forgejorepo

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ossf/scorecard/v5/clients"
)

func TestClientListCheckRunsForRef(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/actions/runs":
			if r.URL.Query().Get("head_sha") != "abc123" {
				t.Fatalf("head_sha query = %q, want abc123", r.URL.Query().Get("head_sha"))
			}
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/actions/runs?page=2>; rel="next"`)
				fmt.Fprint(w, `{"workflow_runs":[{"commit_sha":"abc123","status":"success","workflow_id":"test.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/1"},{"commit_sha":"abc123","status":"failure","workflow_id":"lint.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/2"},{"commit_sha":"def456","status":"success","workflow_id":"test.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/3"}]}`)
			case "2":
				fmt.Fprint(w, `{"workflow_runs":[{"commit_sha":"abc123","status":"success","workflow_id":"test.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/4"}]}`)
			default:
				t.Fatalf("actions page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := &Client{
		ctx:           t.Context(),
		apiHTTPClient: server.Client(),
		repourl: &Repo{
			scheme: "http",
			host:   strings.TrimPrefix(server.URL, "http://"),
			owner:  "owner",
			repo:   "repo",
		},
	}

	runs, err := client.ListCheckRunsForRef("abc123")
	if err != nil {
		t.Fatalf("ListCheckRunsForRef() failed: %v", err)
	}
	if len(runs) != 3 {
		t.Fatalf("ListCheckRunsForRef() length = %d, want 3", len(runs))
	}
	if runs[0].Status != "completed" || runs[0].Conclusion != "success" || runs[0].App.Slug != forgejoActionsSlug {
		t.Fatalf("ListCheckRunsForRef()[0] = %+v, want successful Forgejo Actions run", runs[0])
	}
	if runs[1].Status != "completed" || runs[1].Conclusion != "failure" {
		t.Fatalf("ListCheckRunsForRef()[1] = %+v, want failed completed run", runs[1])
	}
	if runs[2].Status != "completed" || runs[2].Conclusion != "success" {
		t.Fatalf("ListCheckRunsForRef()[2] = %+v, want paginated successful run", runs[2])
	}
}

func TestClientCIEndpointsUnauthorizedIsUnsupported(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	client := &Client{
		ctx:           t.Context(),
		apiHTTPClient: server.Client(),
		repourl: &Repo{
			scheme: "http",
			host:   strings.TrimPrefix(server.URL, "http://"),
			owner:  "owner",
			repo:   "repo",
		},
	}

	checkRuns, err := client.ListCheckRunsForRef("abc123")
	if !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListCheckRunsForRef() error = %v, want ErrUnsupportedFeature", err)
	}
	if checkRuns != nil {
		t.Fatalf("ListCheckRunsForRef() = %v, want nil", checkRuns)
	}

	statuses, err := client.ListStatuses("abc123")
	if !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListStatuses() error = %v, want ErrUnsupportedFeature", err)
	}
	if statuses != nil {
		t.Fatalf("ListStatuses() = %v, want nil", statuses)
	}

	workflowRuns, err := client.ListSuccessfulWorkflowRuns("release.yml")
	if !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListSuccessfulWorkflowRuns() error = %v, want ErrUnsupportedFeature", err)
	}
	if workflowRuns != nil {
		t.Fatalf("ListSuccessfulWorkflowRuns() = %v, want nil", workflowRuns)
	}
}

func TestForgejoActionStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		status         string
		wantStatus     string
		wantConclusion string
	}{
		{name: "success", status: "success", wantStatus: "completed", wantConclusion: "success"},
		{name: "blocked", status: "blocked", wantStatus: "completed", wantConclusion: "action_required"},
		{name: "pending", status: "pending", wantStatus: "queued"},
		{name: "requested", status: "requested", wantStatus: "queued"},
		{name: "running", status: "running", wantStatus: "in_progress"},
		{name: "unknown", status: "custom", wantStatus: "custom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotStatus, gotConclusion := forgejoActionStatus(tt.status)
			if gotStatus != tt.wantStatus || gotConclusion != tt.wantConclusion {
				t.Fatalf("forgejoActionStatus(%q) = %q, %q; want %q, %q",
					tt.status, gotStatus, gotConclusion, tt.wantStatus, tt.wantConclusion)
			}
		})
	}
}
