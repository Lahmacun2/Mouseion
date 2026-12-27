package main

import (
	"net/http"
	"strconv"
)

const rangeLimit = 20

type rankedField struct {
	filter    string
	minAmount int
	rows      int
}

var rankedFields = map[string]rankedField{
	"type":         {filter: " AND is_person = 1", minAmount: 722, rows: 1000},
	"fieldOfWork":  {minAmount: 97, rows: 997},
	"interestedIn": {minAmount: 2, rows: 870},
	"influencedBy": {minAmount: 4, rows: 979},
	"beliefSystem": {minAmount: 1, rows: 904},
}

var eventRankedFields = map[string]rankedField{
	"type":        {filter: " AND is_event = 1", minAmount: 50, rows: 994},
	"follows":     {minAmount: 3, rows: 778},
	"partOf":      {minAmount: 62, rows: 994},
	"participant": {minAmount: 68, rows: 1014},
	"winner":      {minAmount: 33, rows: 1004},
}

var workRankedFields = map[string]rankedField{
	"type":      {filter: " AND is_creative_work = 1", minAmount: 153, rows: 999},
	"creator":   {minAmount: 86, rows: 1002},
	"performer": {minAmount: 83, rows: 1008},
	"publisher": {minAmount: 16, rows: 1021},
	"about":     {minAmount: 26, rows: 986},
	"director":  {minAmount: 26, rows: 975},
	"musicBy":   {minAmount: 33, rows: 1008},
}

var placeRankedFields = map[string]rankedField{
	"type":       {filter: " AND is_place = 1", minAmount: 894, rows: 1001},
	"namedAfter": {minAmount: 33, rows: 996},
	"neighbor":   {minAmount: 19, rows: 1040},
	"ownedBy":    {minAmount: 17, rows: 991},
	"memberOf":   {minAmount: 61, rows: 995},
}

var organizationRankedFields = map[string]rankedField{
	"type":        {filter: " AND is_organization = 1", minAmount: 409, rows: 1001},
	"memberOf":    {minAmount: 61, rows: 995},
	"ownedBy":     {minAmount: 17, rows: 991},
	"award":       {minAmount: 185, rows: 1001},
	"fieldOfWork": {minAmount: 97, rows: 997},
}

func rangeOffset(rows, from int) int {
	return max(0, rows-rows*from/100-rangeLimit)
}

func (s *server) labelRange(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("field")
	ranked, ok := kindOf(r).ranked[name]
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown field"})
		return
	}
	from, err := strconv.Atoi(r.URL.Query().Get("from"))
	if err != nil || from < 0 || from > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from must be a percentage"})
		return
	}

	query := `SELECT label FROM "` + name + `" WHERE amount > ? AND label IS NOT NULL` + ranked.filter +
		` GROUP BY label ORDER BY SUM(amount) DESC, label LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(r.Context(), query, ranked.minAmount, rangeLimit, rangeOffset(ranked.rows, from))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "sqlite query failed", err)
		return
	}
	defer rows.Close()

	labels := make([]string, 0, rangeLimit)
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			writeError(w, http.StatusInternalServerError, "sqlite read failed", err)
			return
		}
		labels = append(labels, label)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "sqlite read failed", err)
		return
	}
	writeJSON(w, http.StatusOK, labels)
}
