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
	"os"
	"path/filepath"
	"testing"
	"time"

	gitv5 "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/ossf/scorecard/v5/clients"
	"github.com/ossf/scorecard/v5/clients/localdir"
)

func createTestRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	repo, err := gitv5.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit() failed: %v", err)
	}
	worktree, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree() failed: %v", err)
	}

	filePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(filePath, []byte("hello forgejo"), 0o600); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}
	if _, err := worktree.Add("README.md"); err != nil {
		t.Fatalf("Add() failed: %v", err)
	}
	if _, err := worktree.Commit("initial commit", &gitv5.CommitOptions{
		Author: &object.Signature{
			Name:  "Test Author",
			Email: "author@example.com",
			When:  time.Now(),
		},
	}); err != nil {
		t.Fatalf("Commit() failed: %v", err)
	}

	return dir
}

func TestClientInitRepoRejectsWrongRepoType(t *testing.T) {
	t.Parallel()

	repoPath := createTestRepo(t)
	repo, err := localdir.MakeLocalDirRepo(repoPath)
	if err != nil {
		t.Fatalf("MakeLocalDirRepo() failed: %v", err)
	}

	client := &Client{}
	if err := client.InitRepo(repo, clients.HeadSHA, 1); !errors.Is(err, errInputRepoType) {
		t.Fatalf("InitRepo() error = %v, want %v", err, errInputRepoType)
	}
}

func TestClientUsesGitBackedSourceAccess(t *testing.T) {
	t.Parallel()

	repoPath := createTestRepo(t)
	repo := &Repo{host: "file://" + repoPath, owner: ".", repo: "."}
	client := &Client{}
	if err := client.InitRepo(repo, clients.HeadSHA, 0); err != nil {
		t.Fatalf("InitRepo() failed: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() failed: %v", err)
		}
	})

	files, err := client.ListFiles(func(path string) (bool, error) {
		return path == "README.md", nil
	})
	if err != nil {
		t.Fatalf("ListFiles() failed: %v", err)
	}
	if len(files) != 1 || files[0] != "README.md" {
		t.Fatalf("ListFiles() = %v, want [README.md]", files)
	}

	commits, err := client.ListCommits()
	if err != nil {
		t.Fatalf("ListCommits() failed: %v", err)
	}
	if len(commits) != 1 {
		t.Fatalf("ListCommits() length = %d, want 1", len(commits))
	}

	response, err := client.Search(clients.SearchRequest{Query: "forgejo"})
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}
	if response.Hits != 1 {
		t.Fatalf("Search() hits = %d, want 1", response.Hits)
	}

	languages, err := client.ListProgrammingLanguages()
	if err != nil {
		t.Fatalf("ListProgrammingLanguages() failed: %v", err)
	}
	if len(languages) != 1 || languages[0].Name != clients.All {
		t.Fatalf("ListProgrammingLanguages() = %v, want all-language fallback", languages)
	}
}

func TestClientCurrentStateAPIsRequireHEAD(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "token")

	client := &Client{
		commitSHA: "abc123",
		repourl:   &Repo{host: "forgejo.example", owner: "owner", repo: "repo"},
	}
	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "IsArchived",
			call: func() error {
				_, err := client.IsArchived()
				return err
			},
		},
		{
			name: "GetBranch",
			call: func() error {
				_, err := client.GetBranch("main")
				return err
			},
		},
		{
			name: "GetDefaultBranch",
			call: func() error {
				_, err := client.GetDefaultBranch()
				return err
			},
		},
		{
			name: "ListIssues",
			call: func() error {
				_, err := client.ListIssues()
				return err
			},
		},
		{
			name: "ListReleases",
			call: func() error {
				_, err := client.ListReleases()
				return err
			},
		},
		{
			name: "ListContributors",
			call: func() error {
				_, err := client.ListContributors()
				return err
			},
		},
		{
			name: "ListSuccessfulWorkflowRuns",
			call: func() error {
				_, err := client.ListSuccessfulWorkflowRuns("test.yml")
				return err
			},
		},
		{
			name: "ListWebhooks",
			call: func() error {
				_, err := client.ListWebhooks()
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, clients.ErrUnsupportedFeature) {
				t.Fatalf("%s() error = %v, want ErrUnsupportedFeature", tt.name, err)
			}
		})
	}
}

func TestClientUnsupportedAPIs(t *testing.T) {
	t.Parallel()

	client := &Client{}
	if _, err := client.GetOrgRepoClient(t.Context()); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("GetOrgRepoClient() error = %v, want ErrUnsupportedFeature", err)
	}
	if _, err := client.ListLicenses(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListLicenses() error = %v, want ErrUnsupportedFeature", err)
	}
	if _, err := client.ListContributors(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListContributors() error = %v, want ErrUnsupportedFeature", err)
	}
	if _, err := client.SearchCommits(clients.SearchCommitsOptions{Author: "dependabot[bot]"}); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("SearchCommits() error = %v, want ErrUnsupportedFeature", err)
	}
}

func TestClientAuthToken(t *testing.T) {
	t.Setenv("FORGEJO_AUTH_TOKEN", "forgejo-token")
	t.Setenv("CODEBERG_AUTH_TOKEN", "codeberg-token")

	client := &Client{repourl: &Repo{host: defaultCodebergHost}}
	if got := client.authToken(); got != "forgejo-token" {
		t.Fatalf("authToken() = %q, want FORGEJO_AUTH_TOKEN", got)
	}

	t.Setenv("FORGEJO_AUTH_TOKEN", "")
	if got := client.authToken(); got != "codeberg-token" {
		t.Fatalf("authToken() = %q, want CODEBERG_AUTH_TOKEN", got)
	}

	client.repourl.host = "forgejo.example"
	if got := client.authToken(); got != "" {
		t.Fatalf("authToken() = %q, want no Codeberg token for self-hosted Forgejo", got)
	}
}
