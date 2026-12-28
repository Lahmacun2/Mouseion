package main

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	limitBurst      = 60.0
	limitPerSecond  = 5.0
	expensiveCost   = 5.0
	strikeLimit     = 30
	strikeWindow    = time.Minute
	floodBan        = time.Hour
	probeBan        = 24 * time.Hour
	limitSweepEvery = 10 * time.Minute
)

var probeMarks = []string{".php", ".env", ".git", ".aspx", "wp-admin", "wp-login", "wp-content", "wp-includes", "phpmyadmin", "cgi-bin"}

var expensivePaths = map[string]bool{
	"/api/person": true, "/api/events": true, "/api/works": true, "/api/places": true, "/api/organizations": true,
	"/entity": true,
}

type client struct {
	tokens      float64
	seen        time.Time
	strikes     int
	strikeStart time.Time
	bannedUntil time.Time
}

type limiter struct {
	mu      sync.Mutex
	clients map[string]*client
	swept   time.Time
}

func newLimiter() *limiter {
	return &limiter{clients: make(map[string]*client), swept: time.Now()}
}

func clientKey(r *http.Request) (string, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return host, true
	}
	if address.IsLoopback() {
		forwarded := r.Header.Get("X-Forwarded-For")
		if forwarded == "" {
			return "", false
		}
		last := strings.TrimSpace(forwarded[strings.LastIndexByte(forwarded, ',')+1:])
		if address, err = netip.ParseAddr(last); err != nil {
			return last, true
		}
	}
	if address.Is6() && !address.Is4In6() {
		prefix, _ := address.Prefix(64)
		return prefix.String(), true
	}
	return address.String(), true
}

func isProbe(path string) bool {
	path = strings.ToLower(path)
	for _, mark := range probeMarks {
		if strings.Contains(path, mark) {
			return true
		}
	}
	return false
}

func (l *limiter) check(key, path string, now time.Time) (int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)

	c, known := l.clients[key]
	if !known {
		c = &client{tokens: limitBurst, seen: now}
		l.clients[key] = c
	}
	if now.Before(c.bannedUntil) {
		return http.StatusForbidden, c.bannedUntil.Sub(now)
	}
	if isProbe(path) {
		c.bannedUntil = now.Add(probeBan)
		log.Printf("banned a client for %s: probe %q", probeBan, path)
		return http.StatusForbidden, probeBan
	}
	if strings.HasPrefix(path, "/static/") {
		return http.StatusOK, 0
	}

	cost := 1.0
	if expensivePaths[path] || strings.Contains(path, "-hierarchy") {
		cost = expensiveCost
	}
	c.tokens = min(limitBurst, c.tokens+now.Sub(c.seen).Seconds()*limitPerSecond)
	c.seen = now
	if c.tokens >= cost {
		c.tokens -= cost
		return http.StatusOK, 0
	}

	if now.Sub(c.strikeStart) > strikeWindow {
		c.strikes, c.strikeStart = 0, now
	}
	c.strikes++
	if c.strikes >= strikeLimit {
		c.bannedUntil = now.Add(floodBan)
		log.Printf("banned a client for %s: too many requests", floodBan)
		return http.StatusForbidden, floodBan
	}
	return http.StatusTooManyRequests, time.Duration((cost - c.tokens) / limitPerSecond * float64(time.Second))
}

func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.swept) < limitSweepEvery {
		return
	}
	l.swept = now
	for key, c := range l.clients {
		if now.After(c.bannedUntil) && now.Sub(c.seen) > limitSweepEvery {
			delete(l.clients, key)
		}
	}
}

func (l *limiter) limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key, limited := clientKey(r); limited {
			if status, wait := l.check(key, r.URL.Path, time.Now()); status != http.StatusOK {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				writeJSON(w, status, map[string]string{"error": "too many requests, try again later"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(`User-agent: *
Disallow: /api/
Disallow: /person-hierarchy-full
Disallow: /event-hierarchy-full
Disallow: /creative-work-hierarchy-full
Disallow: /place-hierarchy-full
Disallow: /organization-hierarchy-full
Crawl-delay: 10
`))
}
