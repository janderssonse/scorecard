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
	"time"

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoPullRequest struct {
	Number   int             `json:"number"`
	Merged   bool            `json:"merged"`
	MergedAt time.Time       `json:"merged_at"`
	Head     forgejoPRBranch `json:"head"`
	User     forgejoUser     `json:"user"`
	MergedBy forgejoUser     `json:"merged_by"`
	Labels   []forgejoLabel  `json:"labels"`
}

type forgejoPullReview struct {
	User      forgejoUser `json:"user"`
	State     string      `json:"state"`
	Stale     bool        `json:"stale"`
	Dismissed bool        `json:"dismissed"`
}

type forgejoPRBranch struct {
	SHA string `json:"sha"`
}

type forgejoLabel struct {
	Name string `json:"name"`
}

func (c *Client) listCommits() ([]clients.Commit, error) {
	c.commitsOnce.Do(func() {
		commits, err := c.git.ListCommits()
		if err != nil {
			c.commitsErr = err
			return
		}
		c.commits = append([]clients.Commit(nil), commits...)
		if !c.hasAPI() {
			return
		}

		for i := range c.commits {
			pr, err := c.getPullRequestForCommit(c.commits[i].SHA)
			if err != nil {
				c.commitsErr = fmt.Errorf("Forgejo commit pull request: %w", err)
				return
			}
			if pr != nil {
				c.commits[i].AssociatedMergeRequest = *pr
			}
		}
	})
	if c.commitsErr != nil {
		return nil, c.commitsErr
	}
	return c.commits, nil
}

func (c *Client) getPullRequestForCommit(sha string) (*clients.PullRequest, error) {
	var apiPR forgejoPullRequest
	if err := c.getJSON(c.repoAPIPath("commits/"+url.PathEscape(sha)+"/pull"), nil, &apiPR); err != nil {
		var httpErr forgejoHTTPError
		if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
			httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
			return nil, nil
		}
		return nil, err
	}

	if !apiPR.Merged || apiPR.MergedAt.IsZero() {
		return nil, nil
	}
	headSHA := apiPR.Head.SHA
	if headSHA == "" {
		headSHA = sha
	}
	pr := clients.PullRequest{
		Number:   apiPR.Number,
		MergedAt: apiPR.MergedAt,
		HeadSHA:  headSHA,
		Author:   apiPR.User.toClientUser(),
		MergedBy: apiPR.MergedBy.toClientUser(),
	}
	for _, label := range apiPR.Labels {
		pr.Labels = append(pr.Labels, clients.Label{Name: label.Name})
	}
	reviews, err := c.listPullRequestReviews(apiPR.Number)
	if err != nil {
		return nil, err
	}
	pr.Reviews = reviews
	return &pr, nil
}

func (c *Client) listPullRequestReviews(number int) ([]clients.Review, error) {
	if number == 0 {
		return nil, nil
	}

	var reviews []clients.Review
	for page := 1; ; page++ {
		query := url.Values{}
		query.Set("limit", fmt.Sprint(forgejoPageSize))
		query.Set("page", fmt.Sprint(page))

		var apiReviews []forgejoPullReview
		apiPath := c.repoAPIPath("pulls/" + url.PathEscape(fmt.Sprint(number)) + "/reviews")
		headers, err := c.getJSONWithHeaders(apiPath, query, &apiReviews)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				return nil, nil
			}
			return nil, fmt.Errorf("Forgejo ListPullRequestReviews: %w", err)
		}

		for _, apiReview := range apiReviews {
			if apiReview.Stale || apiReview.Dismissed || apiReview.State == "" {
				continue
			}
			login := apiReview.User.login()
			if login == "" {
				continue
			}
			reviews = append(reviews, clients.Review{
				State: apiReview.State,
				Author: &clients.User{
					ID:    apiReview.User.ID,
					Login: login,
				},
			})
		}
		if !hasNextForgejoPage(headers, len(apiReviews)) {
			break
		}
	}
	return reviews, nil
}
