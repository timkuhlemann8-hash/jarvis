package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Rechte: Jede Aktion gehört zu einem Bereich. Für jeden Bereich legt der Nutzer
// fest, ob Jarvis einfach macht, vorher fragt oder es gar nicht darf. Jede Aktion
// geht durch Do und damit durch permit.

const (
	allow = "erlaubt"
	ask   = "fragen"
	off   = "aus"
)

type right struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Info   string   `json:"info"`
	Std    string   `json:"-"`
	Levels []string `json:"levels"`
}

var all = []string{allow, ask, off}

var rights = []right{
	{ID: "apps", Name: "Programme und Fenster", Info: "Öffnen, schließen, Tastenkürzel, Lautstärke", Std: allow, Levels: all},
	{ID: "music", Name: "Musik", Info: "Abspielen, Spotify und Playlists", Std: allow, Levels: all},
	{ID: "web", Name: "Browser", Info: "Webseiten auf dem PC öffnen", Std: allow, Levels: all},
	{ID: "read", Name: "Dateien suchen und öffnen", Info: "Nur in deinen eigenen Ordnern", Std: allow, Levels: all},
	{ID: "write", Name: "Dateien sortieren", Info: "Nie ohne Rückfrage, es wird nichts gelöscht oder überschrieben", Std: ask, Levels: []string{ask, off}},
	{ID: "screen", Name: "Bildschirm zeigen", Info: "Das Bild bleibt auf deinem PC", Std: allow, Levels: all},
	{ID: "power", Name: "Sperren und Ausschalten", Info: "Herunterfahren bestätigst du immer selbst", Std: allow, Levels: all},
}

// Bereich je Aktion. "" braucht kein Recht. Was hier fehlt, ist verboten.
var toolRight = map[string]string{
	"open_app": "apps", "close_app": "apps", "close_apps": "apps", "window": "apps", "keys": "apps", "type_text": "apps",
	"volume": "apps", "brightness": "apps", "clipboard": "apps", "show_desktop": "apps", "pc_status": "apps", "open_folder": "apps",
	"play_music": "music", "media": "music", "open_url": "web", "browser_search": "web",
	"find_files": "read", "open_file": "read", "tidy": "write", "look_at_screen": "screen", "power": "power",
	"gaming": "", // jeder Schritt darin wird einzeln geprüft
	"timer":  "", "timer_list": "", "timer_cancel": "", "note_add": "", "notes_read": "", "weather": "",
}

// Diese Aktionen stellen ihre Rückfrage selbst, mit genauen Angaben.
var asksItself = map[string]bool{"close_apps": true, "tidy": true}

func findRight(id string) *right {
	for i := range rights {
		if rights[i].ID == id {
			return &rights[i]
		}
	}
	return nil
}

func (c configView) level(id string) string {
	r := findRight(id)
	if r == nil {
		return off
	}
	for _, l := range r.Levels {
		if c.Rights[id] == l {
			return l
		}
	}
	return r.Std
}

func (j *Jarvis) permit(ctx context.Context, name string, a Args) error {
	id, known := toolRight[name]
	if !known {
		return fmt.Errorf("Unbekannte Aktion %q.", name)
	}
	if id == "" {
		return nil
	}
	cfg, r := j.cfg.View(), findRight(id)
	if cfg.ControlOff {
		return errors.New("Die PC-Steuerung ist ausgeschaltet. Du kannst sie oben im Fenster wieder einschalten.")
	}
	switch cfg.level(id) {
	case allow:
		return nil
	case off:
		return fmt.Errorf("Das Recht „%s“ ist in deinen Einstellungen ausgeschaltet.", r.Name)
	}
	if asksItself[name] {
		return nil
	}
	return j.confirm(ctx, "Darf ich das machen?", describe(name, a))
}

// ---- Rückfragen ----

type question struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Detail string `json:"detail"`
	answer chan bool
}

var (
	errNo      = errors.New("Okay, dann lasse ich es.")
	errStopped = errors.New("Abgebrochen.")
)

// confirm wartet, bis der Nutzer im Fenster oder per Stimme Ja sagt. Keine
// Antwort ist ein Nein.
func (j *Jarvis) confirm(ctx context.Context, text, detail string) error {
	q := &question{ID: newToken(), Text: text, Detail: detail, answer: make(chan bool, 1)}
	j.askMu.Lock()
	j.asking = q
	j.askMu.Unlock()
	defer func() {
		j.askMu.Lock()
		j.asking = nil
		j.askMu.Unlock()
		j.hub.notify(Event{Type: "confirmed", ID: q.ID})
	}()
	j.hub.notifyOrOpen(Event{Type: "confirm", ID: q.ID, Text: text, Detail: detail})
	j.pc.ShowSelf()
	select {
	case <-ctx.Done():
		return errStopped
	case <-time.After(3 * time.Minute):
		return errors.New("Du hast nicht geantwortet, deshalb habe ich es gelassen.")
	case yes := <-q.answer:
		if !yes {
			return errNo
		}
		return nil
	}
}

