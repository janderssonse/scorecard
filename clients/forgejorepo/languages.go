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

	"github.com/ossf/scorecard/v5/clients"
)

func (c *Client) listProgrammingLanguages() ([]clients.Language, error) {
	c.languagesOnce.Do(func() {
		if !c.hasAPI() {
			c.languages = []clients.Language{{Name: clients.All, NumLines: 1}}
			return
		}

		apiLanguages := map[clients.LanguageName]int{}
		if err := c.getJSON(c.repoAPIPath("languages"), nil, &apiLanguages); err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusUnauthorized ||
				httpErr.status == http.StatusForbidden || httpErr.status == http.StatusNotFound) {
				// Language data is an accuracy optimization. Keep the previous
				// broad scan behavior when the endpoint is unavailable.
				c.languages = []clients.Language{{Name: clients.All, NumLines: 1}}
				return
			}
			c.languagesErr = fmt.Errorf("Forgejo ListProgrammingLanguages: %w", err)
			return
		}

		for language, numLines := range apiLanguages {
			c.languages = append(c.languages, clients.Language{
				Name:     language,
				NumLines: numLines,
			})
		}
	})
	return c.languages, c.languagesErr
}
