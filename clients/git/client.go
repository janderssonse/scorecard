// Copyright 2021 OpenSSF Scorecard Authors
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

// Package git defines helper functions for clients.RepoClient interface.
package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
	cp "github.com/otiai10/copy"

	"github.com/ossf/scorecard/v5/clients"
)

const repoDir = "repo*"

var (
	errNilCommitFound = errors.New("nil commit found")
	errEmptyQuery     = errors.New("query is empty")
	errDefaultBranch  = errors.New("default branch name could not be determined")

	// ensure Client implements clients.RepoClient.
	_ clients.RepoClient = (*Client)(nil)
)

type Client struct {
	repo                   clients.Repo
	errListCommits         error
	gitRepo                *git.Repository
	worktree               *git.Worktree
	nativeGit              bool
	nativeGitDefaultBranch string
	shallowHeadClone       bool
	listCommits            *sync.Once
	tempDir                string
	commits                []clients.Commit
	commitDepth            int
}

func (c *Client) InitRepo(repo clients.Repo, commitSHA string, commitDepth int) error {
	// cleanup previous state, if any.
	c.Close()
	c.listCommits = new(sync.Once)
	c.commits = nil
	c.nativeGit = false
	c.nativeGitDefaultBranch = ""
	c.gitRepo = nil
	c.worktree = nil

	// init
	c.commitDepth = commitDepth
	tempDir, err := os.MkdirTemp("", repoDir)
	if err != nil {
		return fmt.Errorf("os.MkdirTemp: %w", err)
	}
	uri := repo.URI()
	c.tempDir = tempDir
	const filePrefix = "file://"
	if strings.HasPrefix(uri, filePrefix) { //nolint:nestif
		if err := cp.Copy(strings.TrimPrefix(uri, filePrefix), tempDir); err != nil {
			return fmt.Errorf("cp.Copy: %w", err)
		}
		c.gitRepo, err = git.PlainOpen(tempDir)
		if err != nil {
			if nativeErr := c.initNativeGitExisting(commitSHA); nativeErr != nil {
				return fmt.Errorf("git.PlainOpen: %w", err)
			}
			err = nil
		}
	} else {
		if !strings.HasPrefix(uri, "https://") && !strings.HasPrefix(uri, "http://") && !strings.HasPrefix(uri, "ssh://") {
			uri = "https://" + uri
		}
		if !strings.HasSuffix(uri, ".git") {
			uri += ".git"
		}
		cloneOptions := newCloneOptions(uri, commitSHA, commitDepth, c.shallowHeadClone)
		c.gitRepo, err = git.PlainClone(tempDir, false /*isBare*/, cloneOptions)
		if err != nil && isSHA256ObjectFormatError(err) {
			if nativeErr := c.cloneNativeGit(uri, commitSHA, commitDepth); nativeErr != nil {
				return fmt.Errorf("git.PlainClone: %w; native git fallback: %v %s", err, nativeErr, redactGitArg(uri))
			}
			err = nil
		}
	}
	if err != nil {
		return fmt.Errorf("git.PlainClone: %w %s", err, redactGitArg(uri))
	}
	if c.nativeGit {
		return nil
	}
	c.tempDir = tempDir
	c.worktree, err = c.gitRepo.Worktree()
	if err != nil {
		return fmt.Errorf("git.Worktree: %w", err)
	}

	// git checkout
	if commitSHA != clients.HeadSHA {
		if err := c.worktree.Checkout(&git.CheckoutOptions{
			Hash:  plumbing.NewHash(commitSHA),
			Force: true, // throw away any unsaved changes.
		}); err != nil {
			return fmt.Errorf("git.Worktree: %w", err)
		}
	}

	return nil
}

// UseShallowHeadClone configures remote HEAD clones to fetch only commitDepth
// commits from the default branch.
func (c *Client) UseShallowHeadClone() {
	c.shallowHeadClone = true
}

