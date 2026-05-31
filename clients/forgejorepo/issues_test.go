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
	"time"

	"github.com/ossf/scorecard/v5/clients"
)

func TestClientUsesForgejoAPIForMaintainedData(t *testing.T) {
	t.Parallel()

	createdAt := "2021-02-03T04:05:06Z"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo":
			fmt.Fprintf(w, `{"archived":true,"created_at":%q}`, createdAt)
		case "/api/v1/repos/owner/repo/issues":
			if r.URL.Query().Get("type") != "issues" {
				t.Fatalf("issues type query = %q, want issues", r.URL.Query().Get("type"))
			}
			if r.URL.Query().Get("since") == "" {
				t.Fatalf("issues since query is empty")
			}
			fmt.Fprint(w, `[{"number":1,"comments":1,"html_url":"https://forgejo.example/owner/repo/issues/1","user":{"id":11,"login":"reporter"},"created_at":"2026-01-02T03:04:05Z","pull_request":null}]`)
		case "/api/v1/repos/owner/repo/issues/1/comments":
			if r.URL.Query().Get("limit") != fmt.Sprint(forgejoPageSize) {
				t.Fatalf("comments limit query = %q, want %d", r.URL.Query().Get("limit"), forgejoPageSize)
			}
			if r.URL.Query().Get("since") == "" {
				t.Fatalf("comments since query is empty")
			}
			fmt.Fprint(w, `[{"user":{"id":12,"login":"maintainer"},"created_at":"2026-01-03T03:04:05Z"}]`)
		case "/api/v1/orgs/owner/public_members":
			if r.URL.Query().Get("limit") != fmt.Sprint(forgejoPageSize) {
				t.Fatalf("public_members limit query = %q, want %d", r.URL.Query().Get("limit"), forgejoPageSize)
			}
			fmt.Fprint(w, `[{"id":12,"login":"maintainer"}]`)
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

	archived, err := client.IsArchived()
	if err != nil {
		t.Fatalf("IsArchived() failed: %v", err)
	}
	if !archived {
		t.Fatalf("IsArchived() = false, want true")
	}

	gotCreatedAt, err := client.GetCreatedAt()
	if err != nil {
		t.Fatalf("GetCreatedAt() failed: %v", err)
	}
	wantCreatedAt, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		t.Fatalf("time.Parse() failed: %v", err)
	}
	if !gotCreatedAt.Equal(wantCreatedAt) {
		t.Fatalf("GetCreatedAt() = %v, want %v", gotCreatedAt, wantCreatedAt)
	}

	issues, err := client.ListIssues()
	if err != nil {
		t.Fatalf("ListIssues() failed: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("ListIssues() length = %d, want 1", len(issues))
	}
	if issues[0].Author == nil || issues[0].Author.Login != "reporter" {
		t.Fatalf("ListIssues()[0].Author = %v, want reporter", issues[0].Author)
	}
	if issues[0].AuthorAssociation != nil {
		t.Fatalf("ListIssues()[0].AuthorAssociation = %v, want nil", issues[0].AuthorAssociation)
	}
	if len(issues[0].Comments) != 1 {
		t.Fatalf("ListIssues()[0].Comments length = %d, want 1", len(issues[0].Comments))
	}
	if issues[0].Comments[0].Author == nil || issues[0].Comments[0].Author.Login != "maintainer" {
		t.Fatalf("ListIssues()[0].Comments[0].Author = %v, want maintainer", issues[0].Comments[0].Author)
	}
	if issues[0].Comments[0].AuthorAssociation == nil ||
		*issues[0].Comments[0].AuthorAssociation != clients.RepoAssociationMember {
		t.Fatalf("ListIssues()[0].Comments[0].AuthorAssociation = %v, want member", issues[0].Comments[0].AuthorAssociation)
	}
}

func TestClientListIssuesPaginatesIssuesCommentsAndPublicMembers(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/issues":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/issues?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"number":1,"comments":1,"html_url":"https://forgejo.example/owner/repo/issues/1","user":{"id":11,"login":"reporter"},"created_at":"2026-01-02T03:04:05Z","pull_request":null}]`)
			case "2":
				fmt.Fprint(w, `[{"number":2,"comments":1,"html_url":"https://forgejo.example/owner/repo/issues/2","user":{"id":13,"login":"maintainer-2"},"created_at":"2026-01-04T03:04:05Z","pull_request":null}]`)
			default:
				t.Fatalf("issues page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		case "/api/v1/repos/owner/repo/issues/1/comments":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/issues/1/comments?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"user":{"id":12,"login":"maintainer-1"},"created_at":"2026-01-03T03:04:05Z"}]`)
			case "2":
				fmt.Fprint(w, `[{"user":{"id":13,"login":"maintainer-2"},"created_at":"2026-01-03T04:04:05Z"}]`)
			default:
				t.Fatalf("comments page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		case "/api/v1/repos/owner/repo/issues/2/comments":
			fmt.Fprint(w, `[{"user":{"id":13,"login":"maintainer-2"},"created_at":"2026-01-05T03:04:05Z"}]`)
		case "/api/v1/orgs/owner/public_members":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/orgs/owner/public_members?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"id":12,"login":"maintainer-1"}]`)
			case "2":
				fmt.Fprint(w, `[{"id":13,"login":"maintainer-2"}]`)
			default:
				t.Fatalf("public_members page query = %q, want 1 or 2", r.URL.Query().Get("page"))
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

	issues, err := client.ListIssues()
	if err != nil {
		t.Fatalf("ListIssues() failed: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("ListIssues() length = %d, want 2", len(issues))
	}
	if len(issues[0].Comments) != 2 {
		t.Fatalf("ListIssues()[0].Comments length = %d, want 2", len(issues[0].Comments))
	}
	if issues[0].Comments[1].AuthorAssociation == nil ||
		*issues[0].Comments[1].AuthorAssociation != clients.RepoAssociationMember {
		t.Fatalf("ListIssues()[0].Comments[1].AuthorAssociation = %v, want member", issues[0].Comments[1].AuthorAssociation)
	}
	if issues[1].AuthorAssociation == nil || *issues[1].AuthorAssociation != clients.RepoAssociationMember {
		t.Fatalf("ListIssues()[1].AuthorAssociation = %v, want member", issues[1].AuthorAssociation)
	}
}

func TestClientListIssuesStopsOnUnavailableIssuePage(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/issues":
			switch r.URL.Query().Get("page") {
			case "1":
				w.Header().Set("Link", `</api/v1/repos/owner/repo/issues?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"number":1,"comments":0,"html_url":"https://forgejo.example/owner/repo/issues/1","user":{"id":11,"login":"reporter"},"created_at":"2026-01-02T03:04:05Z","pull_request":null}]`)
			case "2":
				http.Error(w, "Request forbidden by administrative rules.", http.StatusForbidden)
			default:
				t.Fatalf("issues page query = %q, want 1 or 2", r.URL.Query().Get("page"))
			}
		case "/api/v1/orgs/owner/public_members":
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

	issues, err := client.ListIssues()
	if err != nil {
		t.Fatalf("ListIssues() failed: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("ListIssues() length = %d, want partial issue list", len(issues))
	}
}

func TestClientListIssuesReturnsUnexpectedPublicMembersError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/orgs/owner/public_members":
			http.Error(w, "server error", http.StatusInternalServerError)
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

	if _, err := client.ListIssues(); err == nil {
		t.Fatalf("ListIssues() error = nil, want public_members error")
	}
}
