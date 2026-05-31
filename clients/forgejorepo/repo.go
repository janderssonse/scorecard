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
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

const defaultCodebergHost = "codeberg.org"

var errInvalidForgejoRepoURL = errors.New("repo is not a forgejo repo")

// Repo identifies a Forgejo-hosted repository.
type Repo struct {
	scheme            string
	host, owner, repo string
	metadata          []string
}

func (r *Repo) parse(input string) error {
	parts := strings.Split(input, "/")
	if len(parts) == 2 {
		return sce.WithMessage(sce.ErrInvalidURL, fmt.Sprintf("forgejo repo must specify host: %s", input))
	}
	if len(parts) < 3 {
		return sce.WithMessage(sce.ErrInvalidURL, fmt.Sprintf("%s. Expected full repository url", input))
	}

	u, err := url.Parse(withDefaultScheme(input))
	if err != nil {
		return sce.WithMessage(sce.ErrScorecardInternal, fmt.Sprintf("url.Parse: %v", err))
	}

	fixupConfiguredHost(u)

	path := strings.Trim(u.Path, "/")
	path = strings.TrimSuffix(path, ".git")
	pathParts := strings.Split(path, "/")
	if len(pathParts) != 2 {
		return sce.WithMessage(sce.ErrInvalidURL, fmt.Sprintf("%s. Expected full repository url", input))
	}

	r.scheme, r.host, r.owner, r.repo = u.Scheme, u.Host, pathParts[0], pathParts[1]
	return nil
}

func withDefaultScheme(uri string) string {
	if strings.Contains(uri, "://") {
		return uri
	}
	return "https://" + uri
}

func fixupConfiguredHost(u *url.URL) {
	configured := os.Getenv("FORGEJO_HOST")
	if configured == "" {
		return
	}

	configuredURL, err := url.Parse(withDefaultScheme(configured))
	if err != nil || configuredURL.Host != u.Host {
		return
	}

	configuredPath := strings.TrimRight(configuredURL.Path, "/")
	if configuredPath == "" {
		return
	}
	if u.Path != configuredPath && !strings.HasPrefix(u.Path, configuredPath+"/") {
		return
	}

	u.Scheme = configuredURL.Scheme
	u.Host = configuredURL.Host + configuredPath
	u.Path = strings.TrimPrefix(u.Path, configuredPath)
}

func (r *Repo) URI() string {
	if r.scheme != "" && !strings.EqualFold(r.scheme, "https") {
		return fmt.Sprintf("%s://%s/%s/%s", r.scheme, r.host, r.owner, r.repo)
	}
	return fmt.Sprintf("%s/%s/%s", r.host, r.owner, r.repo)
}

func (r *Repo) Host() string {
	return r.host
}

func (r *Repo) String() string {
	return fmt.Sprintf("%s-%s-%s", r.host, r.owner, r.repo)
}

func (r *Repo) IsValid() error {
	if strings.TrimSpace(r.owner) == "" || strings.TrimSpace(r.repo) == "" {
		return sce.WithMessage(sce.ErrInvalidURL, "expected full repository url: "+r.URI())
	}

	if isSupportedHost(r.host) {
		return nil
	}

	return fmt.Errorf("%w: %s", errInvalidForgejoRepoURL, r.host)
}

func isSupportedHost(host string) bool {
	if strings.EqualFold(host, defaultCodebergHost) {
		return true
	}
	configured := os.Getenv("FORGEJO_HOST")
	return configured != "" && strings.EqualFold(host, normalizedHost(configured))
}

func normalizedHost(host string) string {
	u, err := url.Parse(withDefaultScheme(host))
	if err != nil {
		return host
	}
	return u.Host + strings.TrimRight(u.Path, "/")
}

func (r *Repo) AppendMetadata(metadata ...string) {
	r.metadata = append(r.metadata, metadata...)
}

func (r *Repo) Metadata() []string {
	return r.metadata
}

func (r *Repo) Type() clients.RepoType {
	return clients.RepoTypeForgejo
}

func (r *Repo) Path() string {
	return fmt.Sprintf("%s/%s", r.owner, r.repo)
}

// MakeForgejoRepo parses a Forgejo repository URL.
func MakeForgejoRepo(input string) (clients.Repo, error) {
	var repo Repo
	if err := repo.parse(input); err != nil {
		return nil, fmt.Errorf("error during parse: %w", err)
	}
	if err := repo.IsValid(); err != nil {
		return nil, fmt.Errorf("error in IsValid: %w", err)
	}
	return &repo, nil
}
