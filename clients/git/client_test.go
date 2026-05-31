// Copyright 2023 OpenSSF Scorecard Authors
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

package git

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gitV5 "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/ossf/scorecard/v5/clients"
	"github.com/ossf/scorecard/v5/clients/localdir"
)

func createTestRepo(t *testing.T) (path string) {
	t.Helper()
	dir := t.TempDir()

	r, err := gitV5.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("Failed to initialize git repo: %v", err)
	}

	w, err := r.Worktree()
	if err != nil {
		t.Fatalf("Failed to get worktree: %v", err)
	}

	// Create a new file
	filePath := filepath.Join(dir, "file")
	err = os.WriteFile(filePath, []byte("Hello, World!"), 0o600)
	if err != nil {
		t.Fatalf("Failed to write a file: %v", err)
	}

	// Add it to the staging area
	_, err = w.Add("file")
	if err != nil {
		t.Fatalf("Failed to add a file to staging area: %v", err)
	}

	// Commit
	_, err = w.Commit("Initial commit", &gitV5.CommitOptions{
		Author: &object.Signature{
			Name:  "Test Author",
			Email: "author@example.com",
			When:  time.Now(),
		},
	})
	if err != nil {
		t.Fatalf("Failed to make initial commit: %v", err)
	}

	return dir
}

func TestInitRepo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		commitSHA   string
		expectedErr string
		commitDepth int
	}{
		{
			name:        "Success",
			commitSHA:   "HEAD",
			commitDepth: 1,
		},
		{
			name:        "NegativeCommitDepth",
			commitSHA:   "HEAD",
			commitDepth: -1,
		},
	}

	repoPath := createTestRepo(t)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			uri := repoPath

			client := &Client{}
			repo, err := localdir.MakeLocalDirRepo(uri)
			if err != nil {
				t.Fatalf("MakeLocalDirRepo(%s) failed: %v", uri, err)
			}
			err = client.InitRepo(repo, test.commitSHA, test.commitDepth)
			if (test.expectedErr != "") != (err != nil) {
				t.Errorf("Unexpected error during InitRepo: %v", err)
			}
		})
	}
}

func TestListCommits(t *testing.T) {
	t.Parallel()
	repoPath := createTestRepo(t)

	client := &Client{}
	commitDepth := 1
	expectedLen := 1
	commitSHA := "HEAD"
	uri := repoPath
	repo, err := localdir.MakeLocalDirRepo(uri)
	if err != nil {
		t.Fatalf("MakeLocalDirRepo(%s) failed: %v", uri, err)
	}
	if err := client.InitRepo(repo, commitSHA, commitDepth); err != nil {
		t.Fatalf("InitRepo(%s) failed: %v", uri, err)
	}

	// Act
	commits, err := client.ListCommits()
	if err != nil {
		t.Fatalf("ListCommits() failed: %v", err)
	}

	// Assert
	if len(commits) != expectedLen {
		t.Errorf("ListCommits() returned %d commits, want %d", len(commits), expectedLen)
	}
}

func TestRemoteHeadCloneOptionsAreFullByDefault(t *testing.T) {
	t.Parallel()

	options := newCloneOptions("https://example.com/owner/repo.git", clients.HeadSHA, 30, false)
	if options.Depth != 0 {
		t.Fatalf("Depth = %d, want 0", options.Depth)
	}
	if options.SingleBranch {
		t.Fatalf("SingleBranch = true, want false")
	}
}

func TestRemoteHeadCloneOptionsCanBeShallowSingleBranch(t *testing.T) {
	t.Parallel()

	options := newCloneOptions("https://example.com/owner/repo.git", clients.HeadSHA, 30, true)
	if options.Depth != 30 {
		t.Fatalf("Depth = %d, want 30", options.Depth)
	}
	if !options.SingleBranch {
		t.Fatalf("SingleBranch = false, want true")
	}

	options = newCloneOptions("https://example.com/owner/repo.git", "abc123", 30, true)
	if options.Depth != 0 {
		t.Fatalf("Depth = %d, want 0 for explicit commit", options.Depth)
	}
	if options.SingleBranch {
		t.Fatalf("SingleBranch = true, want false for explicit commit")
	}
}

