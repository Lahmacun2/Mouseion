package main

import (
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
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
	otherName, "/", "/person", "/events", "/works", "/places", "/organizations", "/entity", "/robots.txt", "/legalnotice", "/privacypolicy",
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
	week     string
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func prepareSearchTable(db *sql.DB, table string) error {
	var old int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = 'week'", table).Scan(&old); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var queries []string
	if old > 0 {
		queries = append(queries, `
			INSERT INTO value_popularity (week, field_id, value_id, count)
			SELECT week, field_id, value_id, count FROM `+table+` WHERE true
			ON CONFLICT (week, field_id, value_id) DO UPDATE SET count = count + excluded.count`,
			"DROP VIEW IF EXISTS "+table+"_counts",
			"DROP TABLE "+table)
	}
	queries = append(queries, `
		CREATE TABLE IF NOT EXISTS `+table+` (
			field_id INTEGER NOT NULL REFERENCES field (id), value_id INTEGER NOT NULL REFERENCES value (id))`)

	for _, query := range queries {
		if _, err := tx.Exec(query); err != nil {
			return err
		}
	}
	return tx.Commit()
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

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS daily (
			date TEXT NOT NULL, path_id INTEGER NOT NULL REFERENCES path (id), count INTEGER NOT NULL, failed INTEGER NOT NULL,
			PRIMARY KEY (date, path_id)) WITHOUT ROWID;
		CREATE TABLE IF NOT EXISTS value_popularity (
			week TEXT NOT NULL, field_id INTEGER NOT NULL REFERENCES field (id), value_id INTEGER NOT NULL REFERENCES value (id),
			count INTEGER NOT NULL, PRIMARY KEY (week, field_id, value_id)) WITHOUT ROWID;
		CREATE VIEW IF NOT EXISTS popular_values AS
			SELECT week, field.name AS field, value.name AS value, count FROM value_popularity
			JOIN field ON field.id = field_id JOIN value ON value.id = value_id ORDER BY week DESC, count DESC;
		CREATE VIEW IF NOT EXISTS daily_counts AS
			SELECT date, path.name AS path, count, failed FROM daily JOIN path ON path.id = path_id ORDER BY date DESC, count DESC;`); err != nil {
		db.Close()
		return nil, err
	}

	for _, table := range logTables {
		if err := prepareSearchTable(db, table); err != nil {
			db.Close()
			return nil, err
		}
	}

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
	var pending int
	err = db.QueryRow("PRAGMA user_version").Scan(&pending)
	if err == nil && pending > 0 {
		var t time.Time
		t, err = time.Parse("20060102", strconv.Itoa(pending))
		l.week = t.Format("2006-01-02")
	}
	if err == nil {
		err = l.rollover(time.Now())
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
		if err := l.summarize(time.Now()); err != nil {
			log.Printf("summarize logs: %v", err)
		}
		if err := l.deleteBefore(time.Now().AddDate(0, -logKeepMonths, 0)); err != nil {
			log.Printf("delete old logs: %v", err)
		}
		<-ticker.C
	}
}

func (l *logger) summarize(now time.Time) error {
	today := now.UTC().Format("2006-01-02")
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		INSERT INTO daily (date, path_id, count, failed)
		SELECT substr(time, 1, 10), path_id, COUNT(*), SUM(status >= 400) FROM request WHERE time < ? GROUP BY 1, 2
		ON CONFLICT (date, path_id) DO UPDATE SET count = count + excluded.count, failed = failed + excluded.failed`, today); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM request WHERE time < ?", today); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *logger) deleteBefore(t time.Time) error {
	_, err := l.db.Exec("DELETE FROM request WHERE time < ?", timestamp(t))
	return err
}

func (l *logger) rollover(now time.Time) error {
	week := weekStart(now)
	if week == l.week {
		return nil
	}
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if l.week != "" {
		for _, table := range logTables {
			if _, err := tx.Exec(`
				INSERT INTO value_popularity (week, field_id, value_id, count)
				SELECT ?, field_id, value_id, COUNT(*) FROM `+table+` WHERE true GROUP BY field_id, value_id
				ON CONFLICT (week, field_id, value_id) DO UPDATE SET count = count + excluded.count`, l.week); err != nil {
				return err
			}
			if _, err := tx.Exec("DELETE FROM " + table); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec("PRAGMA user_version = " + strings.ReplaceAll(week, "-", "")); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	l.week = week
	return nil
}

func untilNextWeek(now time.Time) time.Duration {
	monday := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 7-(int(now.UTC().Weekday())+6)%7)
	return monday.Sub(now)
}

func (l *logger) run() {
	timer := time.NewTimer(untilNextWeek(time.Now()))
	defer timer.Stop()
	for {
		var batch []logEntry
		select {
		case entry := <-l.queue:
			batch = []logEntry{entry}
			for len(batch) < logBatchSize && len(l.queue) > 0 {
				batch = append(batch, <-l.queue)
			}
		case <-timer.C:
			timer.Reset(untilNextWeek(time.Now()))
		}
		if err := l.rollover(time.Now()); err != nil {
			log.Printf("summarize searches: %v", err)
		}
		if len(batch) > 0 {
			if err := l.write(batch); err != nil {
				log.Printf("write log: %v", err)
			}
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

func weekStart(t time.Time) string {
	t = t.UTC()
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7).Format("2006-01-02")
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
	add := func(field, value string) {
		l.add(statement{
			"INSERT INTO " + logTables[kind.name] + " (field_id, value_id) VALUES (?, COALESCE((SELECT id FROM value WHERE name = ?), ?))",
			[]any{l.fieldIDs[field], value, l.otherID},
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