func (j *Jarvis) answer(id string, yes bool) bool {
	j.askMu.Lock()
	defer j.askMu.Unlock()
	if j.asking == nil || j.asking.ID != id {
		return false
	}
	select {
	case j.asking.answer <- yes:
	default:
	}
	return true
}

func (j *Jarvis) openQuestion() *question {
	j.askMu.Lock()
	defer j.askMu.Unlock()
	return j.asking
}

// ---- Abbrechen ----

func (j *Jarvis) begin(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	j.runMu.Lock()
	j.cancel = cancel
	j.runMu.Unlock()
	return ctx, func() {
		j.runMu.Lock()
		j.cancel = nil
		j.runMu.Unlock()
		cancel()
	}
}

// Stop bricht die laufende Aufgabe ab. true: es lief etwas.
func (j *Jarvis) Stop() bool {
	j.runMu.Lock()
	defer j.runMu.Unlock()
	if j.cancel == nil {
		return false
	}
	j.cancel()
	return true
}

func (j *Jarvis) busy() bool {
	j.runMu.Lock()
	defer j.runMu.Unlock()
	return j.cancel != nil
}

// ---- Protokoll ----

type logEntry struct {
	Time   time.Time `json:"time"`
	What   string    `json:"what"`
	OK     bool      `json:"ok"`
	Result string    `json:"result,omitempty"`
}

type journal struct {
	mu   sync.Mutex
	path string
	last []logEntry
}

func openJournal(dir string) *journal {
	l := &journal{path: filepath.Join(dir, "protokoll.jsonl")}
	f, err := os.Open(l.path)
	if err != nil {
		return l
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		var e logEntry
		if json.Unmarshal(s.Bytes(), &e) == nil {
			l.last = append(l.last, e)
		}
	}
	l.last = l.last[max(0, len(l.last)-200):]
	return l
}

func (l *journal) add(e logEntry) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = append(l.last, e)
	if len(l.last) > 200 {
		l.last = l.last[1:]
	}
	if i, err := os.Stat(l.path); err == nil && i.Size() > 2<<20 {
		_ = os.Rename(l.path, l.path+".alt")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	_, _ = f.Write(append(b, '\n'))
}

func (l *journal) recent() []logEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]logEntry{}, l.last...)
}

// describe sagt in Worten, was eine Aktion tut. Getippte Texte stehen nicht im
// Protokoll, sie könnten privat sein.
func describe(name string, a Args) string {
	s := func(k string) string { return shorten(a.str(k), 90) }
	with := func(verb, v string) string { return strings.TrimSpace(verb + " " + v) }
	switch name {
	case "open_app":
		return with("Öffne", s("name"))
	case "close_app":
		return with("Schließe", s("name"))
	case "close_apps":
		return with("Schließe", strings.Join(a.list("names"), ", "))
	case "window":
		return with(map[string]string{"minimize": "Minimiere", "maximize": "Vergrößere", "restore": "Stelle wieder her:", "close": "Schließe", "focus": "Wechsle zu", "left": "Schiebe nach links:", "right": "Schiebe nach rechts:"}[a.str("command")], orElse(s("name"), "das Fenster"))
	case "keys":
		return with("Drücke", s("name"))
	case "type_text":
		return fmt.Sprintf("Tippe Text (%d Zeichen)", len([]rune(a.str("text"))))
	case "volume":
		return "Ändere die Lautstärke"
	case "brightness":
		return "Ändere die Helligkeit"
	case "clipboard":
		return "Lege Text in die Zwischenablage"
	case "show_desktop":
		return "Zeige den Desktop"
	case "pc_status":
		return "Prüfe den PC"
	case "open_folder":
		return with("Öffne den Ordner", s("name"))
	case "open_file":
		return with("Öffne Datei:", s("query"))
	case "play_music":
		return with("Spiele", orElse(s("query"), "Musik"))
	case "media":
		return with("Musik:", map[string]string{"play": "weiter", "pause": "Pause", "next": "nächster Titel", "previous": "vorheriger Titel"}[a.str("command")])
	case "open_url":
		return with("Öffne", s("url"))
	case "browser_search":
		return with("Suche im Browser:", s("query"))
	case "find_files":
		return with("Suche Dateien:", s("query"))
	case "tidy":
		return with("Sortiere", s("folder"))
	case "gaming":
		return "Bereite den Gaming-Abend vor"
	case "look_at_screen":
		return "Sehe mir den Bildschirm an"
	case "power":
		return with("PC:", map[string]string{"lock": "sperren", "sleep": "schlafen", "shutdown": "herunterfahren", "restart": "neu starten", "cancel": "Ausschalten abbrechen"}[a.str("command")])
	case "timer":
		return "Stelle einen Timer"
	case "timer_list", "timer_cancel":
		return "Timer"
	case "note_add":
		return "Schreibe eine Notiz"
	case "notes_read":
		return "Lese deine Notizen"
	case "weather":
		return with("Wetter", s("city"))
	}
	return name
}

func orElse(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func shorten(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
