// Copyright (c) The peek authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package web implements the peek HTTP interface: a single page web
// application and its read-only JSON API.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/usbarmory/peek/explorer"
	"github.com/usbarmory/peek/internal/database"
)

//go:embed ui/index.html
var uiFS embed.FS

type meta struct {
	Platform    string                 `json:"platform"`
	SoC         string                 `json:"soc,omitempty"`
	Title       string                 `json:"title"`
	Model       string                 `json:"model"`
	Family      string                 `json:"family"`
	Revision    string                 `json:"revision"`
	Native      bool                   `json:"native"`
	Simulated   bool                   `json:"simulated"`
	Info        []string               `json:"info,omitempty"`
	Peripherals []*database.Peripheral `json:"peripherals"`
}

func writeJSON(w http.ResponseWriter, r *http.Request, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		json.NewEncoder(gz).Encode(v)
		return
	}

	json.NewEncoder(w).Encode(v)
}

// Handler returns an http.Handler serving the explorer web interface and
// its JSON API under prefix (e.g. "/regs/").
//
// API endpoints (relative to prefix):
//
//	GET api/meta          register database and SoC information
//	GET api/read?p=A,B    live values of peripherals A and B
//	GET api/access        which peripherals are currently readable (and why not)
//	GET api/summary       derived system overview
func Handler(e *explorer.Explorer, prefix string) http.Handler {
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	mux := http.NewServeMux()

	var metaOnce sync.Once
	var metaGz []byte

	mux.HandleFunc("/api/meta", func(w http.ResponseWriter, r *http.Request) {
		metaOnce.Do(func() {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			json.NewEncoder(gz).Encode(&meta{
				Platform:    e.Platform().Name,
				SoC:         socName(e.SoC()),
				Title:       e.Title(),
				Model:       e.Model,
				Family:      e.Family,
				Revision:    e.Revision,
				Native:      e.Native,
				Simulated:   e.Bus().Simulated(),
				Info:        e.Info,
				Peripherals: e.Peripherals(),
			})
			gz.Close()
			metaGz = buf.Bytes()
		})

		w.Header().Set("Content-Type", "application/json")

		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(metaGz)
			return
		}

		gz, _ := gzip.NewReader(bytes.NewReader(metaGz))
		buf := new(bytes.Buffer)
		buf.ReadFrom(gz)
		w.Write(buf.Bytes())
	})

	mux.HandleFunc("/api/read", func(w http.ResponseWriter, r *http.Request) {
		var res []*explorer.Snapshot

		for _, name := range strings.Split(r.URL.Query().Get("p"), ",") {
			if name == "" {
				continue
			}

			s, err := e.Read(name)

			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}

			res = append(res, s)
		}

		writeJSON(w, r, res)
	})

	mux.HandleFunc("/api/access", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, e.Access())
	})

	mux.HandleFunc("/api/summary", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, r, e.Summary())
	})

	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		page, _ := uiFS.ReadFile("ui/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(page)
	})

	return http.StripPrefix(strings.TrimSuffix(prefix, "/"), readOnly(mux))
}

// readOnly rejects any method other than GET/HEAD, there is no write path.
func readOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "read-only", http.StatusMethodNotAllowed)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func socName(s *explorer.SoC) string {
	if s == nil {
		return ""
	}

	return s.Name
}
