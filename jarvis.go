package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"
)

type pendingAction struct {
	command string
	expires time.Time
}

// Jarvis hält den Zustand. mu sorgt dafür, dass Befehle nacheinander laufen.
type Jarvis struct {
	cfg *Config
	pc  Desktop
	hub *Hub

	mu       sync.Mutex
	lastUsed time.Time
	pending  *pendingAction
	brain    brain

	timerMu sync.Mutex
	timers  []*timerEntry
}

type Reply struct {
	Text  string
	Image []byte
	Ask   bool // Jarvis wartet auf Ja/Nein
}

func (j *Jarvis) Handle(ctx context.Context, text string) (r Reply) {
	defer func() { log.Printf("Befehl %q -> %q", text, r.Text) }()
	j.mu.Lock()
	defer j.mu.Unlock()
	defer func() { j.lastUsed = time.Now() }()
	text = strings.TrimSpace(text)
	if text == "" {
		return Reply{Text: "Ich habe nichts gehört."}
	}

	if p := j.pending; p != nil {
		j.pending = nil
		answer := cleanInput(text)
		if time.Now().Before(p.expires) {
			switch {
			case reYes.MatchString(answer):
				if err := j.pc.Power(p.command); err != nil {
					return Reply{Text: errText(err)}
				}
				return Reply{Text: "Okay, in 20 Sekunden geht es los. Sag Abbrechen, wenn du es dir anders überlegst."}
			case reNo.MatchString(answer):
				return Reply{Text: "Okay, der PC bleibt an."}
			}
		}
	}

	key := j.cfg.Key()
	calls := j.parseLocal(text)
	if calls == nil && key == "" {
		calls = j.guess(text) // ohne Claude lieber sinnvoll raten als aufgeben
	}
	if calls != nil {
		r, err := j.runLocal(ctx, calls)
		var nf notFoundError
		if err == nil || key == "" || !errors.As(err, &nf) {
			if err != nil {
				r.Text = strings.TrimSpace(r.Text + " " + errText(err))
			}
			j.brain.noteLocal(text, r.Text)
			r.Ask = j.pending != nil
			return r
		}
	}
	if key == "" {
		return Reply{Text: "Ich habe „" + text + "“ gehört, kann damit aber nichts anfangen. Sag zum Beispiel: Öffne Spotify und spiel Musik."}
	}
	r = j.ask(ctx, key, text)
	r.Ask = j.pending != nil
	return r
}

// idle sagt, ob ein Neustart gerade niemanden stört: kein Befehl, kein Timer.
func (j *Jarvis) idle() bool {
	if !j.mu.TryLock() {
		return false
	}
	defer j.mu.Unlock()
	j.timerMu.Lock()
	defer j.timerMu.Unlock()
	return len(j.timers) == 0 && time.Since(j.lastUsed) > quietFor
}

func (j *Jarvis) runLocal(ctx context.Context, calls []Call) (Reply, error) {
	var texts []string
	var r Reply
	for _, c := range calls {
		if c.Reply != "" {
			texts = append(texts, c.Reply)
			continue
		}
		res, err := j.Do(ctx, c.Name, c.Args)
		if err != nil {
			r.Text = strings.Join(texts, " ")
			return r, err
		}
		texts = append(texts, res.Text)
		if res.Image != nil {
			r.Image = res.Image
		}
	}
	r.Text = strings.Join(texts, " ")
	return r, nil
}

// errText lässt eigene deutsche Meldungen durch und versteckt technische.
func errText(err error) string {
	s := err.Error()
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") {
		return s
	}
	log.Print("Fehler: ", err)
	return "Das hat leider nicht geklappt."
}

// ---- Ereignisse an offene Fenster ----

type Event struct {
	Type string `json:"type"` // "alarm", "listen", "version" oder "update"
	Text string `json:"text,omitempty"`
}

type Hub struct {
	mu      sync.Mutex
	clients map[chan Event]bool
	missed  []Event
	onEmpty func() // öffnet das Fenster, wenn keins da ist
}

func (h *Hub) add() chan Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan Event, 16)
	h.clients[ch] = true
	for _, e := range h.missed {
		select {
		case ch <- e:
		default:
		}
	}
	h.missed = nil
	return ch
}

func (h *Hub) remove(ch chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, ch)
}

// notify erreicht nur offene Seiten: kein Nachreichen, kein neues Fenster.
func (h *Hub) notify(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- e:
		default:
		}
	}
}

func (h *Hub) alarm(text string) { h.send(Event{Type: "alarm", Text: text}) }

// send stellt sicher, dass die Nachricht ankommt, notfalls in einem neuen Fenster.
func (h *Hub) send(e Event) {
	h.mu.Lock()
	for ch := range h.clients {
		select {
		case ch <- e:
		default:
		}
	}
	empty := len(h.clients) == 0
	if empty {
		h.missed = append(h.missed, e)
	}
	open := h.onEmpty
	h.mu.Unlock()
	if empty && open != nil {
		open()
	}
}