func newCloneOptions(uri, commitSHA string, commitDepth int, shallowHeadClone bool) *git.CloneOptions {
	cloneOptions := &git.CloneOptions{
		URL:      uri,
		Progress: os.Stderr,
	}
	if shallowHeadClone && commitSHA == clients.HeadSHA && commitDepth > 0 {
		cloneOptions.Depth = commitDepth
		cloneOptions.SingleBranch = true
	}
	return cloneOptions
}

func (c *Client) ListCommits() ([]clients.Commit, error) {
	c.listCommits.Do(func() {
		if c.nativeGit {
			c.commits, c.errListCommits = c.listNativeGitCommits()
			return
		}

		commitIter, err := c.gitRepo.Log(&git.LogOptions{
			Order: git.LogOrderCommitterTime,
		})
		if err != nil {
			c.errListCommits = fmt.Errorf("git.CommitObjects: %w", err)
			return
		}
		c.commits = make([]clients.Commit, 0, c.commitDepth)
		for i := 0; i < c.commitDepth; i++ {
			commit, err := commitIter.Next()
			if err != nil && !errors.Is(err, io.EOF) {
				c.errListCommits = fmt.Errorf("commitIter.Next: %w", err)
				return
			}
			// No more commits.
			if errors.Is(err, io.EOF) {
				break
			}

			if commit == nil {
				// Not sure in what case a nil commit is returned. Fail explicitly.
				c.errListCommits = fmt.Errorf("%w", errNilCommitFound)
				return
			}

			c.commits = append(c.commits, clients.Commit{
				SHA:           commit.Hash.String(),
				Message:       commit.Message,
				CommittedDate: commit.Committer.When,
				Committer: clients.User{
					Login: commit.Committer.Email,
				},
			})
		}
	})
	return c.commits, c.errListCommits
}

func (c *Client) Search(request clients.SearchRequest) (clients.SearchResponse, error) {
	if c.nativeGit {
		return c.searchNativeGit(request)
	}

	// Pattern
	if request.Query == "" {
		return clients.SearchResponse{}, errEmptyQuery
	}
	queryRegexp, err := regexp.Compile(request.Query)
	if err != nil {
		return clients.SearchResponse{}, fmt.Errorf("regexp.Compile: %w", err)
	}
	grepOpts := &git.GrepOptions{
		Patterns: []*regexp.Regexp{queryRegexp},
	}

	// path/filename
	var pathExpr string
	switch {
	case request.Path != "" && request.Filename != "":
		pathExpr = filepath.Join(fmt.Sprintf("^%s", request.Path),
			fmt.Sprintf(".*%s$", request.Filename))
	case request.Path != "":
		pathExpr = fmt.Sprintf("^%s", request.Path)
	case request.Filename != "":
		pathExpr = filepath.Join(".*", fmt.Sprintf("%s$", request.Filename))
	}
	if pathExpr != "" {
		pathRegexp, err := regexp.Compile(pathExpr)
		if err != nil {
			return clients.SearchResponse{}, fmt.Errorf("regexp.Compile: %w", err)
		}
		grepOpts.PathSpecs = append(grepOpts.PathSpecs, pathRegexp)
	}

	// Grep
	grepResults, err := c.worktree.Grep(grepOpts)
	if err != nil {
		return clients.SearchResponse{}, fmt.Errorf("git.Grep: %w", err)
	}

	ret := clients.SearchResponse{}
	for _, grepResult := range grepResults {
		ret.Results = append(ret.Results, clients.SearchResult{
			Path: grepResult.FileName,
		})
	}
	ret.Hits = len(grepResults)
	return ret, nil
}

