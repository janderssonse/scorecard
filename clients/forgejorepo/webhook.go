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

type forgejoWebhook struct {
	ID                  int64             `json:"id"`
	URL                 string            `json:"url"`
	AuthorizationHeader string            `json:"authorization_header"`
	Config              map[string]string `json:"config"`
	Metadata            map[string]string `json:"metadata"`
}

func (h forgejoWebhook) path() string {
	if h.URL != "" {
		return sanitizeWebhookURL(h.URL)
	}
	if h.Metadata["url"] != "" {
		return sanitizeWebhookURL(h.Metadata["url"])
	}
	return sanitizeWebhookURL(h.Config["url"])
}

func sanitizeWebhookURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "redacted"
	}
	if u.User != nil {
		u.User = url.User("redacted")
	}
	query := u.Query()
	for key := range query {
		if isSensitiveWebhookQueryKey(key) {
			query.Set(key, "redacted")
		}
	}
	u.RawQuery = query.Encode()
	return u.String()
}

func isSensitiveWebhookQueryKey(key string) bool {
	switch strings.ToLower(key) {
	case "access_token", "auth", "authorization", "key", "password", "secret", "sig", "signature", "token":
		return true
	default:
		return false
	}
}

func (h forgejoWebhook) usesAuthSecret() bool {
	if h.AuthorizationHeader != "" {
		return true
	}
	for _, key := range []string{"authorization_header", "secret"} {
		if h.Metadata[key] != "" {
			return true
		}
		if h.Config[key] != "" {
			return true
		}
	}
	return false
}

func (c *Client) listWebhooks() ([]clients.Webhook, error) {
	if err := c.requireHEAD("ListWebhooks"); err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("limit", fmt.Sprint(forgejoPageSize))

	var hooks []clients.Webhook
	for page := 1; ; page++ {
		var apiHooks []forgejoWebhook
		headers, err := c.getPagedJSON(c.repoAPIPath("hooks"), query, page, &apiHooks)
		if err != nil {
			var httpErr forgejoHTTPError
			if errors.As(err, &httpErr) && (httpErr.status == http.StatusForbidden ||
				httpErr.status == http.StatusUnauthorized || httpErr.status == http.StatusNotFound) {
				return nil, fmt.Errorf("ListWebhooks (Forgejo): %w", clients.ErrUnsupportedFeature)
			}
			return nil, fmt.Errorf("Forgejo ListWebhooks: %w", err)
		}

		for _, apiHook := range apiHooks {
			hooks = append(hooks, clients.Webhook{
				Path:           apiHook.path(),
				ID:             apiHook.ID,
				UsesAuthSecret: apiHook.usesAuthSecret(),
			})
		}

		if !hasNextForgejoPage(headers, len(apiHooks)) {
			break
		}
	}
	return hooks, nil
}
