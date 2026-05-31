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
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/ossf/scorecard/v5/clients"
)

func TestRepoURLIsValid(t *testing.T) {
	tests := []struct {
		name      string
		inputURL  string
		envHost   string
		wantURI   string
		expected  Repo
		wantError bool
	}{
		{
			name:     "codeberg without scheme",
			inputURL: "codeberg.org/forgejo/forgejo",
			expected: Repo{
				scheme: "https",
				host:   "codeberg.org",
				owner:  "forgejo",
				repo:   "forgejo",
			},
		},
		{
			name:     "codeberg with scheme",
			inputURL: "https://codeberg.org/forgejo/forgejo",
			expected: Repo{
				scheme: "https",
				host:   "codeberg.org",
				owner:  "forgejo",
				repo:   "forgejo",
			},
		},
		{
			name:     "codeberg with trailing slash",
			inputURL: "https://codeberg.org/forgejo/forgejo/",
			expected: Repo{
				scheme: "https",
				host:   "codeberg.org",
				owner:  "forgejo",
				repo:   "forgejo",
			},
		},
		{
			name:     "codeberg clone url suffix",
			inputURL: "https://codeberg.org/forgejo/forgejo.git",
			expected: Repo{
				scheme: "https",
				host:   "codeberg.org",
				owner:  "forgejo",
				repo:   "forgejo",
			},
		},
		{
			name:      "bare owner repo is not accepted",
			inputURL:  "forgejo/forgejo",
			expected:  Repo{},
			wantError: true,
		},
		{
			name:     "github host is not forgejo",
			inputURL: "github.com/ossf/scorecard",
			expected: Repo{
				scheme: "https",
				host:   "github.com",
				owner:  "ossf",
				repo:   "scorecard",
			},
			wantError: true,
		},
		{
			name:     "configured forgejo host",
			inputURL: "forgejo.example.org/owner/repo",
			envHost:  "forgejo.example.org",
			expected: Repo{
				scheme: "https",
				host:   "forgejo.example.org",
				owner:  "owner",
				repo:   "repo",
			},
		},
		{
			name:     "configured forgejo host with path",
			inputURL: "forgejo.example.org/git/owner/repo",
			envHost:  "https://forgejo.example.org/git/",
			expected: Repo{
				scheme: "https",
				host:   "forgejo.example.org/git",
				owner:  "owner",
				repo:   "repo",
			},
		},
		{
			name:     "configured forgejo host with http path",
			inputURL: "forgejo.example.org/git/owner/repo",
			envHost:  "http://forgejo.example.org/git/",
			wantURI:  "http://forgejo.example.org/git/owner/repo",
			expected: Repo{
				scheme: "http",
				host:   "forgejo.example.org/git",
				owner:  "owner",
				repo:   "repo",
			},
		},
		{
			name:      "configured host path requires segment boundary",
			inputURL:  "forgejo.example.org/gitlab/repo",
			envHost:   "https://forgejo.example.org/git/",
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envHost != "" {
				t.Setenv("FORGEJO_HOST", tt.envHost)
			}

			var repo Repo
			parseErr := repo.parse(tt.inputURL)
			if parseErr != nil && !tt.wantError {
				t.Fatalf("Repo.parse() error = %v", parseErr)
			}

			validErr := repo.IsValid()
			if (parseErr != nil || validErr != nil) != tt.wantError {
				t.Fatalf("Repo.IsValid() error = %v, parseErr = %v, wantError %v", validErr, parseErr, tt.wantError)
			}

			if tt.wantError {
				return
			}

			if diff := cmp.Diff(tt.expected, repo, cmpopts.IgnoreUnexported(Repo{})); diff != "" {
				t.Errorf("Repo mismatch (-want +got):\n%s", diff)
			}
			if repo.Type() != clients.RepoTypeForgejo {
				t.Errorf("repo.Type() = %s, want %s", repo.Type(), clients.RepoTypeForgejo)
			}
			if tt.wantURI != "" && repo.URI() != tt.wantURI {
				t.Errorf("repo.URI() = %q, want %q", repo.URI(), tt.wantURI)
			}
		})
	}
}

func TestMakeForgejoRepo(t *testing.T) {
	tests := []struct {
		name      string
		inputURL  string
		envHost   string
		wantError bool
	}{
		{
			name:     "codeberg",
			inputURL: "codeberg.org/forgejo/forgejo",
		},
		{
			name:      "bare owner repo",
			inputURL:  "forgejo/forgejo",
			wantError: true,
		},
		{
			name:      "github",
			inputURL:  "github.com/ossf/scorecard",
			wantError: true,
		},
		{
			name:     "configured host",
			inputURL: "forgejo.example.org/owner/repo",
			envHost:  "forgejo.example.org",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envHost != "" {
				t.Setenv("FORGEJO_HOST", tt.envHost)
			}

			repo, err := MakeForgejoRepo(tt.inputURL)
			if (err != nil) != tt.wantError {
				t.Fatalf("MakeForgejoRepo() error = %v, wantError %v", err, tt.wantError)
			}
			if tt.wantError {
				return
			}
			if repo.Type() != clients.RepoTypeForgejo {
				t.Errorf("repo.Type() = %s, want %s", repo.Type(), clients.RepoTypeForgejo)
			}
		})
	}
}