func (c *Client) ListFiles(predicate func(string) (bool, error)) ([]string, error) {
	if c.nativeGit {
		return c.listNativeGitFiles(predicate)
	}

	ref, err := c.gitRepo.Head()
	if err != nil {
		return nil, fmt.Errorf("git.Head: %w", err)
	}

	commit, err := c.gitRepo.CommitObject(ref.Hash())
	if err != nil {
		return nil, fmt.Errorf("git.CommitObject: %w", err)
	}

	tree, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("git.Commit.Tree: %w", err)
	}

	var files []string
	err = tree.Files().ForEach(func(f *object.File) error {
		shouldInclude, err := predicate(f.Name)
		if err != nil {
			return fmt.Errorf("error applying predicate to file %s: %w", f.Name, err)
		}

		if shouldInclude {
			files = append(files, f.Name)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("git.Tree.Files: %w", err)
	}

	return files, nil
}

func (c *Client) GetFileReader(filename string) (io.ReadCloser, error) {
	// Create the full path of the file
	fullPath := filepath.Join(c.tempDir, filename)

	// Read the file
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("os.Open: %w", err)
	}

	return f, nil
}

func (c *Client) IsArchived() (bool, error) {
	return false, clients.ErrUnsupportedFeature
}

func (c *Client) URI() string {
	return c.repo.URI()
}

func (c *Client) Close() error {
	if err := os.RemoveAll(c.tempDir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("os.RemoveAll: %w", err)
	}
	return nil
}

func (c *Client) GetBranch(branch string) (*clients.BranchRef, error) {
	if c.nativeGit {
		if _, err := c.runNativeGit("show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			return nil, fmt.Errorf("git show-ref: %w", err)
		}
		f := false
		return &clients.BranchRef{
			Name:      &branch,
			Protected: &f,
		}, nil
	}

	// Get the branch reference
	ref, err := c.gitRepo.Branch(branch)
	if err != nil {
		return nil, fmt.Errorf("git.Branch: %w", err)
	}

	// Get the commit object
	if err != nil {
		return nil, fmt.Errorf("git.CommitObject: %w", err)
	}
	f := false
	// Create the BranchRef object
	branchRef := &clients.BranchRef{
		Name:      &ref.Name,
		Protected: &f,
	}

	return branchRef, nil
}

func (c *Client) GetCreatedAt() (time.Time, error) {
	if c.nativeGit {
		out, err := c.runNativeGit("log", "--max-count=1", "--format=%ct")
		if err != nil {
			return time.Time{}, err
		}
		unixTime, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("strconv.ParseInt: %w", err)
		}
		return time.Unix(unixTime, 0), nil
	}

	// Retrieve the first commit of the repository
	commitIter, err := c.gitRepo.Log(&git.LogOptions{Order: git.LogOrderCommitterTime})
	if err != nil {
		return time.Time{}, fmt.Errorf("git.Log: %w", err)
	}
	defer commitIter.Close()

	// Iterate through the commits to find the first one
	var firstCommit *object.Commit
	err = commitIter.ForEach(func(c *object.Commit) error {
		firstCommit = c
		return storer.ErrStop
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return time.Time{}, fmt.Errorf("commitIter.ForEach: %w", err)
	}

	if firstCommit == nil {
		return time.Time{}, errNilCommitFound
	}

	// Return the commit time of the first commit
	return firstCommit.Committer.When, nil
}

func (c *Client) GetDefaultBranchName() (string, error) {
	if c.nativeGit {
		if c.nativeGitDefaultBranch != "" {
			return c.nativeGitDefaultBranch, nil
		}
		out, err := c.runNativeGit("symbolic-ref", "--quiet", "--short", "HEAD")
		if err != nil {
			return "", fmt.Errorf("git symbolic-ref: %w", err)
		}
		branch := strings.TrimSpace(string(out))
		if branch == "" {
			return "", errDefaultBranch
		}
		return branch, nil
	}

	headRef, err := c.gitRepo.Head()
	if err != nil {
		return "", fmt.Errorf("git.Head: %w", err)
	}

	// Extract the branch name from the Head reference
	defaultBranch := headRef.Name()
	if defaultBranch == "" {
		return "", errDefaultBranch
	}

	return string(defaultBranch), nil
}

