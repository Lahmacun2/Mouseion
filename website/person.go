package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const searchLimit = 20

func resultLimit(values map[string][]string) (int, error) {
	inputs, ok := values["limit"]
	if !ok {
		return searchLimit, nil
	}
	switch inputs[0] {
	case "5":
		return 5, nil
	case "10":
		return 10, nil
	case "20":
		return 20, nil
	}
	return 0, errors.New("limit must be 5, 10 or 20")
}

const maxPage = 1000000

type field struct {
	Name    string
	Range   bool
	Slider  bool
	Related bool
}

var personFields = buildPersonFields()

var yearValue = regexp.MustCompile(`^-?\d{1,4}$`)

func buildPersonFields() []field {
	names := []string{
		"type", "alumniOf", "birthDate", "birthPlace", "deathDate", "deathPlace", "familyName",
		"gender", "givenName", "knowsLanguage", "memberOf", "nationality", "spouse", "worksFor",
		"academicDegree", "appearsIn", "beliefSystem", "burialPlace", "candidateIn", "deathCause",
		"doctoralAdvisor", "eyeColor", "fieldOfWork", "floruit", "hairColor", "hasFather",
		"hasMother", "influencedBy", "interestedIn", "nativeLanguage", "notableWork", "partner",
		"playsIn", "representedBy", "studentOf", "instrument", "sportNumber",
	}
	fields := make([]field, 0, len(names))
	for _, name := range names {
		fields = append(fields, field{Name: name, Range: isRangeField(name)})
	}
	return fields
}

func isRangeField(name string) bool {
	return name == "birthDate" || name == "deathDate" || name == "floruit" || name == "startDate" || name == "endDate"
}

func isPlaceField(name string) bool {
	return name == "birthPlace" || name == "deathPlace" || name == "burialPlace" || name == "location" || name == "locationCreated"
}

func isTextField(name string) bool {
	return name == "familyName" || name == "givenName" || name == "sportNumber"
}

func literal(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(value) + `"`
}

func yearRange(values map[string][]string, subject string, f field, v string) (string, int, error) {
	var conditions []string
	var years []int
	known := 0
	for _, bound := range []struct{ suffix, operator string }{{"_from", ">="}, {"_to", "<="}} {
		inputs, ok := values[f.Name+bound.suffix]
		if !ok {
			continue
		}
		known++
		input := strings.TrimSpace(inputs[0])
		if input == "" {
			continue
		}
		if !yearValue.MatchString(input) {
			return "", 0, errors.New(f.Name + " years must be whole numbers such as 1987 or -500")
		}
		year, err := strconv.Atoi(input)
		if err != nil {
			return "", 0, err
		}
		years = append(years, year)
		conditions = append(conditions, "YEAR("+v+") "+bound.operator+" "+strconv.Itoa(year))
	}
	if len(conditions) == 0 {
		return "", known, nil
	}
	if len(years) == 2 && years[0] > years[1] {
		return "", 0, errors.New(f.Name + " start year is after end year")
	}
	return "  " + subject + " " + prefixed(f.Name) + " " + v + " .\n  FILTER(" + strings.Join(conditions, " && ") + ")\n", known, nil
}

