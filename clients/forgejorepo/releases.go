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

type forgejoRelease struct {
	TagName         string                `json:"tag_name"`
	HTMLURL         string                `json:"html_url"`
	URL             string                `json:"url"`
	TargetCommitish string                `json:"target_commitish"`
	Assets          []forgejoReleaseAsset `json:"assets"`
}

type forgejoReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	URL                string `json:"url"`
}

func (c *Client) listReleases() ([]clients.Release, error) {
	if err := c.requireHEAD("ListReleases"); err != nil {
		return nil, err
	}

	c.releasesOnce.Do(func() {
		query := url.Values{}
		query.Set("limit", fmt.Sprint(forgejoPageSize))

		defaultBranch := ""
		for page := 1; ; page++ {
			var apiReleases []forgejoRelease
			headers, err := c.getPagedJSON(c.repoAPIPath("releases"), query, page, &apiReleases)
			if err != nil {
				var httpErr forgejoHTTPError
				if errors.As(err, &httpErr) && httpErr.status == http.StatusNotFound {
					return
				}
				c.releasesErr = fmt.Errorf("Forgejo ListReleases: %w", err)
				return
			}

			for _, apiRelease := range apiReleases {
				releaseURL := apiRelease.HTMLURL
				if releaseURL == "" {
					releaseURL = apiRelease.URL
				}
				targetCommitish := apiRelease.TargetCommitish
				if targetCommitish == "" {
					if defaultBranch == "" {
						defaultBranch = c.releaseDefaultBranch()
					}
					targetCommitish = defaultBranch
				}
				release := clients.Release{
					TagName:         apiRelease.TagName,
					URL:             releaseURL,
					TargetCommitish: targetCommitish,
				}
				for _, apiAsset := range apiRelease.Assets {
					assetURL := apiAsset.BrowserDownloadURL
					if assetURL == "" {
						assetURL = apiAsset.URL
					}
					release.Assets = append(release.Assets, clients.ReleaseAsset{
						Name: apiAsset.Name,
						URL:  assetURL,
					})
				}
				c.releases = append(c.releases, release)
			}

			if !hasNextForgejoPage(headers, len(apiReleases)) {
				break
			}
		}
	})
	if c.releasesErr != nil {
		return nil, c.releasesErr
	}
	return c.releases, nil
}

func (c *Client) releaseDefaultBranch() string {
	if info, err := c.getRepoInfo(); err == nil && info.DefaultBranch != "" {
		return info.DefaultBranch
	}
	branch, err := c.getDefaultBranchName()
	if err != nil {
		return ""
	}
	return branch
}
