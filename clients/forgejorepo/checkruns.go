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

func (c *Client) listCheckRunsForRef(ref string) ([]clients.CheckRun, error) {
	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))
	query.Set("head_sha", ref)

	var runs []clients.CheckRun
	for page := 1; ; page++ {
		var apiRuns forgejoActionRunsResponse
		headers, err := c.getPagedJSON(c.repoAPIPath("actions/runs"), query, page, &apiRuns)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				return nil, fmt.Errorf("ListCheckRunsForRef (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			return nil, fmt.Errorf("Forgejo ListCheckRunsForRef: %w", err)
		}

		for _, apiRun := range apiRuns.WorkflowRuns {
			if apiRun.CommitSHA != "" && apiRun.CommitSHA != ref {
				continue
			}
			status, conclusion := forgejoActionStatus(apiRun.Status)
			runs = append(runs, clients.CheckRun{
				Status:     status,
				Conclusion: conclusion,
				URL:        apiRun.runURL(),
				App: clients.CheckRunApp{
					Slug: forgejoActionsSlug,
				},
			})
		}

		if !hasNextForgejoPage(headers, len(apiRuns.WorkflowRuns)) {
			break
		}
	}
	return runs, nil
}

func forgejoActionStatus(status string) (string, string) {
	// Scorecard check-run consumers expect GitHub-style status/conclusion pairs.
	switch status {
	case "success":
		return "completed", "success"
	case "failure":
		return "completed", "failure"
	case "cancelled":
		return "completed", "cancelled"
	case "skipped":
		return "completed", "skipped"
	case "blocked":
		return "completed", "action_required"
	case "waiting", "pending", "queued", "requested":
		return "queued", ""
	case "running", "in_progress":
		return "in_progress", ""
	default:
		return status, ""
	}
}
