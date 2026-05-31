// Copyright 2025 OpenSSF Scorecard Authors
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

package org

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/google/go-github/v82/github"

	"github.com/ossf/scorecard/v5/clients/githubrepo/roundtripper"
	"github.com/ossf/scorecard/v5/log"
)

// ErrNilResponse indicates the GitHub API returned a nil response object.
var ErrNilResponse = errors.New("nil response from GitHub API")

const (
	defaultCodebergHost = "codeberg.org"
	forgejoPageSize     = 50
)

type forgejoOrgInput struct {
	scheme string
	host   string
	owner  string
}

type forgejoListedRepo struct {
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	HTMLURL  string `json:"html_url"`
	Archived bool   `json:"archived"`
}

type forgejoOrgHTTPError struct {
	url    string
	body   string
	status int
}

func (e forgejoOrgHTTPError) Error() string {
	return fmt.Sprintf("GET %s: status %d: %s", e.url, e.status, e.body)
}

// ListOrgRepos lists all non-archived repositories for a supported organization.
// The caller should provide an http.RoundTripper (rt). If rt is nil, the
// default transport will be created via roundtripper.NewTransport.
func ListOrgRepos(ctx context.Context, orgName string, rt http.RoundTripper) ([]string, error) {
	if forgejoInput, ok := parseForgejoOrgName(orgName); ok {
		return listForgejoRepos(ctx, forgejoInput, rt)
	}

	// Parse org name if needed.
	if len(orgName) > 0 {
		if parsed := parseOrgName(orgName); parsed != "" {
			orgName = parsed
		}
	}

	// Use the centralized transport so we respect token rotation, GitHub App
	// auth, rate limiting and instrumentation already implemented in
	// clients/githubrepo/roundtripper.
	logger := log.NewLogger(log.DefaultLevel)
	if rt == nil {
		rt = roundtripper.NewTransport(ctx, logger)
	}
	httpClient := &http.Client{Transport: rt}
	client := github.NewClient(httpClient)

	opt := &github.RepositoryListByOrgOptions{
		Type: "all",
	}

	var urls []string
	for {
		repos, resp, err := client.Repositories.ListByOrg(ctx, orgName, opt)
		if err != nil {
			return nil, fmt.Errorf("failed to list repos: %w", err)
		}

		for _, r := range repos {
			if r.GetArchived() {
				continue
			}
			urls = append(urls, r.GetHTMLURL())
		}

		if resp == nil {
			return nil, ErrNilResponse
		}
		if resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}

	return urls, nil
}

func listForgejoRepos(ctx context.Context, input forgejoOrgInput, rt http.RoundTripper) ([]string, error) {
	urls, err := listForgejoReposFrom(ctx, input, "orgs", rt)
	if err == nil {
		return urls, nil
	}

	var httpErr forgejoOrgHTTPError
	if !errors.As(err, &httpErr) || httpErr.status != http.StatusNotFound {
		return nil, fmt.Errorf("failed to list Forgejo organization repos: %w", err)
	}

	urls, userErr := listForgejoReposFrom(ctx, input, "users", rt)
	if userErr != nil {
		return nil, fmt.Errorf("failed to list Forgejo organization or user repos: %w", userErr)
	}
	return urls, nil
}

func listForgejoReposFrom(ctx context.Context, input forgejoOrgInput, namespace string, rt http.RoundTripper) ([]string, error) {
	var urls []string
	for page := 1; ; page++ {
		query := url.Values{}
		query.Set("limit", fmt.Sprint(forgejoPageSize))
		query.Set("page", fmt.Sprint(page))

		var repos []forgejoListedRepo
		apiPath := "/api/v1/" + namespace + "/" + url.PathEscape(input.owner) + "/repos"
		headers, err := getForgejoJSON(ctx, input, apiPath, query, rt, &repos)
		if err != nil {
			return nil, err
		}

		for _, repo := range repos {
			if repo.Archived {
				continue
			}
			if repoURL := repo.forgejoURL(input); repoURL != "" {
				urls = append(urls, repoURL)
			}
		}
		if !hasForgejoNextPage(headers.Get("Link")) && len(repos) < forgejoPageSize {
			break
		}
	}
	return urls, nil
}