func (c *Client) GetDefaultBranch() (*clients.BranchRef, error) {
	// TODO: Implement this
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) GetOrgRepoClient(ctx context.Context) (clients.RepoClient, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListIssues() ([]clients.Issue, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListLicenses() ([]clients.License, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListReleases() ([]clients.Release, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListContributors() ([]clients.User, error) {
	// TODO: Implement this
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListSuccessfulWorkflowRuns(filename string) ([]clients.WorkflowRun, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListCheckRunsForRef(ref string) ([]clients.CheckRun, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListStatuses(ref string) ([]clients.Status, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListWebhooks() ([]clients.Webhook, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) ListProgrammingLanguages() ([]clients.Language, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) SearchCommits(request clients.SearchCommitsOptions) ([]clients.Commit, error) {
	return nil, clients.ErrUnsupportedFeature
}

func (c *Client) LocalPath() (string, error) {
	return c.tempDir, nil
}

func (c *Client) initNativeGitExisting(commitSHA string) error {
	format, err := c.nativeGitObjectFormat()
	if err != nil {
		return err
	}
	if format != "sha256" {
		return fmt.Errorf("unsupported native git object format %q", format)
	}
	c.nativeGit = true
	if branch, err := c.currentNativeGitBranch(); err == nil {
		c.nativeGitDefaultBranch = branch
	}
	if commitSHA != clients.HeadSHA {
		if _, err := c.runNativeGit("checkout", "--force", commitSHA); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) cloneNativeGit(uri, commitSHA string, commitDepth int) error {
	if err := os.RemoveAll(c.tempDir); err != nil {
		return fmt.Errorf("os.RemoveAll: %w", err)
	}
	if err := os.MkdirAll(c.tempDir, 0o700); err != nil {
		return fmt.Errorf("os.MkdirAll: %w", err)
	}

	args := []string{"clone", "--no-tags"}
	if c.shallowHeadClone && commitSHA == clients.HeadSHA && commitDepth > 0 {
		args = append(args, "--depth", fmt.Sprint(commitDepth), "--single-branch")
	}
	args = append(args, uri, c.tempDir)
	if _, err := runNativeGit("", args...); err != nil {
		return err
	}

	format, err := c.nativeGitObjectFormat()
	if err != nil {
		return err
	}
	if format != "sha256" {
		return fmt.Errorf("unsupported native git object format %q", format)
	}

	c.nativeGit = true
	if branch, err := c.currentNativeGitBranch(); err == nil {
		c.nativeGitDefaultBranch = branch
	}
	if commitSHA != clients.HeadSHA {
		if _, err := c.runNativeGit("checkout", "--force", commitSHA); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) currentNativeGitBranch() (string, error) {
	out, err := c.runNativeGit("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git symbolic-ref: %w", err)
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" {
		return "", errDefaultBranch
	}
	return branch, nil
}

func (c *Client) nativeGitObjectFormat() (string, error) {
	out, err := c.runNativeGit("rev-parse", "--show-object-format")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *Client) listNativeGitCommits() ([]clients.Commit, error) {
	if c.commitDepth <= 0 {
		return nil, nil
	}

	out, err := c.runNativeGit("log", "-n", fmt.Sprint(c.commitDepth), "--format=%H%x00%ct%x00%ae%x00%B%x1e")
	if err != nil {
		return nil, err
	}

	var commits []clients.Commit
	for _, record := range bytes.Split(out, []byte{0x1e}) {
		record = bytes.Trim(record, "\n")
		if len(record) == 0 {
			continue
		}
		parts := bytes.SplitN(record, []byte{0}, 4)
		if len(parts) != 4 {
			return nil, fmt.Errorf("git log: malformed commit record")
		}
		unixTime, err := strconv.ParseInt(string(parts[1]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("strconv.ParseInt: %w", err)
		}
		commits = append(commits, clients.Commit{
			SHA:           string(parts[0]),
			Message:       string(parts[3]),
			CommittedDate: time.Unix(unixTime, 0),
			Committer: clients.User{
				Login: string(parts[2]),
			},
		})
	}
	return commits, nil
}

func (c *Client) listNativeGitFiles(predicate func(string) (bool, error)) ([]string, error) {
	out, err := c.runNativeGit("ls-tree", "-r", "--name-only", "-z", "HEAD")
	if err != nil {
		return nil, err
	}

	var files []string
	for _, rawPath := range bytes.Split(out, []byte{0}) {
		if len(rawPath) == 0 {
			continue
		}
		path := string(rawPath)
		shouldInclude, err := predicate(path)
		if err != nil {
			return nil, fmt.Errorf("error applying predicate to file %s: %w", path, err)
		}
		if shouldInclude {
			files = append(files, path)
		}
	}
	return files, nil
}

func (c *Client) searchNativeGit(request clients.SearchRequest) (clients.SearchResponse, error) {
	if request.Query == "" {
		return clients.SearchResponse{}, errEmptyQuery
	}
	queryRegexp, err := regexp.Compile(request.Query)
	if err != nil {
		return clients.SearchResponse{}, fmt.Errorf("regexp.Compile: %w", err)
	}

	pathRegexp, err := searchPathRegexp(request)
	if err != nil {
		return clients.SearchResponse{}, err
	}
	files, err := c.listNativeGitFiles(func(path string) (bool, error) {
		return pathRegexp == nil || pathRegexp.MatchString(path), nil
	})
	if err != nil {
		return clients.SearchResponse{}, err
	}

	response := clients.SearchResponse{}
	for _, file := range files {
		matched, err := fileContainsRegexp(filepath.Join(c.tempDir, file), queryRegexp)
		if err != nil {
			return clients.SearchResponse{}, err
		}
		if matched {
			response.Results = append(response.Results, clients.SearchResult{Path: file})
		}
	}
	response.Hits = len(response.Results)
	return response, nil
}

func fileContainsRegexp(path string, queryRegexp *regexp.Regexp) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("os.Open: %w", err)
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		if queryRegexp.Match(line) {
			return true, nil
		}
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("bufio.Reader.ReadBytes: %w", err)
		}
	}
}

func searchPathRegexp(request clients.SearchRequest) (*regexp.Regexp, error) {
	var pathExpr string
	switch {
	case request.Path != "" && request.Filename != "":
		pathExpr = filepath.Join(fmt.Sprintf("^%s", request.Path),
			fmt.Sprintf(".*%s$", request.Filename))
	case request.Path != "":
		pathExpr = fmt.Sprintf("^%s", request.Path)
	case request.Filename != "":
		pathExpr = filepath.Join(".*", fmt.Sprintf("%s$", request.Filename))
	}
	if pathExpr == "" {
		return nil, nil
	}
	pathRegexp, err := regexp.Compile(pathExpr)
	if err != nil {
		return nil, fmt.Errorf("regexp.Compile: %w", err)
	}
	return pathRegexp, nil
}

func (c *Client) runNativeGit(args ...string) ([]byte, error) {
	return runNativeGit(c.tempDir, args...)
}

func runNativeGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s",
			strings.Join(redactGitArgs(args), " "), err, redactSensitiveGitText(strings.TrimSpace(stderr.String())))
	}
	return out, nil
}

func redactGitArgs(args []string) []string {
	redacted := make([]string, len(args))
	for i, arg := range args {
		redacted[i] = redactGitArg(arg)
	}
	return redacted
}

func redactGitArg(arg string) string {
	u, err := url.Parse(arg)
	if err == nil && u.Scheme != "" && u.User != nil {
		u.User = url.User("redacted")
		return u.String()
	}
	return redactSensitiveGitText(arg)
}

func redactSensitiveGitText(text string) string {
	return urlUserinfoPattern.ReplaceAllString(text, "$1redacted@")
}

func isSHA256ObjectFormatError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "object-format=sha256") ||
		(strings.Contains(msg, "no space after hash") && strings.Contains(msg, "sha256")) ||
		(strings.Contains(msg, "extensions.objectFormat") && strings.Contains(msg, "sha256"))
}

var urlUserinfoPattern = regexp.MustCompile(`(?i)\b((?:https?|ssh)://)[^\s/@]+@`)
