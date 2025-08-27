package handlers

import (
	"html/template"
	"net/http"
	"time"

	"my-link-shortener/internal/storage"
)

type Handler struct {
	Store        storage.Storage
	Template     *template.Template
	ExpiringTime time.Duration
}

func NewHandler(store storage.Storage, tpl *template.Template, ttl time.Duration) *Handler {
	return &Handler{
		Store:        store,
		Template:     tpl,
		ExpiringTime: ttl,
	}
}

func (h *Handler) extractHostname(r *http.Request) string {
	schema := "http"
	if s, ok := r.Header["X-Forwarded-Proto"]; ok {
		schema = s[0]
	}

	hostname := schema + "://"
	if hst, ok := r.Header["X-Forwarded-Host"]; ok {
		hostname += hst[0]
	} else if len(r.Host) > 0 {
		hostname += r.Host
	}

	return hostname
}

func (h *Handler) ShortenHandler(w http.ResponseWriter, r *http.Request) {
	shorten := func() (string, bool) {
		target := r.FormValue("url")
		if len(target) == 0 {
			http.Error(w, "No url to shorten.", http.StatusBadRequest)
			return "", false
		}

		alias := h.Store.Save(target, h.ExpiringTime)
		location := h.extractHostname(r) + alias

		return location, true
	}

	switch r.Method {
	case http.MethodPost:
		if location, ok := shorten(); ok {
			w.Header().Set("Location", location)
			w.WriteHeader(http.StatusCreated)
		}
	case http.MethodGet:
		if location, ok := shorten(); ok {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(location))
		}
	default:
		http.Error(w, "", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) ExpandHandler(w http.ResponseWriter, r *http.Request) {
	alias := r.URL.Path
	if target, ok := h.Store.Load(alias); ok {
		w.Header().Set("Location", target)
		w.WriteHeader(http.StatusFound)
	} else if r.URL.Path == "/" {
		if err := h.Template.Execute(w, nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	} else {
		http.Error(w, "", http.StatusNotFound)
	}
}
