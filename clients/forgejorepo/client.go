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

// Package forgejorepo implements clients.RepoClient for Forgejo.
package forgejorepo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/ossf/scorecard/v5/clients"
	gitclient "github.com/ossf/scorecard/v5/clients/git"
)

const (
	defaultCommitDepth          = 30
	forgejoPageSize             = 50
	maintainedIssueLookbackDays = 90
	forgejoActionsSlug          = "forgejo-actions"
)

var (
	_                clients.RepoClient = &Client{}
	errInputRepoType                    = errors.New("input repo should be of type forgejorepo.Repo")
)

// Client is the Forgejo-specific implementation of RepoClient.
type Client struct {
	repourl            *Repo
	git                gitclient.Client
	apiHTTPClient      *http.Client
	ctx                context.Context
	commitSHA          string
	commitDepth        int
	repoInfoOnce       sync.Once
	repoInfo           forgejoRepoInfo
	repoInfoErr        error
	issuesOnce         sync.Once
	issues             []clients.Issue
	issuesErr          error
	commitsOnce        sync.Once
	commits            []clients.Commit
	commitsErr         error
	releasesOnce       sync.Once
	releases           []clients.Release
	releasesErr        error
	languagesOnce      sync.Once
	languages          []clients.Language
	languagesErr       error
	publicMembersOnce  sync.Once
	publicMemberLogins map[string]bool
	publicMemberErr    error
}

// InitRepo sets up the Forgejo repo and git-backed source access.
func (c *Client) InitRepo(inputRepo clients.Repo, commitSHA string, commitDepth int) error {
	forgejoRepo, ok := inputRepo.(*Repo)
	if !ok {
		return fmt.Errorf("%w: %v", errInputRepoType, inputRepo)
	}

	c.repourl = forgejoRepo
	c.commitSHA = commitSHA
	c.repoInfoOnce = sync.Once{}
	c.repoInfo = forgejoRepoInfo{}
	c.repoInfoErr = nil
	c.issuesOnce = sync.Once{}
	c.issues = nil
	c.issuesErr = nil
	c.commitsOnce = sync.Once{}
	c.commits = nil
	c.commitsErr = nil
	c.releasesOnce = sync.Once{}
	c.releases = nil
	c.releasesErr = nil
	c.languagesOnce = sync.Once{}
	c.languages = nil
	c.languagesErr = nil
	c.publicMembersOnce = sync.Once{}
	c.publicMemberLogins = nil
	c.publicMemberErr = nil
	if commitDepth <= 0 {
		commitDepth = defaultCommitDepth
	}
	c.commitDepth = commitDepth
	c.git.UseShallowHeadClone()
	if err := c.git.InitRepo(inputRepo, commitSHA, commitDepth); err != nil {
		return fmt.Errorf("git InitRepo: %w", err)
	}
	return nil
}

// URI implements RepoClient.URI.
func (c *Client) URI() string {
	if c.repourl == nil {
		return ""
	}
	return c.repourl.URI()
}

// LocalPath implements RepoClient.LocalPath.
func (c *Client) LocalPath() (string, error) {
	return c.git.LocalPath()
}

// ListFiles implements RepoClient.ListFiles.
func (c *Client) ListFiles(predicate func(string) (bool, error)) ([]string, error) {
	return c.git.ListFiles(predicate)
}

// GetFileReader implements RepoClient.GetFileReader.
func (c *Client) GetFileReader(filename string) (io.ReadCloser, error) {
	return c.git.GetFileReader(filename)
}

// ListCommits implements RepoClient.ListCommits.
func (c *Client) ListCommits() ([]clients.Commit, error) {
	return c.listCommits()
}

// ListIssues implements RepoClient.ListIssues.
func (c *Client) ListIssues() ([]clients.Issue, error) {
	return c.listIssues()
}

// ListReleases implements RepoClient.ListReleases.
func (c *Client) ListReleases() ([]clients.Release, error) {
	return c.listReleases()
}

// ListContributors implements RepoClient.ListContributors.
func (c *Client) ListContributors() ([]clients.User, error) {
	return c.listContributors()
}

// IsArchived implements RepoClient.IsArchived.
func (c *Client) IsArchived() (bool, error) {
	return c.isArchived()
}

// GetDefaultBranch implements RepoClient.GetDefaultBranch.
func (c *Client) GetDefaultBranch() (*clients.BranchRef, error) {
	return c.getDefaultBranch()
}

// GetDefaultBranchName implements RepoClient.GetDefaultBranchName.
func (c *Client) GetDefaultBranchName() (string, error) {
	return c.getDefaultBranchName()
}

// GetBranch implements RepoClient.GetBranch.
func (c *Client) GetBranch(branch string) (*clients.BranchRef, error) {
	return c.getBranch(branch)
}

// GetCreatedAt implements RepoClient.GetCreatedAt.
func (c *Client) GetCreatedAt() (time.Time, error) {
	return c.getCreatedAt()
}

// GetOrgRepoClient implements RepoClient.GetOrgRepoClient.
func (c *Client) GetOrgRepoClient(context.Context) (clients.RepoClient, error) {
	return nil, fmt.Errorf("GetOrgRepoClient (Forgejo): %w", clients.ErrUnsupportedFeature)
}

// ListWebhooks implements RepoClient.ListWebhooks.
func (c *Client) ListWebhooks() ([]clients.Webhook, error) {
	return c.listWebhooks()
}

// ListSuccessfulWorkflowRuns implements RepoClient.ListSuccessfulWorkflowRuns.
func (c *Client) ListSuccessfulWorkflowRuns(filename string) ([]clients.WorkflowRun, error) {
	return c.listSuccessfulWorkflowRuns(filename)
}

// ListCheckRunsForRef implements RepoClient.ListCheckRunsForRef.
func (c *Client) ListCheckRunsForRef(ref string) ([]clients.CheckRun, error) {
	return c.listCheckRunsForRef(ref)
}

// ListStatuses implements RepoClient.ListStatuses.
func (c *Client) ListStatuses(ref string) ([]clients.Status, error) {
	return c.listStatuses(ref)
}

// ListProgrammingLanguages implements RepoClient.ListProgrammingLanguages.
func (c *Client) ListProgrammingLanguages() ([]clients.Language, error) {
	return c.listProgrammingLanguages()
}

// ListLicenses implements RepoClient.ListLicenses.
func (c *Client) ListLicenses() ([]clients.License, error) {
	return nil, fmt.Errorf("ListLicenses (Forgejo): %w", clients.ErrUnsupportedFeature)
}

// Search implements RepoClient.Search.
func (c *Client) Search(request clients.SearchRequest) (clients.SearchResponse, error) {
	return c.git.Search(request)
}

// SearchCommits implements RepoClient.SearchCommits.
func (c *Client) SearchCommits(request clients.SearchCommitsOptions) ([]clients.Commit, error) {
	return nil, fmt.Errorf("SearchCommits (Forgejo): %w", clients.ErrUnsupportedFeature)
}

// Close implements RepoClient.Close.
func (c *Client) Close() error {
	return c.git.Close()
}

// CreateForgejoClient returns a Client which implements RepoClient interface.
func CreateForgejoClient(ctx context.Context) clients.RepoClient {
	return &Client{
		ctx:           ctx,
		apiHTTPClient: http.DefaultClient,
	}
}
