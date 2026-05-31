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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientListSuccessfulWorkflowRuns(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/actions/runs":
			if r.URL.Query().Get("workflow_id") != "release.yml" {
				t.Fatalf("workflow_id query = %q, want release.yml", r.URL.Query().Get("workflow_id"))
			}
			if r.URL.Query().Get("status") != "success" {
				t.Fatalf("status query = %q, want success", r.URL.Query().Get("status"))
			}
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/actions/runs?page=2>; rel="next"`)
				fmt.Fprint(w, `{"workflow_runs":[{"commit_sha":"abcdef","status":"success","workflow_id":"release.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/1"},{"commit_sha":"ignored","status":"success","workflow_id":"other.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/ignored"},{"commit_sha":"def456","status":"failure","workflow_id":"release.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/2"}]}`)
			case "2":
				fmt.Fprint(w, `{"workflow_runs":[{"commit_sha":"123456","status":"success","workflow_id":"release.yml","html_url":"https://forgejo.example/owner/repo/actions/runs/3"}]}`)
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

	runs, err := client.ListSuccessfulWorkflowRuns("release.yml")
	if err != nil {
		t.Fatalf("ListSuccessfulWorkflowRuns() failed: %v", err)
	}
	if len(runs) != 2 || runs[0].HeadSHA == nil || *runs[0].HeadSHA != "abcdef" ||
		runs[1].HeadSHA == nil || *runs[1].HeadSHA != "123456" {
		t.Fatalf("ListSuccessfulWorkflowRuns() = %+v, want successful runs for abcdef and 123456", runs)
	}
}
