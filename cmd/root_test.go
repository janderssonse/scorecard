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

package cmd

import (
	"testing"

	"github.com/ossf/scorecard/v5/clients"
)

func TestMakeRepoSupportsForgejoCodeberg(t *testing.T) {
	t.Parallel()

	repo, err := makeRepo("codeberg.org/forgejo/forgejo")
	if err != nil {
		t.Fatalf("makeRepo() failed: %v", err)
	}
	if repo.Type() != clients.RepoTypeForgejo {
		t.Fatalf("repo.Type() = %s, want %s", repo.Type(), clients.RepoTypeForgejo)
	}
	if repo.URI() != "codeberg.org/forgejo/forgejo" {
		t.Fatalf("repo.URI() = %s, want codeberg.org/forgejo/forgejo", repo.URI())
	}
}

func TestMakeRepoKeepsBareRepoAsGitHub(t *testing.T) {
	t.Parallel()

	repo, err := makeRepo("ossf/scorecard")
	if err != nil {
		t.Fatalf("makeRepo() failed: %v", err)
	}
	if repo.Type() != clients.RepoTypeGitHub {
		t.Fatalf("repo.Type() = %s, want %s", repo.Type(), clients.RepoTypeGitHub)
	}
}
