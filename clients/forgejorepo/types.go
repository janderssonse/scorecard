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
	"fmt"
	"time"

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoHTTPError struct {
	url    string
	body   string
	status int
}

func (e forgejoHTTPError) Error() string {
	return fmt.Sprintf("GET %s: status %d: %s", e.url, e.status, e.body)
}

type forgejoRepoInfo struct {
	DefaultBranch string    `json:"default_branch"`
	Archived      bool      `json:"archived"`
	CreatedAt     time.Time `json:"created_at"`
}

type forgejoUser struct {
	ID       int64  `json:"id"`
	Login    string `json:"login"`
	Username string `json:"username"`
}

func (u forgejoUser) login() string {
	if u.Login != "" {
		return u.Login
	}
	return u.Username
}

func (u forgejoUser) toClientUser() clients.User {
	return clients.User{
		ID:    u.ID,
		Login: u.login(),
	}
}
