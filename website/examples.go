package main

import (
	"html/template"
	"net/url"
)

type example struct {
	Label string
	Query string
	Link  template.URL
}

func newExample(page, label string, pairs ...string) example {
	values := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		values.Set(pairs[i], pairs[i+1])
	}
	values.Set("sort", "importance")
	query := values.Encode()
	return example{Label: label, Query: query, Link: template.URL(page + "?" + query)}
}

var personExamples = []example{
	newExample("/person", "Female pirates", "type", "Pirate", "gender", "Female (gender)"),
	newExample("/person", "Scholars born before 1200 in Asia", "type", "Scholar", "birthPlace", "Asia", "birthDate_to", "1200"),
	newExample("/person", "Spies born before 1700", "type", "Spy", "birthDate_to", "1700"),
	newExample("/person", "Explorers born before 500", "type", "Explorer", "birthDate_to", "500"),
}

var eventExamples = []example{
	newExample("/events", "Events before 1000 BC", "startDate_to", "-1000"),
	newExample("/events", "Eras before Christ", "type", "Era name", "startDate_to", "-1"),
	newExample("/events", "Massacres before 1600", "type", "Massacre", "startDate_to", "1600"),
}

var workExamples = []example{
	newExample("/works", "Books from before 500", "type", "Book", "startDate_to", "500"),
	newExample("/works", "Works about Cleopatra", "about", "Cleopatra"),
	newExample("/works", "Works about Atlantis", "about", "Atlantis"),
}

var placeExamples = []example{
	newExample("/places", "Places named after Alexander the Great", "namedAfter", "Alexander the Great"),
	newExample("/places", "Ancient lighthouses", "type", "Lighthouse", "startDate_to", "500"),
	newExample("/places", "Ghost towns from before 500", "type", "Ghost town", "startDate_to", "500"),
	newExample("/places", "Religious buildings before Christ", "type", "religious building", "startDate_to", "-1"),
}

var organizationExamples = []example{
	newExample("/organizations", "Secret societies before 1300", "type", "Secret society", "startDate_to", "1300"),
	newExample("/organizations", "Monasteries before 600", "type", "Monastery", "startDate_to", "600"),
}

var homeExamples = []example{
	personExamples[0],
	personExamples[1],
	eventExamples[0],
	placeExamples[2],
	organizationExamples[0],
}
