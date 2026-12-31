package main

import (
	"net/http"
	"strconv"
)

const (
	rangeLimit = 20
	rangeRows  = 1000
)

var rankedFields = map[string]bool{
	"type":         true,
	"fieldOfWork":  true,
	"interestedIn": true,
	"influencedBy": true,
	"beliefSystem": true,
}

var eventRankedFields = map[string]bool{
	"type":        true,
	"follows":     true,
	"partOf":      true,
	"participant": true,
	"winner":      true,
}

var workRankedFields = map[string]bool{
	"type":      true,
	"creator":   true,
	"performer": true,
	"publisher": true,
	"about":     true,
	"director":  true,
	"musicBy":   true,
}

var placeRankedFields = map[string]bool{
	"type":       true,
	"namedAfter": true,
	"neighbor":   true,
	"ownedBy":    true,
	"memberOf":   true,
}

var organizationRankedFields = map[string]bool{
	"type":        true,
	"memberOf":    true,
	"ownedBy":     true,
	"award":       true,
	"fieldOfWork": true,
}

func rangeOffset(rows, from int) int {
	return max(0, rows-rows*from/100-rangeLimit)
}

func (s *server) labelRange(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("field")
	kind := kindOf(r)
	if !kind.ranked[name] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown field"})
		return
	}
	from, err := strconv.Atoi(r.URL.Query().Get("from"))
	if err != nil || from < 0 || from > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from must be a percentage"})
		return
	}

	amount := kind.amount(name)
	query := `SELECT label FROM "` + name + `" WHERE ` + amount + ` > 0 AND label IS NOT NULL` + kind.typeFilter(name) +
		` GROUP BY label ORDER BY SUM(` + amount + `) DESC, label LIMIT ?`
	rows, err := s.db.QueryContext(r.Context(), query, rangeRows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "sqlite query failed", err)
		return
	}
	defer rows.Close()

	labels := make([]string, 0, rangeRows)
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
	offset := rangeOffset(len(labels), from)
	writeJSON(w, http.StatusOK, labels[offset:min(offset+rangeLimit, len(labels))])
}
