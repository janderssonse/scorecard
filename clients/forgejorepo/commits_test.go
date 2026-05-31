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

	gitv5 "github.com/go-git/go-git/v5"

	"github.com/ossf/scorecard/v5/clients"
	"github.com/ossf/scorecard/v5/clients/localdir"
)

func TestClientListCommitsAssociatesMergedPullRequest(t *testing.T) {
	t.Parallel()

	repoPath := createTestRepo(t)
	gitRepo, err := gitv5.PlainOpen(repoPath)
	if err != nil {
		t.Fatalf("PlainOpen() failed: %v", err)
	}
	head, err := gitRepo.Head()
	if err != nil {
		t.Fatalf("Head() failed: %v", err)
	}
	sha := head.Hash().String()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/commits/" + sha + "/pull":
			fmt.Fprint(w, `{"number":7,"merged":true,"merged_at":"2026-01-02T03:04:05Z","head":{"sha":"headsha"},"user":{"id":11,"login":"author"},"merged_by":{"id":12,"login":"merger"},"labels":[{"name":"approved"}]}`)
		case "/api/v1/repos/owner/repo/pulls/7/reviews":
			if r.URL.Query().Get("limit") != fmt.Sprint(forgejoPageSize) {
				t.Fatalf("reviews limit query = %q, want %d", r.URL.Query().Get("limit"), forgejoPageSize)
			}
			fmt.Fprint(w, `[
				{"user":{"id":13,"login":"reviewer"},"state":"APPROVED"},
				{"user":{"id":14,"login":"stale-reviewer"},"state":"APPROVED","stale":true},
				{"user":{"id":15,"login":"dismissed-reviewer"},"state":"APPROVED","dismissed":true}
			]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	localRepo, err := localdir.MakeLocalDirRepo(repoPath)
	if err != nil {
		t.Fatalf("MakeLocalDirRepo() failed: %v", err)
	}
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
	if err := client.git.InitRepo(localRepo, clients.HeadSHA, 1); err != nil {
		t.Fatalf("git.InitRepo() failed: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() failed: %v", err)
		}
	})

	commits, err := client.ListCommits()
	if err != nil {
		t.Fatalf("ListCommits() failed: %v", err)
	}
	if len(commits) != 1 {
		t.Fatalf("ListCommits() length = %d, want 1", len(commits))
	}
	pr := commits[0].AssociatedMergeRequest
	if pr.Number != 7 || pr.HeadSHA != "headsha" || pr.Author.Login != "author" || pr.MergedBy.Login != "merger" {
		t.Fatalf("AssociatedMergeRequest = %+v, want merged PR metadata", pr)
	}
	if len(pr.Labels) != 1 || pr.Labels[0].Name != "approved" {
		t.Fatalf("AssociatedMergeRequest.Labels = %+v, want approved label", pr.Labels)
	}
	if len(pr.Reviews) != 1 || pr.Reviews[0].State != "APPROVED" || pr.Reviews[0].Author.Login != "reviewer" {
		t.Fatalf("AssociatedMergeRequest.Reviews = %+v, want active approved reviewer", pr.Reviews)
	}
}

func TestClientListCommitsIgnoresUnauthorizedPullRequestLookup(t *testing.T) {
	t.Parallel()

	repoPath := createTestRepo(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	localRepo, err := localdir.MakeLocalDirRepo(repoPath)
	if err != nil {
		t.Fatalf("MakeLocalDirRepo() failed: %v", err)
	}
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
	if err := client.git.InitRepo(localRepo, clients.HeadSHA, 1); err != nil {
		t.Fatalf("git.InitRepo() failed: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() failed: %v", err)
		}
	})

	commits, err := client.ListCommits()
	if err != nil {
		t.Fatalf("ListCommits() failed: %v", err)
	}
	if len(commits) != 1 {
		t.Fatalf("ListCommits() length = %d, want 1", len(commits))
	}
	if commits[0].AssociatedMergeRequest.Number != 0 {
		t.Fatalf("AssociatedMergeRequest = %+v, want zero value", commits[0].AssociatedMergeRequest)
	}
}
