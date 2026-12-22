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
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

const localAddr = "127.0.0.1:8765" // nur dieser PC

type Server struct {
	j    *Jarvis
	quit func()
	upd  *updater

	jobMu sync.Mutex
	jobs  map[string]*job
}

// job ist ein laufender Auftrag. Er läuft weiter, auch wenn das Fenster zugeht.
type job struct {
	done  chan struct{}
	reply Reply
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
	auth("GET /api/reply", s.reply)
	auth("GET /api/events", s.events)
	auth("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"stopped": s.j.Stop()})
	})
	auth("POST /api/confirm", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID  string
			Yes bool
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || !s.j.answer(in.ID, in.Yes) {
			http.Error(w, "Diese Frage ist nicht mehr offen.", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	auth("GET /api/stats", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.j.pc.Stats()) })
	auth("GET /api/log", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.j.journal.recent()) })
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
	id, b := newToken(), &job{done: make(chan struct{})}
	s.jobMu.Lock()
	if s.jobs == nil {
		s.jobs = map[string]*job{}
	}
	s.jobs[id] = b
	s.jobMu.Unlock()
	go func() {
		b.reply = s.j.Handle(context.Background(), in.Text)
		close(b.done)
		if s.j.hub.empty() { // Fenster zu: trotzdem Bescheid geben
			s.j.hub.alarm(b.reply.Text)
		}
		time.AfterFunc(10*time.Minute, func() {
			s.jobMu.Lock()
			delete(s.jobs, id)
			s.jobMu.Unlock()
		})
	}()
	writeJSON(w, map[string]string{"id": id})
}

// reply wartet kurz auf das Ergebnis; 204 heißt: läuft noch, frag wieder.
func (s *Server) reply(w http.ResponseWriter, r *http.Request) {
	s.jobMu.Lock()
	b := s.jobs[r.URL.Query().Get("id")]
	s.jobMu.Unlock()
	if b == nil {
		http.Error(w, "Diesen Auftrag gibt es nicht mehr.", http.StatusNotFound)
		return
	}
	select {
	case <-r.Context().Done():
		return
	case <-time.After(25 * time.Second):
		w.WriteHeader(http.StatusNoContent)
		return
	case <-b.done:
	}
	out := map[string]any{"text": b.reply.Text, "more": b.reply.More, "ask": b.reply.Ask}
	if b.reply.Image != nil {
		out["image"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.reply.Image)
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
	if q := s.j.openQuestion(); q != nil {
		b, _ := json.Marshal(Event{Type: "confirm", ID: q.ID, Text: q.Text, Detail: q.Detail})
		fmt.Fprintf(w, "data: %s\n\n", b)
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
	type rightView struct {
		right
		Level string `json:"level"`
	}
	var rs []rightView
	for _, r := range rights {
		rs = append(rs, rightView{r, v.level(r.ID)})
	}
	writeJSON(w, map[string]any{
		"name": v.Name, "city": v.City, "wake": v.Wake, "control": !v.ControlOff, "rights": rs,
		"autostart": s.j.pc.Autostart(), "version": version,
	})
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, City               *string
		Autostart, Wake, Control *bool
		Rights                   map[string]string
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		http.Error(w, "Ungültig", http.StatusBadRequest)
		return
	}
	before := s.j.cfg.View()
	err := s.j.cfg.Update(func(c *Config) {
		if in.Wake != nil {
			c.Wake = *in.Wake
		}
		if in.Control != nil {
			c.ControlOff = !*in.Control
		}
		for id, l := range in.Rights {
			if r := findRight(id); r != nil && slices.Contains(r.Levels, l) {
				if c.Rights == nil {
					c.Rights = map[string]string{}
				}
				c.Rights[id] = l
			}
		}
		if in.Name != nil {
			c.Name = strings.TrimSpace(*in.Name)
		}
		if in.City != nil {
			c.City = strings.TrimSpace(*in.City)
		}
	})
	if after := s.j.cfg.View(); after.ControlOff && !before.ControlOff {
		s.j.Stop() // Ausschalten wirkt sofort, auch mitten in einer Aufgabe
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
