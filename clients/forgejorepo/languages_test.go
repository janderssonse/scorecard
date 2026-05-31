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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ossf/scorecard/v5/clients"
)

func TestClientListProgrammingLanguages(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/repos/owner/repo/languages":
			fmt.Fprint(w, `{"Go":100,"Python":50}`)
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

	languages, err := client.ListProgrammingLanguages()
	if err != nil {
		t.Fatalf("ListProgrammingLanguages() failed: %v", err)
	}
	got := map[clients.LanguageName]int{}
	for _, language := range languages {
		got[language.Name] = language.NumLines
	}
	if got["Go"] != 100 || got["Python"] != 50 {
		t.Fatalf("ListProgrammingLanguages() = %v, want Go/Python counts", languages)
	}
}

func TestClientListProgrammingLanguagesUnavailableFallsBack(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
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

	languages, err := client.ListProgrammingLanguages()
	if err != nil {
		t.Fatalf("ListProgrammingLanguages() failed: %v", err)
	}
	if len(languages) != 1 || languages[0].Name != clients.All {
		t.Fatalf("ListProgrammingLanguages() = %v, want fallback all-language entry", languages)
	}
}

func TestClientListProgrammingLanguagesServerErrorFails(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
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

	if _, err := client.ListProgrammingLanguages(); err == nil {
		t.Fatalf("ListProgrammingLanguages() error = nil, want server error")
	}
}
