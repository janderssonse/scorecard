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

package github

import (
	"io"
	"os"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/clients"
	mockrepo "github.com/ossf/scorecard/v5/clients/mockclients"
)

func TestPackagingScansForgejoWorkflowDirectory(t *testing.T) {
	t.Parallel()

	const workflowPath = ".forgejo/workflows/github-workflow-packaging-npm.yaml"
	ctrl := gomock.NewController(t)
	mockRepoClient := mockrepo.NewMockRepoClient(ctrl)
	mockRepo := mockrepo.NewMockRepo(ctrl)
	mockRepo.EXPECT().Type().Return(clients.RepoTypeForgejo).AnyTimes()
	mockRepoClient.EXPECT().ListFiles(gomock.Any()).DoAndReturn(func(predicate func(string) (bool, error)) ([]string, error) {
		ok, err := predicate(workflowPath)
		if err != nil || !ok {
			return nil, err
		}
		return []string{workflowPath}, nil
	}).AnyTimes()
	mockRepoClient.EXPECT().GetFileReader(workflowPath).DoAndReturn(func(string) (io.ReadCloser, error) {
		return os.Open("../../testdata/.github/workflows/github-workflow-packaging-npm.yaml")
	})
	mockRepoClient.EXPECT().ListSuccessfulWorkflowRuns("github-workflow-packaging-npm.yaml").Return([]clients.WorkflowRun{
		{URL: "https://forgejo.example/owner/repo/actions/runs/1"},
	}, nil)

	data, err := Packaging(&checker.CheckRequest{RepoClient: mockRepoClient, Repo: mockRepo})
	if err != nil {
		t.Fatalf("Packaging() failed: %v", err)
	}
	if len(data.Packages) == 0 {
		t.Fatal("Packaging() returned no packages, want Forgejo workflow package")
	}
	found := false
	for _, pkg := range data.Packages {
		if pkg.File != nil && pkg.File.Path == workflowPath && len(pkg.Runs) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("Packaging() packages = %+v, want package for %s", data.Packages, workflowPath)
	}
}

func TestPackagingDoesNotScanForgejoWorkflowsForGitHubRepo(t *testing.T) {
	t.Parallel()

	const workflowPath = ".forgejo/workflows/github-workflow-packaging-npm.yaml"
	ctrl := gomock.NewController(t)
	mockRepoClient := mockrepo.NewMockRepoClient(ctrl)
	mockRepoClient.EXPECT().ListFiles(gomock.Any()).DoAndReturn(func(predicate func(string) (bool, error)) ([]string, error) {
		ok, err := predicate(workflowPath)
		if err != nil {
			return nil, err
		}
		if ok {
			return []string{workflowPath}, nil
		}
		return nil, nil
	}).AnyTimes()
	mockRepoClient.EXPECT().GetFileReader(gomock.Any()).DoAndReturn(func(path string) (io.ReadCloser, error) {
		t.Fatalf("GetFileReader(%q) called, want no Forgejo workflow reads", path)
		return io.NopCloser(strings.NewReader("")), nil
	}).AnyTimes()

	data, err := Packaging(&checker.CheckRequest{RepoClient: mockRepoClient})
	if err != nil {
		t.Fatalf("Packaging() failed: %v", err)
	}
	if len(data.Packages) != 0 {
		t.Fatalf("Packaging() packages = %+v, want none", data.Packages)
	}
}
