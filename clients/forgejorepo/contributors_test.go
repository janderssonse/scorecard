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

func TestClientListContributors(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if got := r.Header.Get("Authorization"); got != "token token" {
			http.Error(w, "unexpected authorization header", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/commits":
			if r.URL.Query().Get("limit") != "30" {
				t.Fatalf("commits limit query = %q, want 30", r.URL.Query().Get("limit"))
			}
			fmt.Fprint(w, `[{"author":{"id":1,"login":"alice"}},{"author":{"id":1,"login":"alice"}},{"author":{},"committer":{"id":2,"username":"bob"}}]`)
		case "/api/v1/users/alice/orgs":
			fmt.Fprint(w, `[{"id":10,"login":"org-a"}]`)
		case "/api/v1/users/bob/orgs":
			fmt.Fprint(w, `[]`)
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

	contributors, err := client.ListContributors()
	if err != nil {
		t.Fatalf("ListContributors() failed: %v", err)
	}
	byLogin := map[string]clients.User{}
	for _, contributor := range contributors {
		byLogin[contributor.Login] = contributor
	}
	if byLogin["alice"].NumContributions != 2 {
		t.Fatalf("alice contributions = %d, want 2", byLogin["alice"].NumContributions)
	}
	if len(byLogin["alice"].Organizations) != 1 || byLogin["alice"].Organizations[0].Login != "org-a" {
		t.Fatalf("alice organizations = %+v, want org-a", byLogin["alice"].Organizations)
	}
	if byLogin["bob"].NumContributions != 1 {
		t.Fatalf("bob contributions = %d, want 1", byLogin["bob"].NumContributions)
	}
}

func TestClientListContributorsPaginatesCommitsAndOrgs(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if got := r.Header.Get("Authorization"); got != "token token" {
			http.Error(w, "unexpected authorization header", http.StatusUnauthorized)
			return
		}

		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/commits":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/commits?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"author":{"id":1,"login":"alice"}},{"author":{"id":2,"login":"bob"}}]`)
			case "2":
				fmt.Fprint(w, `[{"author":{"id":1,"login":"alice"}}]`)
			default:
				t.Fatalf("commits page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		case "/api/v1/users/alice/orgs":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/users/alice/orgs?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"id":10,"login":"org-a"}]`)
			case "2":
				fmt.Fprint(w, `[{"id":11,"login":"org-b"}]`)
			default:
				t.Fatalf("alice orgs page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		case "/api/v1/users/bob/orgs":
			fmt.Fprint(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := &Client{
		ctx:           t.Context(),
		apiHTTPClient: server.Client(),
		commitDepth:   3,
		repourl: &Repo{
			scheme: "http",
			host:   strings.TrimPrefix(server.URL, "http://"),
			owner:  "owner",
			repo:   "repo",
		},
	}

	contributors, err := client.ListContributors()
	if err != nil {
		t.Fatalf("ListContributors() failed: %v", err)
	}
	byLogin := map[string]clients.User{}
	for _, contributor := range contributors {
		byLogin[contributor.Login] = contributor
	}
	if byLogin["alice"].NumContributions != 2 {
		t.Fatalf("alice contributions = %d, want 2", byLogin["alice"].NumContributions)
	}
	if len(byLogin["alice"].Organizations) != 2 {
		t.Fatalf("alice organizations = %+v, want two organizations", byLogin["alice"].Organizations)
	}
	if byLogin["bob"].NumContributions != 1 {
		t.Fatalf("bob contributions = %d, want 1", byLogin["bob"].NumContributions)
	}
}

func TestClientListContributorsRequiresToken(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "")
	t.Setenv("CODEBERG_AUTH_TOKEN", "")

	client := &Client{repourl: &Repo{host: "forgejo.example", owner: "owner", repo: "repo"}}
	if _, err := client.ListContributors(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListContributors() error = %v, want ErrUnsupportedFeature", err)
	}
}

func TestClientListContributorsExplicitCommitIsUnsupported(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

	client := &Client{
		commitSHA: "abc123",
		repourl:   &Repo{host: "forgejo.example", owner: "owner", repo: "repo"},
	}
	if _, err := client.ListContributors(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListContributors() error = %v, want ErrUnsupportedFeature", err)
	}
}

func TestClientListContributorsUnauthorizedIsUnsupported(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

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
	if _, err := client.ListContributors(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListContributors() error = %v, want ErrUnsupportedFeature", err)
	}
}
