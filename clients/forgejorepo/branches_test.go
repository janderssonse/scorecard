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

func TestClientGetDefaultBranchNameUsesForgejoAPI(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo":
			fmt.Fprint(w, `{"default_branch":"main"}`)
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

	branch, err := client.GetDefaultBranchName()
	if err != nil {
		t.Fatalf("GetDefaultBranchName() failed: %v", err)
	}
	if branch != "main" {
		t.Fatalf("GetDefaultBranchName() = %q, want main", branch)
	}
}

func TestClientGetBranch(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/branches/main":
			fmt.Fprint(w, `{"name":"main","protected":true,"required_approvals":1,"enable_status_check":true,"status_check_contexts":["ci/test"],"effective_branch_protection_name":"main"}`)
		case "/api/v1/repos/owner/repo/branch_protections/main":
			fmt.Fprint(w, `{"rule_name":"main","apply_to_admins":true,"block_on_outdated_branch":true,"dismiss_stale_approvals":true,"enable_push":false,"enable_status_check":true,"required_approvals":2,"status_check_contexts":["ci/test","lint"]}`)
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

	branch, err := client.GetBranch("main")
	if err != nil {
		t.Fatalf("GetBranch() failed: %v", err)
	}
	if branch.Name == nil || *branch.Name != "main" {
		t.Fatalf("GetBranch().Name = %v, want main", branch.Name)
	}
	if branch.Protected == nil || !*branch.Protected {
		t.Fatalf("GetBranch().Protected = %v, want true", branch.Protected)
	}
	if branch.BranchProtectionRule.AllowDeletions == nil || *branch.BranchProtectionRule.AllowDeletions {
		t.Fatalf("AllowDeletions = %v, want false", branch.BranchProtectionRule.AllowDeletions)
	}
	if branch.BranchProtectionRule.AllowForcePushes == nil || *branch.BranchProtectionRule.AllowForcePushes {
		t.Fatalf("AllowForcePushes = %v, want false", branch.BranchProtectionRule.AllowForcePushes)
	}
	if branch.BranchProtectionRule.EnforceAdmins == nil || !*branch.BranchProtectionRule.EnforceAdmins {
		t.Fatalf("EnforceAdmins = %v, want true", branch.BranchProtectionRule.EnforceAdmins)
	}
	if got := branch.BranchProtectionRule.PullRequestRule.RequiredApprovingReviewCount; got == nil || *got != 2 {
		t.Fatalf("RequiredApprovingReviewCount = %v, want 2", got)
	}
	if got := branch.BranchProtectionRule.PullRequestRule.DismissStaleReviews; got == nil || !*got {
		t.Fatalf("DismissStaleReviews = %v, want true", got)
	}
	if got := branch.BranchProtectionRule.PullRequestRule.Required; got == nil || !*got {
		t.Fatalf("PullRequestRule.Required = %v, want true", got)
	}
	if got := branch.BranchProtectionRule.CheckRules.UpToDateBeforeMerge; got == nil || !*got {
		t.Fatalf("UpToDateBeforeMerge = %v, want true", got)
	}
	if got := branch.BranchProtectionRule.CheckRules.Contexts; len(got) != 2 || got[0] != "ci/test" || got[1] != "lint" {
		t.Fatalf("Contexts = %v, want ci/test and lint", got)
	}
}

func TestClientGetBranchDoesNotTreatStatusChecksAsRequiredPRs(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/branches/main":
			fmt.Fprint(w, `{"name":"main","protected":true,"required_approvals":0,"enable_status_check":true,"status_check_contexts":["ci/test"],"effective_branch_protection_name":"main"}`)
		case "/api/v1/repos/owner/repo/branch_protections/main":
			fmt.Fprint(w, `{"rule_name":"main","enable_push":true,"enable_status_check":true,"required_approvals":0,"status_check_contexts":["ci/test"]}`)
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

	branch, err := client.GetBranch("main")
	if err != nil {
		t.Fatalf("GetBranch() failed: %v", err)
	}
	if got := branch.BranchProtectionRule.PullRequestRule.Required; got == nil || *got {
		t.Fatalf("PullRequestRule.Required = %v, want false", got)
	}
}

func TestClientGetBranchUsesPublicBranchMetadataWhenProtectionEndpointUnauthorized(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/branches/main":
			fmt.Fprint(w, `{"name":"main","protected":true,"required_approvals":1,"enable_status_check":true,"status_check_contexts":["ci/test"],"effective_branch_protection_name":"main"}`)
		case "/api/v1/repos/owner/repo/branch_protections/main":
			http.Error(w, "unauthorized", http.StatusUnauthorized)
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

	branch, err := client.GetBranch("main")
	if err != nil {
		t.Fatalf("GetBranch() failed: %v", err)
	}
	if got := branch.BranchProtectionRule.PullRequestRule.RequiredApprovingReviewCount; got == nil || *got != 1 {
		t.Fatalf("RequiredApprovingReviewCount = %v, want public count 1", got)
	}
	if got := branch.BranchProtectionRule.CheckRules.Contexts; len(got) != 1 || got[0] != "ci/test" {
		t.Fatalf("Contexts = %v, want public ci/test context", got)
	}
}
