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
	"net/http"
	"net/url"

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoCommitResponse struct {
	Author    forgejoUser `json:"author"`
	Committer forgejoUser `json:"committer"`
}

func (c *Client) listContributors() ([]clients.User, error) {
	if !c.hasAPI() || c.authToken() == "" {
		return nil, fmt.Errorf("ListContributors (Forgejo): %w", clients.ErrUnsupportedFeature)
	}
	if err := c.requireHEAD("ListContributors"); err != nil {
		return nil, err
	}

	query := url.Values{}
	commitDepth := c.commitDepth
	if commitDepth <= 0 {
		commitDepth = defaultCommitDepth
	}
	limit := commitDepth
	if limit > forgejoPageSize {
		limit = forgejoPageSize
	}
	query.Set("limit", fmt.Sprint(limit))
	query.Set("stat", "false")
	query.Set("verification", "false")
	query.Set("files", "false")

	var apiCommits []forgejoCommitResponse
	for page := 1; len(apiCommits) < commitDepth; page++ {
		var apiPageCommits []forgejoCommitResponse
		headers, err := c.getPagedJSON(c.repoAPIPath("commits"), query, page, &apiPageCommits)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusForbidden ||
				httpErr.status == http.StatusUnauthorized) {
				return nil, fmt.Errorf("ListContributors commits (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			return nil, fmt.Errorf("Forgejo ListContributors commits: %w", err)
		}

		apiCommits = append(apiCommits, apiPageCommits...)
		if len(apiCommits) >= commitDepth {
			apiCommits = apiCommits[:commitDepth]
			break
		}
		if !hasNextForgejoPage(headers, len(apiPageCommits)) {
			break
		}
	}

	contributorsByLogin := map[string]clients.User{}
	for _, apiCommit := range apiCommits {
		user := apiCommit.Author
		if user.login() == "" {
			user = apiCommit.Committer
		}
		login := user.login()
		if login == "" {
			continue
		}
		contributor := contributorsByLogin[login]
		contributor.ID = user.ID
		contributor.Login = login
		contributor.NumContributions++
		contributorsByLogin[login] = contributor
	}

	contributors := make([]clients.User, 0, len(contributorsByLogin))
	for _, contributor := range contributorsByLogin {
		orgs, err := c.listUserOrgs(contributor.Login)
		if err != nil {
			return nil, err
		}
		contributor.Organizations = orgs
		contributors = append(contributors, contributor)
	}
	return contributors, nil
}

func (c *Client) listUserOrgs(login string) ([]clients.User, error) {
	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))

	var orgs []clients.User
	for page := 1; ; page++ {
		var apiOrgs []forgejoUser
		headers, err := c.getPagedJSON("/api/v1/users/"+url.PathEscape(login)+"/orgs", query, page, &apiOrgs)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusForbidden ||
				httpErr.status == http.StatusUnauthorized) {
				return nil, fmt.Errorf("ListContributors user orgs (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			if errors.As(err, &httpErr) && httpErr.status == http.StatusNotFound {
				return nil, nil
			}
			return nil, fmt.Errorf("Forgejo ListContributors user orgs: %w", err)
		}

		for _, apiOrg := range apiOrgs {
			if login := apiOrg.login(); login != "" {
				orgs = append(orgs, clients.User{ID: apiOrg.ID, Login: login})
			}
		}

		if !hasNextForgejoPage(headers, len(apiOrgs)) {
			break
		}
	}
	return orgs, nil
}
