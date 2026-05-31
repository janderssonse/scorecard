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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ossf/scorecard/v5/clients"
)

func TestClientListWebhooks(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/hooks":
			if r.URL.Query().Get("limit") != fmt.Sprint(forgejoPageSize) {
				t.Fatalf("limit query = %q, want %d", r.URL.Query().Get("limit"), forgejoPageSize)
			}
			fmt.Fprint(w, `[{"id":1,"url":"https://user:pass@example.com/hook?token=secret&stable=1","authorization_header":"token secret"},{"id":2,"config":{"url":"https://example.com/plain"}},{"id":3,"metadata":{"url":"https://example.com/metadata?signature=secret","secret":"hook secret"}}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := &Client{
		ctx:           t.Context(),
		apiHTTPClient: server.Client(),
		repourl: &Repo{
			scheme: "http",
			host:   strings.TrimPrefix(server.URL, "http://"),
			owner:  "owner",
			repo:   "repo",
		},
	}

	hooks, err := client.ListWebhooks()
	if err != nil {
		t.Fatalf("ListWebhooks() failed: %v", err)
	}
	if len(hooks) != 3 {
		t.Fatalf("ListWebhooks() length = %d, want 3", len(hooks))
	}
	if hooks[0].ID != 1 || hooks[0].Path != "https://redacted@example.com/hook?stable=1&token=redacted" || !hooks[0].UsesAuthSecret {
		t.Fatalf("ListWebhooks()[0] = %+v, want secret hook", hooks[0])
	}
	if hooks[1].ID != 2 || hooks[1].Path != "https://example.com/plain" || hooks[1].UsesAuthSecret {
		t.Fatalf("ListWebhooks()[1] = %+v, want hook without secret", hooks[1])
	}
	if hooks[2].ID != 3 || hooks[2].Path != "https://example.com/metadata?signature=redacted" || !hooks[2].UsesAuthSecret {
		t.Fatalf("ListWebhooks()[2] = %+v, want metadata secret hook", hooks[2])
	}
}

func TestSanitizeWebhookURLInvalidRedacts(t *testing.T) {
	t.Parallel()

	if got := sanitizeWebhookURL("https://example.com/%zz?token=secret"); got != "redacted" {
		t.Fatalf("sanitizeWebhookURL() = %q, want redacted", got)
	}
}

func TestClientListWebhooksUnauthorizedIsUnsupported(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	client := &Client{
		ctx:           t.Context(),
		apiHTTPClient: server.Client(),
		repourl: &Repo{
			scheme: "http",
			host:   strings.TrimPrefix(server.URL, "http://"),
			owner:  "owner",
			repo:   "repo",
		},
	}

	if _, err := client.ListWebhooks(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Fatalf("ListWebhooks() error = %v, want ErrUnsupportedFeature", err)
	}
}
