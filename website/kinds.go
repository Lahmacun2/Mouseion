package main

import (
	"net/http"
	"strings"
)

type pageKind struct {
	name     string
	variable string
	root     string
	rootName string
	flag     string
	fields   []field
	ranked   map[string]bool
}

var personKind = pageKind{
	name:     "person",
	variable: "?person",
	root:     "schema:Person",
	rootName: "Person",
	flag:     "is_person",
	fields:   personFields,
	ranked:   rankedFields,
}

var eventKind = pageKind{
	name:     "events",
	variable: "?event",
	root:     "schema:Event",
	rootName: "Event",
	flag:     "is_event",
	fields:   eventForm.fields(),
	ranked:   eventRankedFields,
}

var workKind = pageKind{
	name:     "works",
	variable: "?work",
	root:     "schema:CreativeWork",
	rootName: "Creative work",
	flag:     "is_creative_work",
	fields:   workForm.fields(),
	ranked:   workRankedFields,
}

var placeKind = pageKind{
	name:     "places",
	variable: "?place",
	root:     "schema:Place",
	rootName: "Place",
	flag:     "is_place",
	fields:   placeForm.fields(),
	ranked:   placeRankedFields,
}

var organizationKind = pageKind{
	name:     "organizations",
	variable: "?organization",
	root:     "schema:Organization",
	rootName: "Organization",
	flag:     "is_organization",
	fields:   organizationForm.fields(),
	ranked:   organizationRankedFields,
}

func kindOf(r *http.Request) pageKind {
	switch r.URL.Query().Get("kind") {
	case eventKind.name:
		return eventKind
	case workKind.name:
		return workKind
	case placeKind.name:
		return placeKind
	case organizationKind.name:
		return organizationKind
	}
	return personKind
}

func (k pageKind) typeFilter(name string) string {
	if name == "type" {
		return " AND " + k.flag + " = 1"
	}
	return ""
}

func (k pageKind) amount(name string) string {
	if name == "type" {
		return "amount"
	}
	return "amount_" + strings.TrimPrefix(k.flag, "is_")
}

func (k pageKind) valueFilter(name string) string {
	if name == "type" {
		return k.typeFilter(name)
	}
	return " AND " + k.amount(name) + " > 0"
}
