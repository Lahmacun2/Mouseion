package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

var wikipediaPunctuation = strings.NewReplacer("%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*", "%2C", ",", "%2F", "/", "%3A", ":", "%3B", ";", "%40", "@")

func wikipediaURLs(input string) []string {
	input = strings.TrimSpace(input)
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	parsed, err := url.Parse(input)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil
	}
	host := strings.Replace(strings.ToLower(parsed.Host), ".m.wikipedia.org", ".wikipedia.org", 1)
	title, found := strings.CutPrefix(parsed.Path, "/wiki/")
	if !strings.HasSuffix(host, ".wikipedia.org") || !found || title == "" {
		return nil
	}
	title = strings.ReplaceAll(title, " ", "_")
	base := "https://" + host
	urls := []string{
		base + strings.ReplaceAll(parsed.EscapedPath(), "%20", "_"),
		base + "/wiki/" + title,
		base + "/wiki/" + wikipediaPunctuation.Replace(url.QueryEscape(title)),
	}
	slices.Sort(urls)
	return slices.Compact(urls)
}

func (s *server) wikipediaRedirect(w http.ResponseWriter, r *http.Request) {
	urls := wikipediaURLs(r.URL.Query().Get("wikipedia"))
	if urls == nil {
		http.Error(w, "not a Wikipedia article link", http.StatusBadRequest)
		return
	}
	var values strings.Builder
	for _, u := range urls {
		values.WriteString(" " + literal(u) + "^^<http://www.w3.org/2001/XMLSchema#anyURI>")
	}
	query := prefixHeader() + "SELECT ?s WHERE { VALUES ?u {" + values.String() + " } ?s schema:url ?u } ORDER BY ?s LIMIT 1"

	resp, ok := s.queryQLever(w, r, query)
	if !ok {
		return
	}
	defer resp.Body.Close()

	var result struct {
		Results struct {
			Bindings []struct {
				S struct {
					Value string `json:"value"`
				} `json:"s"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("invalid qlever response: %v", err)
		http.Error(w, "invalid qlever response", http.StatusBadGateway)
		return
	}
	if len(result.Results.Bindings) == 0 {
		http.Error(w, "no entity found for this Wikipedia article", http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/entity?"+url.Values{"iri": {result.Results.Bindings[0].S.Value}}.Encode(), http.StatusFound)
}