func TestRunNativeGitRedactsURLUserinfo(t *testing.T) {
	t.Parallel()

	_, err := runNativeGit("", "not-a-git-command", "https://secret-token@example.com/owner/repo.git")
	if err == nil {
		t.Fatal("runNativeGit() error = nil, want error")
	}
	msg := err.Error()
	if strings.Contains(msg, "secret-token") {
		t.Fatalf("runNativeGit() error leaked credential: %q", msg)
	}
	if !strings.Contains(msg, "https://redacted@example.com/owner/repo.git") {
		t.Fatalf("runNativeGit() error = %q, want redacted URL", msg)
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name     string
		request  clients.SearchRequest
		expected clients.SearchResponse
	}{
		{
			name: "Search with valid query",
			request: clients.SearchRequest{
				Query: "Hello",
			},
			expected: clients.SearchResponse{
				Results: []clients.SearchResult{
					{
						Path: "file",
					},
					{
						Path: "test.txt",
					},
				},
				Hits: 2,
			},
		},
		{
			name: "Search with zero results",
			request: clients.SearchRequest{
				Query: "Invalid",
			},
			expected: clients.SearchResponse{
				Hits: 0,
			},
		},
	}

	// Use the same test repo for all test cases.
	repoPath := createTestRepo(t)
	filePath := filepath.Join(repoPath, "test.txt")
	err := os.WriteFile(filePath, []byte("Hello, World!"), 0o600)
	if err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}

	// Make a commit that adds the file.
	r, err := gitV5.PlainOpen(repoPath)
	if err != nil {
		t.Fatalf("PlainOpen() failed: %v", err)
	}
	w, err := r.Worktree()
	if err != nil {
		t.Fatalf("Worktree() failed: %v", err)
	}
	_, err = w.Add("test.txt")
	if err != nil {
		t.Fatalf("Add() failed: %v", err)
	}
	_, err = w.Commit("Add test.txt", &gitV5.CommitOptions{
		Author: &object.Signature{
			Name:  "Test Author",
			Email: "author@example.com",
			When:  time.Now(),
		},
	})
	if err != nil {
		t.Fatalf("Commit() failed: %v", err)
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := &Client{}
			uri := repoPath
			repo, err := localdir.MakeLocalDirRepo(uri)
			if err != nil {
				t.Fatalf("MakeLocalDirRepo(%s) failed: %v", uri, err)
			}
			if err := client.InitRepo(repo, "HEAD", 1); err != nil {
				t.Fatalf("InitRepo(%s) failed: %v", uri, err)
			}

			response, err := client.Search(tc.request)
			if err != nil {
				t.Fatalf("Search() failed: %v", err)
			}

			if diff := cmp.Diff(tc.expected, response, cmpopts.IgnoreUnexported(clients.SearchResult{})); diff != "" {
				t.Errorf("Search() returned diff (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSHA256RepoUsesNativeGitFallback(t *testing.T) {
	t.Parallel()
	repoPath := createSHA256TestRepo(t)
	commitSHA := strings.TrimSpace(string(runTestGitOutput(t, repoPath, "rev-parse", "HEAD")))

	client := &Client{}
	repo, err := localdir.MakeLocalDirRepo(repoPath)
	if err != nil {
		t.Fatalf("MakeLocalDirRepo(%s) failed: %v", repoPath, err)
	}
	if err := client.InitRepo(repo, clients.HeadSHA, 10); err != nil {
		t.Fatalf("InitRepo(%s) failed: %v", repoPath, err)
	}
	if !client.nativeGit {
		t.Fatalf("InitRepo() did not use native git fallback for SHA-256 repository")
	}

	files, err := client.ListFiles(func(path string) (bool, error) {
		return strings.HasSuffix(path, ".txt") || path == "file", nil
	})
	if err != nil {
		t.Fatalf("ListFiles() failed: %v", err)
	}
	wantFiles := []string{"file", "nested/test.txt"}
	if diff := cmp.Diff(wantFiles, files); diff != "" {
		t.Fatalf("ListFiles() diff (-want +got):\n%s", diff)
	}

	reader, err := client.GetFileReader("file")
	if err != nil {
		t.Fatalf("GetFileReader() failed: %v", err)
	}
	content, err := io.ReadAll(reader)
	if closeErr := reader.Close(); closeErr != nil {
		t.Fatalf("reader.Close() failed: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("io.ReadAll() failed: %v", err)
	}
	if string(content) != "Hello, World!" {
		t.Fatalf("GetFileReader() = %q, want Hello, World!", content)
	}

	commits, err := client.ListCommits()
	if err != nil {
		t.Fatalf("ListCommits() failed: %v", err)
	}
	if len(commits) != 1 {
		t.Fatalf("ListCommits() length = %d, want 1", len(commits))
	}
	if len(commits[0].SHA) != 64 {
		t.Fatalf("ListCommits()[0].SHA length = %d, want 64", len(commits[0].SHA))
	}
	if !strings.Contains(commits[0].Message, "Initial commit") {
		t.Fatalf("ListCommits()[0].Message = %q, want Initial commit", commits[0].Message)
	}
	if commits[0].Committer.Login != "author@example.com" {
		t.Fatalf("ListCommits()[0].Committer.Login = %q, want author@example.com", commits[0].Committer.Login)
	}

	searchResponse, err := client.Search(clients.SearchRequest{Query: "Nested", Path: "nested"})
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}
	wantSearch := clients.SearchResponse{
		Results: []clients.SearchResult{{Path: "nested/test.txt"}},
		Hits:    1,
	}
	if diff := cmp.Diff(wantSearch, searchResponse, cmpopts.IgnoreUnexported(clients.SearchResult{})); diff != "" {
		t.Fatalf("Search() diff (-want +got):\n%s", diff)
	}

	branch, err := client.GetDefaultBranchName()
	if err != nil {
		t.Fatalf("GetDefaultBranchName() failed: %v", err)
	}
	if branch != "main" {
		t.Fatalf("GetDefaultBranchName() = %q, want main", branch)
	}

	if err := client.InitRepo(repo, commitSHA, 10); err != nil {
		t.Fatalf("InitRepo(%s, %s) failed: %v", repoPath, commitSHA, err)
	}
	branch, err = client.GetDefaultBranchName()
	if err != nil {
		t.Fatalf("GetDefaultBranchName() after explicit checkout failed: %v", err)
	}
	if branch != "main" {
		t.Fatalf("GetDefaultBranchName() after explicit checkout = %q, want main", branch)
	}
}

func createSHA256TestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	dir := t.TempDir()
	cmd := exec.Command("git", "init", "--object-format=sha256", "--initial-branch=main", dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git does not support SHA-256 repositories: %v: %s", err, output)
	}

	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("Hello, World!"), 0o600); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested", "test.txt"), []byte("Nested content"), 0o600); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}

	runTestGit(t, dir, "add", ".")
	runTestGit(t, dir, "-c", "user.name=Test Author", "-c", "user.email=author@example.com", "commit", "-m", "Initial commit")
	return dir
}

func runTestGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	_ = runTestGitOutput(t, dir, args...)
}

func runTestGitOutput(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmdArgs := append([]string{"-C", dir}, args...)
	cmd := exec.Command("git", cmdArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v: %s", strings.Join(cmdArgs, " "), err, output)
	}
	return output
}
