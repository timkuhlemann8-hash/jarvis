package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

const localAddr = "127.0.0.1:8765" // nur dieser PC

type Server struct {
	j    *Jarvis
	quit func()
	upd  *updater
}

func same(a, b string) bool {
	return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func token(r *http.Request) string {
	if t := r.Header.Get("X-Jarvis-Token"); t != "" {
		return t
	}
	return r.URL.Query().Get("k")
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "jarvis") })
	auth := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !same(token(r), s.j.cfg.View().LocalToken) {
				http.Error(w, "Kein Zugriff", http.StatusUnauthorized)
				return
			}
			h(w, r)
		})
	}
	auth("POST /api/say", s.say)
	auth("GET /api/events", s.events)
	auth("GET /api/settings", s.getSettings)
	auth("POST /api/settings", s.setSettings)
	auth("POST /api/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"version": version, "lines": append(s.j.pc.Check(), s.upd.check()), "log": logTail(15)})
	})
	auth("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		if err := s.upd.apply(false); err != nil {
			http.Error(w, "Das Update hat nicht geklappt: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		time.AfterFunc(300*time.Millisecond, s.quit)
	})
	auth("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		time.AfterFunc(300*time.Millisecond, s.quit)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) say(w http.ResponseWriter, r *http.Request) {
	var in struct{ Text string }
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "Ungültig", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	rep := s.j.Handle(ctx, in.Text)
	out := map[string]any{"text": rep.Text, "ask": rep.Ask}
	if rep.Image != nil {
		out["image"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(rep.Image)
	}
	writeJSON(w, out)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "nicht möglich", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch := s.j.hub.add()
	defer s.j.hub.remove(ch)
	fmt.Fprintf(w, "data: {\"type\":\"version\",\"text\":%q}\n\n", version)
	if v := s.upd.available(); v != "" {
		fmt.Fprintf(w, "data: {\"type\":\"update\",\"text\":%q}\n\n", v)
	}
	f.Flush()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case e := <-ch:
			b, _ := json.Marshal(e)
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
		}
		f.Flush()
	}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	v := s.j.cfg.View()
	writeJSON(w, map[string]any{
		"name": v.Name, "city": v.City, "model": v.Model, "models": models,
		"hasKey": s.j.cfg.Key() != "", "autostart": s.j.pc.Autostart(), "version": version,
	})
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, City, Model, Key *string
		Autostart              *bool
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "Ungültig", http.StatusBadRequest)
		return
	}
	err := s.j.cfg.Update(func(c *Config) {
		if in.Name != nil {
			c.Name = strings.TrimSpace(*in.Name)
		}
		if in.City != nil {
			c.City = strings.TrimSpace(*in.City)
		}
		if in.Model != nil {
			if _, ok := models[*in.Model]; ok {
				c.Model = *in.Model
			}
		}
	})
	if err == nil && in.Key != nil {
		err = s.j.cfg.SetKey(strings.TrimSpace(*in.Key))
	}
	if err == nil && in.Autostart != nil && *in.Autostart != s.j.pc.Autostart() {
		err = s.j.pc.SetAutostart(*in.Autostart)
	}
	if err != nil {
		http.Error(w, "Speichern hat nicht geklappt: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.getSettings(w, r)
}
