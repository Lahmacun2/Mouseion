package main

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
	"time"
)

func TestLogging(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	db, err := sql.Open("sqlite3", "file:"+source)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range logFields {
		if _, err := db.Exec(`CREATE TABLE "` + field + `" (label TEXT)`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO "type" VALUES ('Writer')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	l, err := openLogger(filepath.Join(dir, "log.db"), source)
	if err != nil {
		t.Fatal(err)
	}

	count := func(query string) (n int) {
		t.Helper()
		if err := l.db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	wait := func(query string, want int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for count(query) != want {
			if time.Now().After(deadline) {
				t.Fatalf("%s: got %d, want %d", query, count(query), want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	l.search(personKind, url.Values{"type": {"Writer"}, "page": {"1"}})
	l.search(personKind, url.Values{"type": {"Writer"}})
	l.search(personKind, url.Values{"type": {"no such type"}})
	l.search(personKind, url.Values{"type": {"Writer"}, "page": {"2"}})
	wait("SELECT COUNT(*) FROM person", 3)

	if err := l.rollover(time.Now().AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	if n := count("SELECT COUNT(*) FROM person"); n != 0 {
		t.Errorf("person has %d rows after rollover", n)
	}
	if n := count("SELECT count FROM popular_values WHERE value = 'Writer'"); n != 2 {
		t.Errorf("Writer counted %d times, want 2", n)
	}
	if n := count("SELECT count FROM popular_values WHERE value = 'other'"); n != 1 {
		t.Errorf("other counted %d times, want 1", n)
	}

	yesterday := timestamp(time.Now().AddDate(0, 0, -1))
	for _, status := range []int{200, 404} {
		if _, err := l.db.Exec("INSERT INTO request (time, method, path_id, params, status, duration_ms) VALUES (?, 'GET', ?, '', ?, 1)",
			yesterday, l.pathIDs["/person"], status); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.summarize(time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := count("SELECT COUNT(*) FROM request"); n != 0 {
		t.Errorf("request has %d rows after summarize", n)
	}
	if n := count("SELECT count * 10 + failed FROM daily_counts WHERE path = '/person'"); n != 21 {
		t.Errorf("count and failed: got %d, want 21", n)
	}
}
