// Copyright 2025 OpenSSF Scorecard Authors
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

package org

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseOrgName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{"http://github.com/owner", "owner"},
		{"https://github.com/owner", "owner"},
		{"github.com/owner", "owner"},
		{"owner", "owner"},
		{"codeberg.org/owner", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := parseOrgName(c.in); got != c.want {
			t.Fatalf("parseOrgName(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}

func TestParseForgejoOrgName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in        string
		wantHost  string
		wantOwner string
		wantOK    bool
	}{
		{in: "codeberg.org/Codeberg", wantHost: "codeberg.org", wantOwner: "Codeberg", wantOK: true},
		{in: "https://codeberg.org/Codeberg", wantHost: "codeberg.org", wantOwner: "Codeberg", wantOK: true},
		{in: "codeberg.org/Codeberg/Community", wantOK: false},
		{in: "github.com/ossf", wantOK: false},
		{in: "ossf", wantOK: false},
	}
	for _, c := range cases {
		got, ok := parseForgejoOrgName(c.in)
		if ok != c.wantOK {
			t.Fatalf("parseForgejoOrgName(%q) ok = %t; want %t", c.in, ok, c.wantOK)
		}
		if !ok {
			continue
		}
		if got.host != c.wantHost || got.owner != c.wantOwner {
			t.Fatalf("parseForgejoOrgName(%q) = %+v; want host %q owner %q", c.in, got, c.wantHost, c.wantOwner)
		}
	}
}

func TestParseForgejoOrgNameConfiguredHostPath(t *testing.T) {
	t.Setenv("FORGEJO_HOST", "http://forgejo.example/git")

	got, ok := parseForgejoOrgName("forgejo.example/git/owner")
	if !ok {
		t.Fatalf("parseForgejoOrgName() ok = false, want true")
	}
	if got.scheme != "http" || got.host != "forgejo.example/git" || got.owner != "owner" {
		t.Fatalf("parseForgejoOrgName() = %+v, want configured host path and owner", got)
	}

	apiURL, err := forgejoAPIURL(got, "/api/v1/orgs/owner/repos", nil)
	if err != nil {
		t.Fatalf("forgejoAPIURL() failed: %v", err)
	}
	if apiURL != "http://forgejo.example/git/api/v1/orgs/owner/repos" {
		t.Fatalf("forgejoAPIURL() = %q, want configured http URL", apiURL)
	}
}

func TestParseForgejoOrgNameConfiguredHostPathBoundary(t *testing.T) {
	t.Setenv("FORGEJO_HOST", "http://forgejo.example/git")

	if got, ok := parseForgejoOrgName("forgejo.example/gitlab"); ok {
		t.Fatalf("parseForgejoOrgName() = %+v, want no match for partial path prefix", got)
	}
}

func TestListOrgReposForgejoOrgAndArchived(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "token token" {
			http.Error(w, "unexpected authorization header", http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v1/orgs/owner/repos" {
			t.Fatalf("path = %q, want /api/v1/orgs/owner/repos", r.URL.Path)
		}
		if r.URL.Query().Get("limit") != "50" || r.URL.Query().Get("page") != "1" {
			t.Fatalf("query = %q, want limit=50&page=1", r.URL.RawQuery)
		}
		fmt.Fprint(w, `[
			{"html_url":"https://codeberg.example/owner/archived","archived":true},
			{"html_url":"https://codeberg.example/owner/repo","archived":false},
			{"name":"fallback","archived":false}
		]`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("FORGEJO_HOST", srv.URL)

	repos, err := ListOrgRepos(context.Background(), srv.URL+"/owner", nil)
	if err != nil {
		t.Fatalf("ListOrgRepos returned error: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d: %v", len(repos), repos)
	}
	if repos[0] != "https://codeberg.example/owner/repo" {
		t.Fatalf("repos[0] = %q, want html_url", repos[0])
	}
	if repos[1] != srv.URL+"/owner/fallback" {
		t.Fatalf("repos[1] = %q, want fallback URL", repos[1])
	}
}

func TestListOrgReposForgejoUserFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/orgs/alice/repos":
			http.NotFound(w, r)
		case "/api/v1/users/alice/repos":
			fmt.Fprint(w, `[{"html_url":"https://codeberg.example/alice/repo","archived":false}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("FORGEJO_HOST", srv.URL)

	repos, err := ListOrgRepos(context.Background(), srv.URL+"/alice", nil)
	if err != nil {
		t.Fatalf("ListOrgRepos returned error: %v", err)
	}
	if len(repos) != 1 || repos[0] != "https://codeberg.example/alice/repo" {
		t.Fatalf("repos = %v, want user repo", repos)
	}
}

func TestListOrgReposForgejoLinkPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orgs/owner/repos" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("page") {
		case "1":
			w.Header().Set("Link", `<`+r.URL.Path+`?page=2>; rel="next"`)
			fmt.Fprint(w, `[{"html_url":"https://codeberg.example/owner/repo1","archived":false}]`)
		case "2":
			fmt.Fprint(w, `[{"html_url":"https://codeberg.example/owner/repo2","archived":false}]`)
		default:
			t.Fatalf("unexpected page %q", r.URL.Query().Get("page"))
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("FORGEJO_HOST", srv.URL)

	repos, err := ListOrgRepos(context.Background(), srv.URL+"/owner", nil)
	if err != nil {
		t.Fatalf("ListOrgRepos returned error: %v", err)
	}
	if len(repos) != 2 || repos[0] != "https://codeberg.example/owner/repo1" || repos[1] != "https://codeberg.example/owner/repo2" {
		t.Fatalf("repos = %v, want two paginated repos", repos)
	}
}

func TestForgejoAuthTokenPrecedence(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "forgejo-token")
	t.Setenv("CODEBERG_AUTH_TOKEN", "codeberg-token")

	if got := forgejoAuthToken("codeberg.org"); got != "forgejo-token" {
		t.Fatalf("forgejoAuthToken(codeberg.org) = %q, want FORGEJO_AUTH_TOKEN", got)
	}
}

func TestForgejoAuthTokenCodebergFallback(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "")
	t.Setenv("CODEBERG_AUTH_TOKEN", "codeberg-token")

	if got := forgejoAuthToken("codeberg.org"); got != "codeberg-token" {
		t.Fatalf("forgejoAuthToken(codeberg.org) = %q, want CODEBERG_AUTH_TOKEN", got)
	}
	if got := forgejoAuthToken("forgejo.example"); got != "" {
		t.Fatalf("forgejoAuthToken(forgejo.example) = %q, want empty token", got)
	}
}

// Test ListOrgRepos handles pagination and filters archived repos.
func TestListOrgRepos_PaginationAndArchived(t *testing.T) {
	t.Parallel()
	// Single page: one archived repo and two active repos; expect active ones returned.
	body := `[
        {"html_url": "https://github.com/owner/repo1", "archived": true},
        {"html_url": "https://github.com/owner/repo2", "archived": false},
        {"html_url": "https://github.com/owner/repo3", "archived": false}
    ]`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("failed to write response: %v", err)
		}
	}))
	defer srv.Close()

	// Override TransportFactory to redirect requests to our test server.
	rt := roundTripperToServer(srv.URL)

	repos, err := ListOrgRepos(context.Background(), "owner", rt)
	if err != nil {
		t.Fatalf("ListOrgRepos returned error: %v", err)
	}
	// Expect repo2 and repo3 (repo1 archived)
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d: %v", len(repos), repos)
	}
	if !strings.Contains(repos[0], "repo2") || !strings.Contains(repos[1], "repo3") {
		t.Fatalf("unexpected repos: %v", repos)
	}
}

// roundTripperToServer returns an http.RoundTripper that rewrites requests
// to the given serverURL, keeping the path and query intact.
func roundTripperToServer(serverURL string) http.RoundTripper {
	return http.RoundTripper(httpTransportFunc(func(req *http.Request) (*http.Response, error) {
		// rewrite target
		req.URL.Scheme = "http"
		req.URL.Host = strings.TrimPrefix(serverURL, "http://")
		return http.DefaultTransport.RoundTrip(req)
	}))
}

// httpTransportFunc converts a function into an http.RoundTripper.
type httpTransportFunc func(*http.Request) (*http.Response, error)

func (f httpTransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
