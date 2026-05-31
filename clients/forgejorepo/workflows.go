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

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoActionRunsResponse struct {
	WorkflowRuns []forgejoActionRun `json:"workflow_runs"`
}

type forgejoActionRun struct {
	CommitSHA  string `json:"commit_sha"`
	HTMLURL    string `json:"html_url"`
	URL        string `json:"url"`
	Status     string `json:"status"`
	WorkflowID string `json:"workflow_id"`
}

func (r forgejoActionRun) runURL() string {
	if r.HTMLURL != "" {
		return r.HTMLURL
	}
	return r.URL
}

func (c *Client) listSuccessfulWorkflowRuns(filename string) ([]clients.WorkflowRun, error) {
	if err := c.requireHEAD("ListSuccessfulWorkflowRuns"); err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))
	query.Set("status", "success")
	query.Set("workflow_id", filename)

	var runs []clients.WorkflowRun
	for page := 1; ; page++ {
		var apiRuns forgejoActionRunsResponse
		headers, err := c.getPagedJSON(c.repoAPIPath("actions/runs"), query, page, &apiRuns)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				return nil, fmt.Errorf("ListSuccessfulWorkflowRuns (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			return nil, fmt.Errorf("Forgejo ListSuccessfulWorkflowRuns: %w", err)
		}

		for _, apiRun := range apiRuns.WorkflowRuns {
			if apiRun.WorkflowID != "" && apiRun.WorkflowID != filename {
				continue
			}
			if apiRun.Status != "" && !strings.EqualFold(apiRun.Status, "success") {
				continue
			}
			headSHA := apiRun.CommitSHA
			runs = append(runs, clients.WorkflowRun{
				HeadSHA: &headSHA,
				URL:     apiRun.runURL(),
			})
		}

		if !hasNextForgejoPage(headers, len(apiRuns.WorkflowRuns)) {
			break
		}
	}
	return runs, nil
}
