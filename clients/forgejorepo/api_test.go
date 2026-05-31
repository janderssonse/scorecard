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
	"net/url"
	"strings"
	"testing"
)

func TestClientAPIURLIncludesConfiguredHostPath(t *testing.T) {
	t.Parallel()

	client := &Client{
		repourl: &Repo{
			scheme: "https",
			host:   "forgejo.example/git",
			owner:  "owner",
			repo:   "repo",
		},
	}
	query := url.Values{}
	query.Set("page", "2")

	got, err := client.apiURL(client.repoAPIPath("branches/main"), query)
	if err != nil {
		t.Fatalf("apiURL() failed: %v", err)
	}
	if want := "https://forgejo.example/git/api/v1/repos/owner/repo/branches/main?page=2"; got != want {
		t.Fatalf("apiURL() = %q, want %q", got, want)
	}
}

func TestClientGetJSONSendsForgejoHeaders(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "forgejo-token")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Fatalf("Accept header = %q, want application/json", got)
		}
		if got := r.Header.Get("Authorization"); got != "token forgejo-token" {
			t.Fatalf("Authorization header = %q, want Forgejo token", got)
		}
		if got := r.URL.Path; got != "/api/v1/repos/owner/repo" {
			t.Fatalf("request path = %q, want repo API path", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"default_branch":"main"}`)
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

	var info forgejoRepoInfo
	if err := client.getJSON(client.repoAPIPath(""), nil, &info); err != nil {
		t.Fatalf("getJSON() failed: %v", err)
	}
	if info.DefaultBranch != "main" {
		t.Fatalf("DefaultBranch = %q, want main", info.DefaultBranch)
	}
}