func buildSearchQuery(kind pageKind, values map[string][]string) (query string, err error) {
	subject := kind.variable
	var where strings.Builder
	known := 0
	typed := false
	placed := false
	order := ""
	page := 1
	for name, inputs := range values {
		if len(inputs) > 1 {
			return "", errors.New(name + " can only be given once")
		}
	}
	if inputs, ok := values["page"]; ok {
		known++
		n, err := strconv.Atoi(inputs[0])
		if err != nil || n < 1 || n > maxPage {
			return "", errors.New("page must be a number from 1 to " + strconv.Itoa(maxPage))
		}
		page = n
	}
	if inputs, ok := values["sort"]; ok {
		known++
		order = inputs[0]
		if order != "" && order != "alphabetical" && order != "importance" {
			return "", errors.New("sort must be alphabetical or importance")
		}
	}
	limit, err := resultLimit(values)
	if err != nil {
		return "", err
	}
	if _, ok := values["limit"]; ok {
		known++
	}
	for i, f := range kind.fields {
		if f.Range {
			clause, count, err := yearRange(values, subject, f, "?v"+strconv.Itoa(i))
			if err != nil {
				return "", err
			}
			known += count
			where.WriteString(clause)
			continue
		}
		inputs, ok := values[f.Name]
		if !ok {
			continue
		}
		known++
		value := strings.TrimSpace(inputs[0])
		if value == "" {
			continue
		}
		if isTextField(f.Name) {
			where.WriteString("  " + subject + " " + prefixed(f.Name) + " " + literal(value) + " .\n")
			continue
		}
		v := "?v" + strconv.Itoa(i)
		if f.Name == "type" {
			where.WriteString("  " + v + " rdfs:label " + literal(value) + "@en .\n  " + v + " rdfs:subClassOf* " + kind.root + " .\n  ?t rdfs:subClassOf* " + v + " .\n  " + subject + " rdf:type ?t .\n")
			typed = true
			continue
		}
		path := prefixed(f.Name)
		if isPlaceField(f.Name) {
			path += "/yago:is_inside"
			placed = true
		}
		where.WriteString("  " + v + " rdfs:label " + literal(value) + "@en .\n  " + subject + " " + path + " " + v + " .\n")
	}
	if known != len(values) {
		return "", errors.New("unknown parameter")
	}
	if where.Len() == 0 {
		return "", errors.New("fill in at least one field")
	}
	switch {
	case typed:
	case placed:
		where.WriteString("  FILTER EXISTS { " + subject + " rdf:type ?t . ?t rdfs:subClassOf* " + kind.root + " . }\n")
	default:
		where.WriteString("  " + subject + " rdf:type ?t .\n  ?t rdfs:subClassOf* " + kind.root + " .\n")
	}
	selected, sorting := subject, " ORDER BY "+subject
	if order == "importance" {
		where.WriteString("  " + subject + " yago:connectionCount ?connections .\n")
		selected, sorting = subject+" ?connections", " ORDER BY DESC(?connections) "+subject
	}
	inner := "SELECT DISTINCT " + selected + " WHERE {\n" + where.String() + "}" + sorting +
		" LIMIT " + strconv.Itoa(limit+1) + " OFFSET " + strconv.Itoa((page-1)*limit)
	query = prefixHeader() + "SELECT " + subject + " ?comment WHERE {\n  { " + inner + " }\n" +
		"  OPTIONAL { " + subject + " rdfs:comment ?comment . FILTER(LANG(?comment) = \"en\") }\n}" + sorting
	return query, nil
}

func (s *server) person(w http.ResponseWriter, r *http.Request) {
	s.search(w, r, personKind)
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	s.search(w, r, eventKind)
}

func (s *server) works(w http.ResponseWriter, r *http.Request) {
	s.search(w, r, workKind)
}

func (s *server) places(w http.ResponseWriter, r *http.Request) {
	s.search(w, r, placeKind)
}

func (s *server) organizations(w http.ResponseWriter, r *http.Request) {
	s.search(w, r, organizationKind)
}

func (s *server) search(w http.ResponseWriter, r *http.Request, kind pageKind) {
	query, err := buildSearchQuery(kind, r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	limit, err := resultLimit(r.URL.Query())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	resp, ok := s.queryQLever(w, r, query)
	if !ok {
		return
	}
	defer resp.Body.Close()

	var result struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		writeError(w, http.StatusBadGateway, "invalid qlever response", err)
		return
	}

	iris := make([]string, 0, searchLimit+1)
	comments := make(map[string]string, searchLimit+1)
	seen := make(map[string]bool, searchLimit+1)
	for _, b := range result.Results.Bindings {
		iri := b[kind.variable[1:]].Value
		if !seen[iri] {
			seen[iri] = true
			iris = append(iris, iri)
		}
		if comment, ok := b["comment"]; ok {
			comments[iri] = comment.Value
		}
	}
	more := len(iris) > limit
	if more {
		delete(comments, iris[limit])
		iris = iris[:limit]
	}
	s.logs.search(kind, r.URL.Query())
	writeJSON(w, http.StatusOK, map[string]any{kind.name: iris, "comments": comments, "more": more, "query": query})
}
