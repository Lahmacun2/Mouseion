package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

type personCase struct {
	Name        string            `json:"name"`
	Params      map[string]string `json:"params"`
	Total       int               `json:"total"`
	FirstTen    []string          `json:"first_ten"`
	ManualQuery string            `json:"manual_query"`
}

func loadPersonCases(t *testing.T) []personCase {
	t.Helper()
	data, err := os.ReadFile("testdata/person_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []personCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func countMatches(t *testing.T, s *server, manualQuery string, people []string) int {
	t.Helper()
	values := "WHERE {\n  VALUES ?person { <" + strings.Join(people, "> <") + "> }\n"
	query := strings.Replace(manualQuery, "WHERE {\n", values, 1)

	resp, err := s.client.PostForm(s.qleverURL, url.Values{"query": {query}})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result struct {
		Results struct {
			Bindings []json.RawMessage `json:"bindings"`
		} `json:"results"`
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("manual query: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return len(result.Results.Bindings)
}

func TestPersonCasesCoverEveryField(t *testing.T) {
	cases := loadPersonCases(t)
	if len(cases) != 50 {
		t.Errorf("got %d cases, want 50", len(cases))
	}
	for _, f := range personFields {
		count := 0
		for _, c := range cases {
			for param := range c.Params {
				if param == f.Name || f.Range && (param == f.Name+"_from" || param == f.Name+"_to") {
					count++
					break
				}
			}
		}
		if count < 2 {
			t.Errorf("%s is used %d times, want at least 2", f.Name, count)
		}
	}
}

func TestPersonEndpointMatchesManualQueries(t *testing.T) {
	qleverURL := os.Getenv("QLEVER_URL")
	if qleverURL == "" {
		qleverURL = "http://localhost:9004"
	}
	s := &server{qleverURL: qleverURL, client: &http.Client{Timeout: 30 * time.Second}}

	for _, c := range loadPersonCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			values := url.Values{}
			for name, value := range c.Params {
				values.Set(name, value)
			}
			rec := httptest.NewRecorder()
			s.person(rec, httptest.NewRequest(http.MethodGet, "/api/person?"+values.Encode(), nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
			}

			var got struct {
				Person []string `json:"person"`
				More   bool     `json:"more"`
				Query  string   `json:"query"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			slices.Sort(got.Person)
			firstTen := got.Person[:min(10, len(got.Person))]

			if c.Total > searchLimit {
				if len(got.Person) != searchLimit || !got.More {
					t.Errorf("params: %v\ngot %d people, more %t, want %d and more\napi query:\n%s", c.Params, len(got.Person), got.More, searchLimit, got.Query)
				}
				if matched := countMatches(t, s, c.ManualQuery, got.Person); matched != len(got.Person) {
					t.Errorf("params: %v\nonly %d of %d people match the manual query\napi query:\n%s\nmanual query:\n%s",
						c.Params, matched, len(got.Person), got.Query, c.ManualQuery)
				}
				return
			}

			if got.More || len(got.Person) != c.Total || !slices.Equal(firstTen, c.FirstTen) {
				t.Errorf("params: %v\ngot %d people, first ten: %v\nwant %d people, first ten: %v\napi query:\n%s\nmanual query:\n%s",
					c.Params, len(got.Person), firstTen, c.Total, c.FirstTen, got.Query, c.ManualQuery)
			}
		})
	}
}
