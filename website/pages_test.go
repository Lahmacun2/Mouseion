package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	testMux     *http.ServeMux
	testMuxOnce sync.Once
)

func testRoutes(t *testing.T) *http.ServeMux {
	t.Helper()
	testMuxOnce.Do(func() {
		db, err := sql.Open("sqlite3", "file:../dbs/assistant.db?mode=ro")
		if err != nil {
			return
		}
		qleverURL := os.Getenv("QLEVER_URL")
		if qleverURL == "" {
			qleverURL = "http://localhost:9004"
		}
		s := &server{db: db, qleverURL: qleverURL, client: &http.Client{Timeout: 2 * time.Minute}}
		testMux = s.routes()
	})
	if testMux == nil {
		t.Fatal("cannot open ../dbs/assistant.db")
	}
	return testMux
}

func get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	testRoutes(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func getPage(t *testing.T, target, title string, contains ...string) string {
	t.Helper()
	rec := get(t, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", target, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	body := rec.Body.String()
	contains = append(contains,
		"<title>"+title+"</title>",
		`<a href="/">Root</a>`,
		`<a href="/legalnotice">Legal Notice</a>`,
		`<a href="/privacypolicy">Privacy Policy</a>`,
		`id="backdrop"`,
	)
	for _, want := range contains {
		if !strings.Contains(body, want) {
			t.Errorf("%s: missing %q", target, want)
		}
	}
	return body
}

func getJSON[T any](t *testing.T, target string) T {
	t.Helper()
	rec := get(t, target)
	var result T
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", target, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("%s: %v", target, err)
	}
	return result
}

func TestHomePage(t *testing.T) {
	getPage(t, "/", "Mouseion",
		`href="/person"`, `href="/events"`, `href="/works"`, `href="/places"`, `href="/organizations"`,
		"https://creativecommons.org/licenses/by/4.0/")
}

func TestLegalNoticePage(t *testing.T) {
	getPage(t, "/legalnotice", "Legal Notice")
}

func TestPrivacyPolicyPage(t *testing.T) {
	getPage(t, "/privacypolicy", "Privacy Policy", "People in the data")
}

func TestUnknownPage(t *testing.T) {
	if rec := get(t, "/nothing"); rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

var searchPages = []struct {
	path, title, filter string
	form                searchForm
}{
	{"/person", "Person", "birthPlace=Germany", personForm},
	{"/events", "Event", "location=Germany", eventForm},
	{"/works", "Creative Work", "creator=Pablo+Picasso", workForm},
	{"/places", "Place", "location=Germany", placeForm},
	{"/organizations", "Organization", "location=Germany", organizationForm},
}

func TestSearchPages(t *testing.T) {
	for _, p := range searchPages {
		t.Run(p.title, func(t *testing.T) {
			body := getPage(t, p.path, p.title,
				`data-kind="`+p.form.Kind+`"`,
				`href="/`+p.form.Hierarchy+`-hierarchy"`,
				`href="/`+p.form.Hierarchy+`-hierarchy-full"`,
				"/static/jquery-3.7.1.min.js?v="+staticVersion)
			for _, f := range p.form.fields() {
				name := f.Name
				if f.Range {
					name += "_from"
				}
				if !strings.Contains(body, `name="`+name+`"`) {
					t.Errorf("missing input %q", name)
				}
			}
		})
	}
}

func TestSearchAPI(t *testing.T) {
	type response struct {
		Person, Events, Works, Places, Organizations []string
		Comments                                     map[string]string
		More                                         bool
	}
	results := func(r response) []string {
		return slices.Concat(r.Person, r.Events, r.Works, r.Places, r.Organizations)
	}
	for _, p := range searchPages {
		t.Run(p.title, func(t *testing.T) {
			api := "/api/" + p.form.Kind + "?"
			byType := api + "type=" + url.QueryEscape(p.form.DefaultType) + "&sort=importance"
			first := getJSON[response](t, byType)
			if len(results(first)) != searchLimit || !first.More {
				t.Fatalf("got %d results, more %t", len(results(first)), first.More)
			}
			if len(first.Comments) == 0 {
				t.Error("no comments")
			}
			for iri := range first.Comments {
				if !slices.Contains(results(first), iri) {
					t.Errorf("comment for %s which is not listed", iri)
				}
			}
			second := getJSON[response](t, byType+"&page=2")
			for _, iri := range results(second) {
				if slices.Contains(results(first), iri) {
					t.Errorf("%s is on page 1 and 2", iri)
				}
			}
			if len(results(getJSON[response](t, api+p.filter))) == 0 {
				t.Errorf("no results for %s", p.filter)
			}
			for _, bad := range []string{"", "nothing=1", "type=a&type=b", "type=a&page=0", "type=a&sort=random"} {
				if rec := get(t, api+bad); rec.Code != http.StatusBadRequest {
					t.Errorf("%q: status %d, want 400", bad, rec.Code)
				}
			}
		})
	}
}

func TestHelperAPIs(t *testing.T) {
	for _, p := range searchPages {
		t.Run(p.title, func(t *testing.T) {
			kind := "kind=" + p.form.Kind + "&field=type"
			if got := getJSON[[]string](t, "/api/range?"+kind+"&from=100"); len(got) != rangeLimit {
				t.Errorf("range: got %d values", len(got))
			}
			prefix := url.QueryEscape(p.form.DefaultType[:3])
			if got := getJSON[[]string](t, "/api/suggest?"+kind+"&q="+prefix); len(got) == 0 {
				t.Error("suggest: no values")
			}
			if got := getJSON[map[string]string](t, "/api/random?"+kind); got["value"] == "" {
				t.Error("random: no value")
			}
			got := getJSON[related](t, "/api/related?"+kind+"&value="+url.QueryEscape(p.form.DefaultType))
			if len(got.Parents) != 0 || len(got.Children) == 0 || len(got.Children) > narrowerLimit {
				t.Errorf("related: parents %v, children %v", got.Parents, got.Children)
			}
		})
	}
}

func TestHierarchyPages(t *testing.T) {
	for _, h := range []struct{ path, title string }{
		{"/person-hierarchy", "Person Hierarchy"},
		{"/event-hierarchy", "Event Hierarchy"},
		{"/creative-work-hierarchy", "Creative Work Hierarchy"},
		{"/place-hierarchy", "Place Hierarchy"},
		{"/organization-hierarchy", "Organization Hierarchy"},
	} {
		t.Run(h.title, func(t *testing.T) {
			getPage(t, h.path, h.title, "<summary>")
			getPage(t, h.path+"-full", h.title+" Full", "<summary>")
		})
	}
}

func TestEntityPage(t *testing.T) {
	iri := prefixes["yago"] + "Albert_Einstein"
	body := getPage(t, "/entity?iri="+url.QueryEscape(iri), "Albert Einstein", "As subject", "As object")
	for _, hidden := range []string{"connectionCount", "siteLinks"} {
		if strings.Contains(body, hidden) {
			t.Errorf("%s should not be shown", hidden)
		}
	}
	for _, bad := range []string{"", "nothing", url.QueryEscape("http://a> ?s ?p ?o")} {
		if rec := get(t, "/entity?iri="+bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", bad, rec.Code)
		}
	}
}

func TestStaticFiles(t *testing.T) {
	rec := get(t, "/static/app.css?v="+staticVersion)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("versioned: status %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if got := get(t, "/static/app.css").Header().Get("Cache-Control"); got != "" {
		t.Errorf("unversioned: Cache-Control %q", got)
	}
	for _, name := range []string{"home", "person", "event", "work", "place", "organization", "about", "single_event"} {
		if rec := get(t, "/static/backdrop/"+name+".txt"); rec.Code != http.StatusOK {
			t.Errorf("backdrop %s: status %d", name, rec.Code)
		}
	}
}
