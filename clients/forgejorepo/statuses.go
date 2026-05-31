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

type forgejoCommitStatus struct {
	State     string `json:"status"`
	Context   string `json:"context"`
	URL       string `json:"url"`
	TargetURL string `json:"target_url"`
}

func (c *Client) listStatuses(ref string) ([]clients.Status, error) {
	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))

	var statuses []clients.Status
	for page := 1; ; page++ {
		var apiStatuses []forgejoCommitStatus
		headers, err := c.getPagedJSON(c.repoAPIPath("commits/"+url.PathEscape(ref)+"/statuses"), query, page, &apiStatuses)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				return nil, fmt.Errorf("ListStatuses (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			return nil, fmt.Errorf("Forgejo ListStatuses: %w", err)
		}

		for _, apiStatus := range apiStatuses {
			statuses = append(statuses, clients.Status{
				State:     apiStatus.State,
				Context:   apiStatus.Context,
				URL:       apiStatus.URL,
				TargetURL: apiStatus.TargetURL,
			})
		}

		if !hasNextForgejoPage(headers, len(apiStatuses)) {
			break
		}
	}
	return statuses, nil
}
