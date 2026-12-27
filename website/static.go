package main

import (
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"io/fs"
	"net/http"
)

var staticVersion = hashStatic()

func hashStatic() string {
	hash := sha256.New()
	err := fs.WalkDir(staticFS, "static", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := staticFS.ReadFile(path)
		hash.Write([]byte(path))
		hash.Write(content)
		return err
	})
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(hash.Sum(nil))[:12]
}

func staticFiles() http.Handler {
	files := http.FileServerFS(staticFS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == staticVersion {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func parsePage(file string) (*template.Template, error) {
	asset := func(name string) string {
		return "/static/" + name + "?v=" + staticVersion
	}
	return template.New("layout.html").Funcs(template.FuncMap{"asset": asset}).
		ParseFS(templateFS, "templates/layout.html", "templates/"+file)
}
