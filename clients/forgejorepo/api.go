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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func (c *Client) hasAPI() bool {
	return c.repourl != nil && c.repourl.scheme != "file" && !strings.HasPrefix(c.repourl.host, "file://")
}

func (c *Client) getJSON(apiPath string, query url.Values, target interface{}) error {
	_, err := c.getJSONWithHeaders(apiPath, query, target)
	return err
}

func (c *Client) getPagedJSON(apiPath string, query url.Values, page int, target interface{}) (http.Header, error) {
	pagedQuery := cloneQuery(query)
	if pagedQuery.Get("limit") == "" {
		pagedQuery.Set("limit", fmt.Sprint(forgejoPageSize))
	}
	pagedQuery.Set("page", fmt.Sprint(page))
	return c.getJSONWithHeaders(apiPath, pagedQuery, target)
}

func (c *Client) getJSONWithHeaders(apiPath string, query url.Values, target interface{}) (http.Header, error) {
	if c.repourl == nil {
		return nil, errInputRepoType
	}

	requestURL, err := c.apiURL(apiPath, query)
	if err != nil {
		return nil, err
	}

	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("http.NewRequestWithContext: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if token := c.authToken(); token != "" {
		req.Header.Set("Authorization", "token "+token)
	}

	httpClient := c.apiHTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http.Do: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, forgejoHTTPError{url: requestURL, status: resp.StatusCode, body: strings.TrimSpace(string(body))}
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return nil, fmt.Errorf("json.Decode: %w", err)
	}
	return resp.Header, nil
}

func cloneQuery(query url.Values) url.Values {
	clone := url.Values{}
	for key, values := range query {
		clone[key] = append([]string(nil), values...)
	}
	return clone
}

func hasNextForgejoPage(headers http.Header, count int) bool {
	if hasForgejoNextPage(headers.Get("Link")) {
		return true
	}
	return count >= forgejoPageSize
}

func hasForgejoNextPage(linkHeader string) bool {
	for _, link := range strings.Split(linkHeader, ",") {
		if strings.Contains(link, `rel="next"`) {
			return true
		}
	}
	return false
}

func (c *Client) apiURL(apiPath string, query url.Values) (string, error) {
	scheme := c.repourl.scheme
	if scheme == "" {
		scheme = "https"
	}
	base, err := url.Parse(scheme + "://" + c.repourl.host)
	if err != nil {
		return "", fmt.Errorf("url.Parse: %w", err)
	}
	base.Path = strings.TrimRight(base.Path, "/") + apiPath
	base.RawQuery = query.Encode()
	return base.String(), nil
}

func (c *Client) repoAPIPath(suffix string) string {
	apiPath := "/api/v1/repos/" + url.PathEscape(c.repourl.owner) + "/" + url.PathEscape(c.repourl.repo)
	if suffix != "" {
		apiPath += "/" + strings.TrimLeft(suffix, "/")
	}
	return apiPath
}

func (c *Client) orgAPIPath(suffix string) string {
	apiPath := "/api/v1/orgs/" + url.PathEscape(c.repourl.owner)
	if suffix != "" {
		apiPath += "/" + strings.TrimLeft(suffix, "/")
	}
	return apiPath
}

func (c *Client) authToken() string {
	if token := os.Getenv("FORGEJO_AUTH_TOKEN"); token != "" {
		return token
	}
	if c.repourl != nil && strings.EqualFold(c.repourl.host, defaultCodebergHost) {
		return os.Getenv("CODEBERG_AUTH_TOKEN")
	}
	return ""
}
