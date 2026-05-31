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

func TestClientListStatuses(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/commits/abc123/statuses":
			if r.URL.Query().Get("limit") != fmt.Sprint(forgejoPageSize) {
				t.Fatalf("limit query = %q, want %d", r.URL.Query().Get("limit"), forgejoPageSize)
			}
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/commits/abc123/statuses?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"status":"success","context":"ci/test","url":"https://forgejo.example/api/status/1","target_url":"https://forgejo.example/status/1"}]`)
			case "2":
				fmt.Fprint(w, `[{"status":"success","context":"lint","url":"https://forgejo.example/api/status/2","target_url":"https://forgejo.example/status/2"}]`)
			default:
				t.Fatalf("statuses page query = %q, want 1 or 2", r.URL.Query().Get("page"))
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

	statuses, err := client.ListStatuses("abc123")
	if err != nil {
		t.Fatalf("ListStatuses() failed: %v", err)
	}
	if len(statuses) != 2 || statuses[0].State != "success" || statuses[0].Context != "ci/test" ||
		statuses[1].Context != "lint" {
		t.Fatalf("ListStatuses() = %+v, want paginated success statuses", statuses)
	}
}
