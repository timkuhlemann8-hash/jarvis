package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Jarvis hält den Zustand. mu sorgt dafür, dass Befehle nacheinander laufen.
type Jarvis struct {
	cfg     *Config
	pc      Desktop
	hub     *Hub
	journal *journal
	memory  *memory
	spotify *spotify

	mu       sync.Mutex // schützt alles bis zur Leerzeile
	lastUsed time.Time
	brain    brain
	granted  map[string]bool // für diese Aufgabe erlaubt
	scale    float64         // Bildschirm im Verhältnis zum letzten Bild
	hidden   bool            // eigenes Fenster ist gerade aus dem Weg

	runMu  sync.Mutex
	cancel context.CancelFunc // bricht die laufende Aufgabe ab

	askMu  sync.Mutex
	asking *question

	timerMu sync.Mutex
	timers  []*timerEntry
}

func newJarvis(cfg *Config, pc Desktop, hub *Hub) *Jarvis {
	dir := filepath.Dir(cfg.path)
	return &Jarvis{lastUsed: time.Now(), cfg: cfg, pc: pc, hub: hub, journal: openJournal(dir), memory: openMemory(dir), spotify: &spotify{cfg: cfg, pc: pc}}
}

type Reply struct {
	Text  string
	More  string // steht nur im Chat, wird nicht vorgelesen
	Image []byte
	Ask   bool // Jarvis wartet auf eine Antwort
}

var (
	reStop  = regexp.MustCompile(`(?i)^(?:stopp?|halt|abbrechen|brich ab|hör auf|aufhören|abbruch)$`)
	quickly = map[string]bool{"volume": true, "media": true, "timer_list": true, "timer": true} // geht auch neben einer Aufgabe
)

func (j *Jarvis) Handle(ctx context.Context, text string) (r Reply) {
	defer func() { log.Printf("Befehl %q -> %q", text, r.Text) }()
	text = strings.TrimSpace(text)
	if text == "" {
		return Reply{Text: "Ich habe nichts gehört."}
	}

	// Eine offene Frage und Stopp gelten der laufenden Aufgabe.
	plain := cleanInput(text)
	if q := j.openQuestion(); q != nil {
		switch {
		case reYes.MatchString(plain):
			j.answer(q.ID, true)
			return Reply{Text: "Okay."}
		case reNo.MatchString(plain):
			j.answer(q.ID, false)
			return Reply{Text: "Okay, dann nicht."}
		}
		return Reply{Text: "Sag bitte erst Ja oder Nein. " + q.Text, Ask: true}
	}
	if !j.mu.TryLock() {
		if reStop.MatchString(plain) && j.Stop() {
			return Reply{Text: "Okay, ich höre auf."}
		}
		if calls := j.parseLocal(text); len(calls) == 1 && quickly[calls[0].Name] {
			r, err := j.runLocal(ctx, calls)
			if err != nil {
				r.Text = errText(err)
			}
			return r
		}
		free := false
		for range 100 { // kurze Befehle abwarten
			if sleep(ctx, 100*time.Millisecond) != nil {
				return Reply{Text: errStopped.Error()}
			}
			if free = j.mu.TryLock(); free {
				break
			}
		}
		if !free {
			return Reply{Text: "Ich bin noch mit der letzten Aufgabe beschäftigt. Sag Stopp, wenn ich aufhören soll."}
		}
	}
	defer j.mu.Unlock()
	defer func() { j.lastUsed = time.Now() }()
	ctx, end := j.begin(ctx)
	defer end()
	j.granted, j.hidden = map[string]bool{}, false
	defer func() {
		if j.hidden {
			j.pc.ShowSelf()
		}
	}()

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
			return r
		}
	}
	if key == "" {
		return Reply{Text: "Ich habe „" + text + "“ gehört. Dafür brauche ich deinen Claude-Schlüssel, den du in den Einstellungen einträgst. Ohne ihn gehen zum Beispiel: Öffne Spotify und spiel Musik."}
	}
	return j.ask(context.WithValue(ctx, claudeKey{}, true), key, text)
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
	if errors.Is(err, errNo) {
		return "Okay, dann lasse ich es."
	}
	s := err.Error()
	if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") {
		return s
	}
	log.Print("Fehler: ", err)
	return "Das hat leider nicht geklappt."
}

// ---- Ereignisse an offene Fenster ----

type Event struct {
	Type   string     `json:"type"` // alarm, listen, version, update, confirm, confirmed, step, plan, note, changed
	Text   string     `json:"text,omitempty"`
	ID     string     `json:"id,omitempty"`
	Detail string     `json:"detail,omitempty"`
	State  string     `json:"state,omitempty"` // bei step: run, ok, fail
	Plan   []PlanStep `json:"plan,omitempty"`
}

type PlanStep struct {
	Text  string `json:"text"`
	State string `json:"state"` // offen, läuft, fertig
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
	ch := make(chan Event, 64)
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

// notifyOrOpen öffnet zusätzlich das Fenster, wenn keins da ist. Neue Fenster
// bekommen offene Fragen beim Verbinden, deshalb wird hier nichts aufgehoben.
func (h *Hub) notifyOrOpen(e Event) {
	h.notify(e)
	h.mu.Lock()
	empty, open := len(h.clients) == 0, h.onEmpty
	h.mu.Unlock()
	if empty && open != nil {
		open()
	}
}

func (h *Hub) empty() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients) == 0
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
