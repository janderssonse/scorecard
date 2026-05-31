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

func TestClientListReleases(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/releases":
			fmt.Fprint(w, `[{"tag_name":"v1.0.0","html_url":"https://forgejo.example/owner/repo/releases/tag/v1.0.0","target_commitish":"main","assets":[{"name":"artifact.tar.gz.asc","browser_download_url":"https://forgejo.example/owner/repo/releases/download/v1.0.0/artifact.tar.gz.asc"}]}]`)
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

	releases, err := client.ListReleases()
	if err != nil {
		t.Fatalf("ListReleases() failed: %v", err)
	}
	if len(releases) != 1 {
		t.Fatalf("ListReleases() length = %d, want 1", len(releases))
	}
	if releases[0].TagName != "v1.0.0" || releases[0].TargetCommitish != "main" {
		t.Fatalf("ListReleases()[0] = %+v, want v1.0.0 on main", releases[0])
	}
	if len(releases[0].Assets) != 1 || releases[0].Assets[0].Name != "artifact.tar.gz.asc" {
		t.Fatalf("ListReleases()[0].Assets = %+v, want signature asset", releases[0].Assets)
	}
}

func TestClientListReleasesUsesDefaultBranchForEmptyTarget(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo":
			fmt.Fprint(w, `{"default_branch":"forgejo"}`)
		case "/api/v1/repos/owner/repo/releases":
			fmt.Fprint(w, `[{"tag_name":"v1.0.0","html_url":"https://forgejo.example/owner/repo/releases/tag/v1.0.0","target_commitish":""}]`)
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

	releases, err := client.ListReleases()
	if err != nil {
		t.Fatalf("ListReleases() failed: %v", err)
	}
	if len(releases) != 1 {
		t.Fatalf("ListReleases() length = %d, want 1", len(releases))
	}
	if releases[0].TargetCommitish != "forgejo" {
		t.Fatalf("TargetCommitish = %q, want forgejo", releases[0].TargetCommitish)
	}
}

func TestClientListReleasesTreatsNotFoundAsEmpty(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.NotFoundHandler())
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

	releases, err := client.ListReleases()
	if err != nil {
		t.Fatalf("ListReleases() failed: %v", err)
	}
	if len(releases) != 0 {
		t.Fatalf("ListReleases() length = %d, want 0", len(releases))
	}
}
