package main

import (
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	logQueueSize  = 4096
	logBatchSize  = 500
	logMaxParams  = 2000
	logKeepMonths = 2
	logCleanEvery = 7 * 24 * time.Hour
)

var logTables = map[string]string{
	"person":        "person",
	"events":        "event",
	"works":         "creative_work",
	"places":        "place",
	"organizations": "organization",
}

const otherName = "other"

var logPaths = []string{
	otherName, "/", "/person", "/events", "/works", "/places", "/organizations", "/entity", "/legalnotice", "/privacypolicy",
	"/person-hierarchy", "/person-hierarchy-full", "/event-hierarchy", "/event-hierarchy-full",
	"/creative-work-hierarchy", "/creative-work-hierarchy-full", "/place-hierarchy", "/place-hierarchy-full",
	"/organization-hierarchy", "/organization-hierarchy-full",
	"/api/person", "/api/events", "/api/works", "/api/places", "/api/organizations",
	"/api/random", "/api/suggest", "/api/range", "/api/related",
}

var logFields = []string{
	"type", "birthPlace", "deathPlace", "burialPlace", "location", "locationCreated", "contentLocation", "neighbor",
}

type statement struct {
	query string
	args  []any
}

type logEntry []statement

type logger struct {
	db       *sql.DB
	queue    chan logEntry
	pathIDs  map[string]int64
	fieldIDs map[string]int64
	otherID  int64
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func createLogDB(path, sourcePath string) error {
	partial := path + ".new"
	if err := os.Remove(partial); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	db, err := sql.Open("sqlite3", "file:"+partial)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	schema := ""
	for _, table := range []string{"path", "field", "value"} {
		schema += `
		CREATE TABLE ` + table + ` (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);`
	}
	schema += `
		CREATE TABLE request (
			time TEXT NOT NULL, method TEXT NOT NULL, path_id INTEGER NOT NULL REFERENCES path (id), params TEXT NOT NULL,
			status INTEGER NOT NULL, duration_ms INTEGER NOT NULL);`
	for _, table := range logTables {
		schema += `
		CREATE TABLE ` + table + ` (
			time TEXT NOT NULL, field_id INTEGER NOT NULL REFERENCES field (id), value_id INTEGER NOT NULL REFERENCES value (id));
		CREATE VIEW ` + table + `_counts AS
			SELECT field.name AS field, value.name AS value, COUNT(*) AS count, MIN(time) AS first_time, MAX(time) AS last_time
			FROM ` + table + ` JOIN field ON field.id = field_id JOIN value ON value.id = value_id
			GROUP BY field_id, value_id ORDER BY count DESC, value.name;`
	}
	if _, err := db.Exec(schema); err != nil {
		return err
	}

	var labels []string
	for _, field := range logFields {
		labels = append(labels, `SELECT label FROM source."`+field+`" WHERE label IS NOT NULL`)
	}
	if _, err := db.Exec("ATTACH DATABASE ? AS source", "file:"+sourcePath+"?mode=ro"); err != nil {
		return err
	}
	if _, err := db.Exec("INSERT OR IGNORE INTO value (name) " + strings.Join(labels, " UNION ALL ")); err != nil {
		return err
	}
	for _, name := range []string{otherName, personKind.rootName, eventKind.rootName, workKind.rootName, placeKind.rootName, organizationKind.rootName} {
		insert := insertName("value", name)
		if _, err := db.Exec(insert.query, insert.args...); err != nil {
			return err
		}
	}
	if err := db.Close(); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func openLogger(path, sourcePath string) (*logger, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		log.Printf("creating %s", path)
		if err := createLogDB(path, sourcePath); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?_foreign_keys=on&_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	l := &logger{db: db, queue: make(chan logEntry, logQueueSize)}
	l.pathIDs, err = loadIDs(db, "path", logPaths)
	if err == nil {
		l.fieldIDs, err = loadIDs(db, "field", logFields)
	}
	if err == nil {
		var ids map[string]int64
		ids, err = loadIDs(db, "value", []string{otherName})
		l.otherID = ids[otherName]
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	go l.run()
	go l.clean()
	return l, nil
}

func loadIDs(db *sql.DB, table string, names []string) (map[string]int64, error) {
	ids := make(map[string]int64, len(names))
	for _, name := range names {
		var id int64
		insert := insertName(table, name)
		if _, err := db.Exec(insert.query, insert.args...); err != nil {
			return nil, err
		}
		if err := db.QueryRow("SELECT id FROM "+table+" WHERE name = ?", name).Scan(&id); err != nil {
			return nil, err
		}
		ids[name] = id
	}
	return ids, nil
}

func (l *logger) clean() {
	ticker := time.NewTicker(logCleanEvery)
	defer ticker.Stop()
	for {
		if err := l.deleteBefore(time.Now().AddDate(0, -logKeepMonths, 0)); err != nil {
			log.Printf("delete old logs: %v", err)
		}
		<-ticker.C
	}
}

func (l *logger) deleteBefore(t time.Time) error {
	tables := []string{"request"}
	for _, table := range logTables {
		tables = append(tables, table)
	}
	for _, table := range tables {
		if _, err := l.db.Exec("DELETE FROM "+table+" WHERE time < ?", timestamp(t)); err != nil {
			return err
		}
	}
	return nil
}

func (l *logger) run() {
	for entry := range l.queue {
		batch := []logEntry{entry}
		for len(batch) < logBatchSize && len(l.queue) > 0 {
			batch = append(batch, <-l.queue)
		}
		if err := l.write(batch); err != nil {
			log.Printf("write log: %v", err)
		}
	}
}

func (l *logger) write(batch []logEntry) error {
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, entry := range batch {
		for _, st := range entry {
			if _, err := tx.Exec(st.query, st.args...); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func insertName(table, name string) statement {
	return statement{"INSERT OR IGNORE INTO " + table + " (name) VALUES (?)", []any{name}}
}

func (l *logger) add(statements ...statement) {
	select {
	case l.queue <- statements:
	default:
	}
}

func timestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func (l *logger) requests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		params := r.URL.RawQuery
		if len(params) > logMaxParams {
			params = params[:logMaxParams]
		}
		pathID, known := l.pathIDs[r.URL.Path]
		if !known {
			pathID = l.pathIDs[otherName]
		}
		l.add(statement{
			"INSERT INTO request (time, method, path_id, params, status, duration_ms) VALUES (?, ?, ?, ?, ?, ?)",
			[]any{timestamp(start), r.Method, pathID, params, rec.status, time.Since(start).Milliseconds()},
		})
	})
}

func (l *logger) search(kind pageKind, values url.Values) {
	if l == nil {
		return
	}
	if page := values.Get("page"); page != "" && page != "1" {
		return
	}
	now := timestamp(time.Now())
	add := func(field, value string) {
		l.add(statement{
			"INSERT INTO " + logTables[kind.name] + " VALUES (?, ?, COALESCE((SELECT id FROM value WHERE name = ?), ?))",
			[]any{now, l.fieldIDs[field], value, l.otherID},
		})
	}
	typed := false
	for _, f := range kind.fields {
		value := strings.TrimSpace(values.Get(f.Name))
		if _, logged := l.fieldIDs[f.Name]; !logged || value == "" {
			continue
		}
		typed = typed || f.Name == "type"
		add(f.Name, value)
	}
	if !typed {
		add("type", kind.rootName)
	}
}
