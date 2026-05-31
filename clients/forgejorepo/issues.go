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
	"strings"
	"time"

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoIssue struct {
	User        forgejoUser `json:"user"`
	HTMLURL     string      `json:"html_url"`
	URL         string      `json:"url"`
	Number      int         `json:"number"`
	Comments    int         `json:"comments"`
	CreatedAt   time.Time   `json:"created_at"`
	PullRequest *struct{}   `json:"pull_request"`
}

type forgejoIssueComment struct {
	User      forgejoUser `json:"user"`
	CreatedAt time.Time   `json:"created_at"`
}

func (c *Client) listIssues() ([]clients.Issue, error) {
	if err := c.requireHEAD("ListIssues"); err != nil {
		return nil, err
	}

	c.issuesOnce.Do(func() {
		query := url.Values{}
		query.Set("state", "all")
		query.Set("type", "issues")
		query.Set("limit", fmt.Sprint(forgejoPageSize))
		query.Set("since", time.Now().AddDate(0, 0, -maintainedIssueLookbackDays).Format(time.RFC3339))

		publicMembers, err := c.getPublicMemberLogins()
		if err != nil {
			c.issuesErr = err
			return
		}
		for page := 1; ; page++ {
			var apiIssues []forgejoIssue
			headers, err := c.getPagedJSON(c.repoAPIPath("issues"), query, page, &apiIssues)
			if err != nil {
				var httpErr forgejoHTTPError
				if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
					httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
					return
				}
				c.issuesErr = fmt.Errorf("Forgejo ListIssues: %w", err)
				return
			}

			for _, apiIssue := range apiIssues {
				if apiIssue.PullRequest != nil {
					continue
				}

				createdAt := apiIssue.CreatedAt
				uri := apiIssue.HTMLURL
				if uri == "" {
					uri = apiIssue.URL
				}
				login := apiIssue.User.login()
				issue := clients.Issue{
					URI:       &uri,
					CreatedAt: &createdAt,
					Author: &clients.User{
						ID:    apiIssue.User.ID,
						Login: login,
					},
					AuthorAssociation: c.repoAssociation(login, publicMembers),
				}
				if apiIssue.Number != 0 && apiIssue.Comments > 0 {
					comments, err := c.listIssueComments(apiIssue.Number, publicMembers)
					if err != nil {
						c.issuesErr = err
						return
					}
					issue.Comments = comments
				}
				c.issues = append(c.issues, issue)
			}

			if !hasNextForgejoPage(headers, len(apiIssues)) {
				break
			}
		}
	})
	if c.issuesErr != nil {
		return nil, c.issuesErr
	}
	return c.issues, nil
}

func (c *Client) listIssueComments(number int, publicMembers map[string]bool) ([]clients.IssueComment, error) {
	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))
	query.Set("since", time.Now().AddDate(0, 0, -maintainedIssueLookbackDays).Format(time.RFC3339))

	apiPath := c.repoAPIPath("issues/" + url.PathEscape(fmt.Sprint(number)) + "/comments")
	var comments []clients.IssueComment
	for page := 1; ; page++ {
		var apiComments []forgejoIssueComment
		headers, err := c.getPagedJSON(apiPath, query, page, &apiComments)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				return nil, nil
			}
			return nil, fmt.Errorf("Forgejo ListIssueComments: %w", err)
		}

		for _, apiComment := range apiComments {
			createdAt := apiComment.CreatedAt
			login := apiComment.User.login()
			comments = append(comments, clients.IssueComment{
				CreatedAt: &createdAt,
				Author: &clients.User{
					ID:    apiComment.User.ID,
					Login: login,
				},
				AuthorAssociation: c.repoAssociation(login, publicMembers),
			})
		}

		if !hasNextForgejoPage(headers, len(apiComments)) {
			break
		}
	}
	return comments, nil
}

func (c *Client) getPublicMemberLogins() (map[string]bool, error) {
	c.publicMembersOnce.Do(func() {
		c.publicMemberLogins = map[string]bool{}
		query := url.Values{}
		query.Set("limit", fmt.Sprint(forgejoPageSize))

		for page := 1; ; page++ {
			var users []forgejoUser
			headers, err := c.getPagedJSON(c.orgAPIPath("public_members"), query, page, &users)
			if err != nil {
				var httpErr forgejoHTTPError
				if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
					httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
					// User-owned repositories and private org membership do not expose this endpoint.
					return
				}
				c.publicMemberErr = fmt.Errorf("Forgejo ListPublicMembers: %w", err)
				return
			}
			for _, user := range users {
				login := user.login()
				if login != "" {
					c.publicMemberLogins[strings.ToLower(login)] = true
				}
			}

			if !hasNextForgejoPage(headers, len(users)) {
				break
			}
		}
	})
	return c.publicMemberLogins, c.publicMemberErr
}

func (c *Client) repoAssociation(login string, publicMembers map[string]bool) *clients.RepoAssociation {
	if login == "" || c.repourl == nil {
		return nil
	}

	var association clients.RepoAssociation
	switch {
	case strings.EqualFold(login, c.repourl.owner):
		association = clients.RepoAssociationOwner
	case publicMembers[strings.ToLower(login)]:
		association = clients.RepoAssociationMember
	default:
		return nil
	}
	return &association
}