func getForgejoJSON(ctx context.Context, input forgejoOrgInput, apiPath string, query url.Values, rt http.RoundTripper, target interface{}) (http.Header, error) {
	requestURL, err := forgejoAPIURL(input, apiPath, query)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("http.NewRequestWithContext: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if token := forgejoAuthToken(input.host); token != "" {
		req.Header.Set("Authorization", "token "+token)
	}

	httpClient := http.DefaultClient
	if rt != nil {
		httpClient = &http.Client{Transport: rt}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http.Do: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, forgejoOrgHTTPError{url: requestURL, status: resp.StatusCode, body: strings.TrimSpace(string(body))}
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return nil, fmt.Errorf("json.Decode: %w", err)
	}
	return resp.Header, nil
}

func hasForgejoNextPage(linkHeader string) bool {
	for _, link := range strings.Split(linkHeader, ",") {
		if strings.Contains(link, `rel="next"`) {
			return true
		}
	}
	return false
}

func forgejoAPIURL(input forgejoOrgInput, apiPath string, query url.Values) (string, error) {
	scheme := input.scheme
	if scheme == "" {
		scheme = "https"
	}
	base, err := url.Parse(scheme + "://" + input.host)
	if err != nil {
		return "", fmt.Errorf("url.Parse: %w", err)
	}
	base.Path = strings.TrimRight(base.Path, "/") + apiPath
	base.RawQuery = query.Encode()
	return base.String(), nil
}

func (r forgejoListedRepo) forgejoURL(input forgejoOrgInput) string {
	if r.HTMLURL != "" {
		return r.HTMLURL
	}
	name := r.Name
	if name == "" && strings.Contains(r.FullName, "/") {
		_, name, _ = strings.Cut(r.FullName, "/")
	}
	if name == "" {
		return ""
	}
	scheme := input.scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/%s/%s", scheme, input.host, input.owner, name)
}

func parseForgejoOrgName(input string) (forgejoOrgInput, bool) {
	s := strings.TrimSpace(input)
	if s == "" {
		return forgejoOrgInput{}, false
	}

	u, err := url.Parse(withDefaultScheme(s))
	if err != nil || u.Host == "" {
		return forgejoOrgInput{}, false
	}
	fixupConfiguredForgejoHost(u)
	if !isSupportedForgejoHost(u.Host) {
		return forgejoOrgInput{}, false
	}

	path := strings.Trim(u.Path, "/")
	pathParts := strings.Split(path, "/")
	if len(pathParts) != 1 || pathParts[0] == "" {
		return forgejoOrgInput{}, false
	}
	return forgejoOrgInput{scheme: u.Scheme, host: u.Host, owner: pathParts[0]}, true
}

func withDefaultScheme(uri string) string {
	if strings.Contains(uri, "://") {
		return uri
	}
	return "https://" + uri
}

func fixupConfiguredForgejoHost(u *url.URL) {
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

func isSupportedForgejoHost(host string) bool {
	if strings.EqualFold(host, defaultCodebergHost) {
		return true
	}
	configured := os.Getenv("FORGEJO_HOST")
	return configured != "" && strings.EqualFold(host, normalizedForgejoHost(configured))
}

func normalizedForgejoHost(host string) string {
	u, err := url.Parse(withDefaultScheme(host))
	if err != nil {
		return host
	}
	return u.Host + strings.TrimRight(u.Path, "/")
}

func forgejoAuthToken(host string) string {
	if token := os.Getenv("FORGEJO_AUTH_TOKEN"); token != "" {
		return token
	}
	if strings.EqualFold(host, defaultCodebergHost) {
		return os.Getenv("CODEBERG_AUTH_TOKEN")
	}
	return ""
}

// parseOrgName extracts the GitHub organization from a supported input.
// Supported:
//   - owner > owner
//   - github.com/owner > owner
//   - http://github.com/owner > owner
//   - https://github.com/owner > owner
//
// Returns "" if no org can be parsed.
func parseOrgName(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}

	// Strip optional scheme.
	switch {
	case strings.HasPrefix(s, "https://"):
		s = strings.TrimPrefix(s, "https://")
	case strings.HasPrefix(s, "http://"):
		s = strings.TrimPrefix(s, "http://")
	}

	// If it's exactly the host, there's no org.
	if s == "github.com" {
		return ""
	}

	// Strip host prefix if present.
	if after, ok := strings.CutPrefix(s, "github.com/"); ok {
		s = after
	}

	// Keep only the first path segment (the org).
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}

	// Basic sanity: org shouldn't contain dots (to avoid host-like values).
	if s == "" || strings.Contains(s, ".") {
		return ""
	}

	return s
}
