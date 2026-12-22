package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Result struct {
	Text    string
	Image   []byte // JPEG
	PDF     []byte
	Private bool // nur für Claude, nicht im Chat zeigen
}

type Args map[string]any

func (a Args) str(k string) string { s, _ := a[k].(string); return strings.TrimSpace(s) }
func (a Args) raw(k string) string { s, _ := a[k].(string); return s }
func (a Args) flag(k string) bool  { b, _ := a[k].(bool); return b }

func (a Args) list(k string) []string {
	var out []string
	switch l := a[k].(type) {
	case []string:
		return l
	case []any:
		for _, v := range l {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

func (a Args) items(k string) []Args {
	var out []Args
	l, _ := a[k].([]any)
	for _, v := range l {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (a Args) num(k string) int {
	switch v := a[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

type claudeKey struct{}

func byClaude(ctx context.Context) bool { return ctx.Value(claudeKey{}) != nil }

// Do führt genau eine Aktion aus. Befehlserkennung und Claude nutzen beide
// diesen Weg, damit für beide dieselben Rechte und dasselbe Protokoll gelten.
func (j *Jarvis) Do(ctx context.Context, name string, a Args) (Result, error) {
	what, id := describe(name, a), newToken()[:8]
	silent := name == "plan" || name == "ask_user"
	if !silent {
		j.hub.notify(Event{Type: "step", ID: id, Text: what, State: "run"})
	}
	err := ctx.Err() // nach Stopp läuft nichts mehr an
	if err == nil {
		err = j.permit(ctx, name, a)
	}
	var r Result
	if err == nil {
		r, err = j.act(ctx, name, a)
	}
	if ctx.Err() != nil {
		err = errStopped
	}
	state, note := "ok", ""
	if err != nil {
		state, note, r = "fail", shorten(err.Error(), 200), Result{}
		if errors.Is(err, errNo) {
			note = "Du hast Nein gesagt."
		}
	}
	if !silent {
		j.hub.notify(Event{Type: "step", ID: id, Text: what, State: state, Detail: note})
		j.journal.add(logEntry{Time: time.Now(), By: map[bool]string{true: "Claude", false: "Befehl"}[byClaude(ctx)], What: what, OK: err == nil, Result: note})
	}
	return r, err
}

func (j *Jarvis) act(ctx context.Context, name string, a Args) (Result, error) {
	switch name {
	case "open_app":
		return j.openApp(a.str("name"))
	case "close_app":
		n, err := j.pc.CloseApp(a.str("name"))
		if err != nil {
			return Result{}, err
		}
		if n == 0 {
			return Result{}, fmt.Errorf("Ich finde kein offenes Fenster zu „%s“.", a.str("name"))
		}
		return Result{Text: a.str("name") + " wird geschlossen."}, nil
	case "open_url":
		if byClaude(ctx) && len(a.str("url")) > 300 { // lange Adressen könnten Daten nach draußen tragen
			if err := j.confirm(ctx, "Darf ich diese lange Adresse öffnen?", shorten(a.str("url"), 1500)); err != nil {
				return Result{}, err
			}
		}
		return j.openURL(a.str("url"))
	case "browser_search":
		return j.browserSearch(a.str("query"), a.str("site"))
	case "open_folder":
		p := j.pc.Folder(a.str("name"))
		if p == "" {
			return Result{}, fmt.Errorf("Den Ordner „%s“ kenne ich nicht.", a.str("name"))
		}
		return Result{Text: "Ordner ist offen."}, j.pc.OpenPath(p)
	case "find_files":
		return j.findFiles(ctx, a.str("query"))
	case "open_file":
		return j.openFile(a.str("path"))
	case "volume":
		return j.volume(a.str("mode"), a.num("value"))
	case "play_music":
		return j.playMusic(ctx, a.str("query"), a.str("service"))
	case "window":
		n := a.str("name")
		done := map[string]string{"minimize": "Fenster ist klein.", "maximize": "Fenster ist groß.", "restore": "Fenster ist wieder normal.", "close": "Fenster wird geschlossen.", "focus": "Ist vorne.", "left": "Fenster ist links.", "right": "Fenster ist rechts."}[a.str("command")]
		if done == "" {
			return Result{}, errors.New("Unbekannter Fensterbefehl.")
		}
		return Result{Text: done}, j.pc.Window(a.str("command"), n)
	case "keys":
		return Result{Text: "Erledigt."}, j.pc.Keys(a.str("name"))
	case "type_text":
		t := strings.Join(strings.Fields(a.str("text")), " ") // keine Zeilenumbrüche: nichts wird abgeschickt
		if t == "" {
			return Result{}, errors.New("Was soll ich schreiben?")
		}
		return Result{Text: "Geschrieben."}, j.pc.TypeText(t)
	case "brightness":
		m, v := a.str("mode"), a.num("value")
		if v <= 0 && m != "set" {
			v = 20
		}
		return Result{Text: "Helligkeit ist geändert."}, j.pc.Brightness(m, max(0, min(100, v)))
	case "media":
		switch a.str("command") {
		case "pause", "play":
			s, err := j.pc.PauseMusic(a.str("command") == "pause")
			return Result{Text: s}, err
		}
		labels := map[string]string{"play_pause": "Erledigt.", "next": "Nächster Titel.", "previous": "Vorheriger Titel."}
		l, ok := labels[a.str("command")]
		if !ok {
			return Result{}, errors.New("Unbekannter Medienbefehl.")
		}
		return Result{Text: l}, j.pc.Media(a.str("command"))
	case "power":
		return j.power(ctx, a.str("command"))
	case "timer":
		return j.startTimer(a.num("seconds"), a.str("label"))
	case "timer_list":
		return Result{Text: j.listTimers()}, nil
	case "timer_cancel":
		return Result{Text: j.cancelTimers()}, nil
	case "note_add":
		return j.addNote(a.str("text"))
	case "notes_read":
		return j.readNotes()
	case "clipboard":
		if a.str("text") == "" {
			return Result{}, errors.New("Es gibt keinen Text zum Kopieren.")
		}
		return Result{Text: "Liegt in der Zwischenablage. Mit Strg+V einfügen."}, j.pc.SetClipboard(a.str("text"))
	case "look_at_screen":
		return j.look()
	case "computer":
		return j.computer(ctx, a)
	case "list_windows":
		l := j.pc.Windows()
		if len(l) == 0 {
			return Result{Text: "Es ist nichts offen."}, nil
		}
		return Result{Text: strings.Join(l, "\n")}, nil
	case "close_apps":
		return j.closeApps(ctx, a.list("names"))
	case "list_folder":
		return j.listFolder(a.str("path"))
	case "read_file":
		return j.readFile(a.str("path"), a.num("offset"))
	case "write_file":
		return j.writeFile(ctx, a.str("path"), a.raw("content"), a.str("mode"))
	case "make_folder":
		return j.makeFolder(a.str("path"))
	case "move_files":
		return j.moveFiles(ctx, a.items("moves"), a.flag("copy"))
	case "delete_files":
		return j.deleteFiles(ctx, a.list("paths"))
	case "run_command":
		return j.runCommand(ctx, a)
	case "spotify":
		return j.spotify.do(ctx, a)
	case "remember":
		return Result{Text: "Gemerkt."}, j.memory.add(a.str("text"))
	case "forget":
		return Result{Text: "Vergessen."}, j.memory.remove(a.str("id"))
	case "plan":
		var steps []PlanStep
		for _, i := range a.items("steps") {
			steps = append(steps, PlanStep{shorten(i.str("text"), 120), i.str("state")})
		}
		j.hub.notify(Event{Type: "plan", Plan: steps})
		return Result{Text: "OK"}, nil
	case "ask_user":
		if err := j.confirm(ctx, shorten(a.str("question"), 300), strings.TrimSpace(a.raw("detail"))); err != nil {
			return Result{}, err
		}
		return Result{Text: "Der Nutzer hat Ja gesagt."}, nil
	case "show_desktop":
		return Result{Text: "Desktop ist frei."}, j.pc.ShowDesktop()
	case "pc_status":
		s, err := j.pc.Status()
		return Result{Text: s}, err
	case "weather":
		return j.weather(ctx, a.str("city"))
	}
	return Result{}, fmt.Errorf("Unbekannte Aktion %q.", name)
}

// ---- Programme ----

var appAliases = map[string][]string{
	"browser":        {"google chrome", "microsoft edge", "firefox"},
	"internet":       {"google chrome", "microsoft edge", "firefox"},
	"chrome":         {"google chrome"},
	"edge":           {"microsoft edge"},
	"rechner":        {"rechner", "calculator"},
	"taschenrechner": {"rechner", "calculator"},
	"editor":         {"editor", "notepad"},
	"notepad":        {"editor", "notepad"},
	"einstellungen":  {"einstellungen", "settings"},
	"explorer":       {"explorer", "file explorer", "datei-explorer"},
	"vscode":         {"visual studio code"},
	"vs code":        {"visual studio code"},
	"mail":           {"outlook", "mail"},
	"mails":          {"outlook", "mail"},
	"kamera":         {"kamera", "camera"},
	"uhr":            {"uhr", "clock"},
	"kalender":       {"kalender", "calendar", "outlook"},
}

func simplify(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (j *Jarvis) findApp(name string) (App, bool) {
	apps := j.pc.Apps()
	names := append(append([]string{}, appAliases[strings.ToLower(name)]...), name)
	for _, n := range names {
		q := simplify(n)
		if q == "" {
			continue
		}
		best, score := App{}, 0
		for _, a := range apps {
			s := simplify(a.Name)
			if strings.Contains(s, "uninstall") || strings.Contains(s, "deinstall") {
				continue
			}
			v := 0
			switch {
			case s == q:
				v = 10000
			case len(q) >= 3 && strings.HasPrefix(s, q):
				v = 5000 - len(s)
			case len(q) >= 3 && strings.Contains(s, q):
				v = 3000 - len(s)
			case len(q) >= 5 && levenshtein(s, q) <= len(q)/5:
				v = 1000 - len(s)
			}
			if v > score {
				best, score = a, v
			}
		}
		if score > 0 {
			return best, true
		}
	}
	if id, ok := builtin[strings.ToLower(strings.TrimSpace(name))]; ok {
		return App{strings.ToUpper(name[:1]) + name[1:], id}, true
	}
	return App{}, false
}

// builtin funktioniert auch ohne Programmliste, direkt über Windows.
var builtin = map[string]string{
	"einstellungen": "ms-settings:", "wlan": "ms-settings:network-wifi", "bluetooth": "ms-settings:bluetooth",
	"wlan einstellungen": "ms-settings:network-wifi", "bluetooth einstellungen": "ms-settings:bluetooth",
	"ton einstellungen": "ms-settings:sound", "toneinstellungen": "ms-settings:sound", "anzeigeeinstellungen": "ms-settings:display",
	"windows update": "ms-settings:windowsupdate", "papierkorb": "shell:RecycleBinFolder", "dieser pc": "shell:MyComputerFolder",
	"task manager": "taskmgr.exe", "taskmanager": "taskmgr.exe", "task-manager": "taskmgr.exe", "explorer": "explorer.exe",
	"dateien": "explorer.exe", "systemsteuerung": "control.exe", "rechner": "calc.exe", "taschenrechner": "calc.exe",
	"editor": "notepad.exe", "notepad": "notepad.exe", "paint": "mspaint.exe", "chrome": "chrome.exe", "google chrome": "chrome.exe",
	"edge": "msedge.exe", "browser": "https://www.google.com", "internet": "https://www.google.com", "firefox": "firefox.exe",
	"word": "winword.exe", "excel": "excel.exe", "powerpoint": "powerpnt.exe", "outlook": "outlook.exe",
}

func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for i := range prev {
		prev[i] = i
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for k := 1; k <= len(b); k++ {
			c := 1
			if a[i-1] == b[k-1] {
				c = 0
			}
			cur[k] = min(prev[k]+1, cur[k-1]+1, prev[k-1]+c)
		}
		prev = cur
	}
	return prev[len(b)]
}

type notFoundError struct{ name string }

func (e notFoundError) Error() string {
	return fmt.Sprintf("„%s“ finde ich auf deinem PC nicht.", e.name)
}

func (j *Jarvis) openApp(name string) (Result, error) {
	a, ok := j.findApp(name)
	if !ok {
		return Result{}, notFoundError{name}
	}
	seen, err := j.pc.OpenApp(a)
	if err != nil {
		return Result{}, fmt.Errorf("%s lässt sich nicht starten.", a.Name)
	}
	if !seen {
		return Result{Text: "Ich habe " + a.Name + " gestartet, sehe aber noch kein Fenster."}, nil
	}
	return Result{Text: a.Name + " ist offen."}, nil
}

// ---- Web ----

func (j *Jarvis) openURL(raw string) (Result, error) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return Result{}, errors.New("Ich öffne nur normale Internetadressen.")
	}
	return Result{Text: strings.TrimPrefix(u.Hostname(), "www.") + " ist offen."}, j.pc.OpenURL(u.String())
}

func (j *Jarvis) playMusic(ctx context.Context, q, service string) (Result, error) {
	if service == "youtube" {
		if q == "" {
			return Result{Text: "YouTube ist offen."}, j.pc.OpenURL("https://www.youtube.com")
		}
		// führt direkt zum ersten passenden Video, das von selbst losspielt
		return Result{Text: "Ich spiele „" + q + "“ auf YouTube."}, j.pc.OpenURL("https://duckduckgo.com/?q=" + url.QueryEscape("!ducky site:youtube.com/watch "+q))
	}
	if j.spotify.connected() {
		t, err := j.spotify.playText(ctx, q)
		if err == nil || !errors.Is(err, errFallback) {
			return Result{Text: t}, err
		}
	} else if reNewest.MatchString(q) || reFavArtist.MatchString(q) {
		return Result{}, errors.New("Dafür muss Spotify in den Einstellungen verbunden sein.")
	}
	s, err := j.pc.PlayMusic(q, service)
	return Result{Text: s}, err
}

var searchSites = map[string]string{
	"google":  "https://www.google.com/search?q=",
	"youtube": "https://www.youtube.com/results?search_query=",
	"spotify": "https://open.spotify.com/search/",
	"maps":    "https://www.google.com/maps/search/",
	"amazon":  "https://www.amazon.de/s?k=",
}

func searchURL(q, site string) string {
	if site == "spotify" || site == "maps" {
		return searchSites[site] + url.PathEscape(q)
	}
	return searchSites[site] + url.QueryEscape(q)
}

func (j *Jarvis) browserSearch(q, site string) (Result, error) {
	if q == "" {
		return Result{}, errors.New("Wonach soll ich suchen?")
	}
	if site == "" {
		site = "google"
	}
	if searchSites[site] == "" {
		return Result{}, fmt.Errorf("Die Seite %q kenne ich nicht.", site)
	}
	names := map[string]string{"google": "bei Google", "youtube": "auf YouTube", "spotify": "auf Spotify", "maps": "in Maps", "amazon": "bei Amazon"}
	return Result{Text: fmt.Sprintf("Ich suche „%s“ %s.", q, names[site])}, j.pc.OpenURL(searchURL(q, site))
}

// ---- Dateien ----

// Nur harmlose Dateitypen: keine Programme oder Skripte, auch nicht auf Claudes Wunsch.
var safeExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("pdf doc docx odt rtf txt md xls xlsx ods csv ppt pptx odp jpg jpeg png gif webp bmp heic tif tiff mp3 wav flac m4a aac ogg mp4 mov mkv avi webm wmv psd ai blend prproj aep srt epub html htm css json xml yaml yml log") {
		safeExt["."+e] = true
	}
	for _, e := range strings.Fields("py js ts go java kt c h cpp hpp cs php rb rs lua sql sh bat ps1 ini toml zip") {
		findExt["."+e] = true
	}
}

// Diese Dateien findet und liest Jarvis, startet sie aber nicht.
var findExt = map[string]bool{}

func (j *Jarvis) roots() []string {
	var out []string
	for _, n := range folderNames {
		if p := j.pc.Folder(n); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (j *Jarvis) findFiles(ctx context.Context, q string) (Result, error) {
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return Result{}, errors.New("Wie heißt die Datei ungefähr?")
	}
	type hit struct {
		path string
		mod  time.Time
	}
	var hits []hit
	deadline := time.Now().Add(4 * time.Second)
	for _, root := range j.roots() {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if time.Now().After(deadline) || ctx.Err() != nil {
				return fs.SkipAll
			}
			if err != nil {
				return nil
			}
			if d.IsDir() {
				rel, _ := filepath.Rel(root, p)
				if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || strings.Count(rel, string(filepath.Separator)) > 5) {
					return fs.SkipDir
				}
				return nil
			}
			n := strings.ToLower(d.Name())
			if e := filepath.Ext(n); !safeExt[e] && !findExt[e] {
				return nil
			}
			for _, w := range words {
				if !strings.Contains(n, w) {
					return nil
				}
			}
			if i, err := d.Info(); err == nil {
				hits = append(hits, hit{p, i.ModTime()})
			}
			return nil
		})
	}
	if len(hits) == 0 {
		return Result{}, fmt.Errorf("Ich finde keine Datei zu „%s“.", q)
	}
	sort.Slice(hits, func(a, b int) bool { return hits[a].mod.After(hits[b].mod) })
	if len(hits) > 10 {
		hits = hits[:10]
	}
	var lines []string
	for _, h := range hits {
		lines = append(lines, fmt.Sprintf("%s (%s)", h.path, h.mod.Format("02.01.2006")))
	}
	return Result{Text: strings.Join(lines, "\n")}, nil
}

func (j *Jarvis) openFile(p string) (Result, error) {
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return Result{}, errors.New("Diese Datei gibt es nicht.")
	}
	if !safeExt[strings.ToLower(filepath.Ext(real))] {
		return Result{}, errors.New("Programme und unbekannte Dateitypen öffne ich aus Sicherheitsgründen nicht.")
	}
	for _, root := range j.roots() {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if rel, err := filepath.Rel(root, real); err == nil && filepath.IsLocal(rel) {
			return Result{Text: filepath.Base(real) + " ist offen."}, j.pc.OpenPath(real)
		}
	}
	return Result{}, errors.New("Ich öffne nur Dateien aus deinen eigenen Ordnern.")
}

// ---- Ton und Energie ----

func (j *Jarvis) volume(mode string, v int) (Result, error) {
	text := ""
	switch mode {
	case "set":
		v = max(0, min(100, v))
		text = fmt.Sprintf("Lautstärke auf %d Prozent.", v)
	case "up", "down":
		if v <= 0 {
			v = 10
		}
		v = min(100, v)
		text = map[string]string{"up": "Lauter.", "down": "Leiser."}[mode]
	case "mute":
		text = "Ton umgeschaltet."
	default:
		return Result{}, errors.New("Unbekannter Lautstärke-Befehl.")
	}
	return Result{Text: text}, j.pc.Volume(mode, v)
}

func (j *Jarvis) power(ctx context.Context, cmd string) (Result, error) {
	if verb, ok := map[string]string{"shutdown": "herunterfahren", "restart": "neu starten"}[cmd]; ok {
		if err := j.confirm(ctx, "Soll ich den PC wirklich "+verb+"?", "Speichere vorher, was noch offen ist."); err != nil {
			return Result{}, err
		}
		if err := j.pc.Power(cmd); err != nil {
			return Result{}, err
		}
		return Result{Text: "Okay, in 20 Sekunden geht es los. Sag Abbrechen, wenn du es dir anders überlegst."}, nil
	}
	switch cmd {
	case "lock":
		return Result{Text: "PC ist gesperrt."}, j.pc.Power(cmd)
	case "sleep":
		// Kurz warten, damit die Antwort noch ankommt.
		time.AfterFunc(3*time.Second, func() { _ = j.pc.Power("sleep") })
		return Result{Text: "Gute Nacht. Der PC geht schlafen."}, nil
	case "cancel":
		if err := j.pc.Power(cmd); err != nil {
			return Result{Text: "Es war nichts geplant."}, nil
		}
		return Result{Text: "Abgebrochen. Der PC bleibt an."}, nil
	}
	return Result{}, errors.New("Unbekannter Energie-Befehl.")
}

// ---- Timer ----

type timerEntry struct {
	label string
	due   time.Time
	t     *time.Timer
}

func speakDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	var p []string
	add := func(n int, one, many string) {
		if n == 1 {
			p = append(p, "1 "+one)
		} else if n > 1 {
			p = append(p, fmt.Sprintf("%d %s", n, many))
		}
	}
	add(h, "Stunde", "Stunden")
	add(m, "Minute", "Minuten")
	add(s, "Sekunde", "Sekunden")
	if len(p) == 0 {
		return "0 Sekunden"
	}
	return strings.Join(p, " und ")
}

func (j *Jarvis) startTimer(sec int, label string) (Result, error) {
	if sec < 1 || sec > 7*24*3600 {
		return Result{}, errors.New("Der Timer muss zwischen einer Sekunde und sieben Tagen liegen.")
	}
	d := time.Duration(sec) * time.Second
	e := &timerEntry{label: label, due: time.Now().Add(d)}
	j.timerMu.Lock()
	j.timers = append(j.timers, e)
	e.t = time.AfterFunc(d, func() { j.fireTimer(e) })
	j.timerMu.Unlock()
	if label != "" {
		return Result{Text: fmt.Sprintf("Ich erinnere dich in %s: %s.", speakDuration(d), label)}, nil
	}
	return Result{Text: fmt.Sprintf("Timer läuft: %s.", speakDuration(d))}, nil
}

func (j *Jarvis) fireTimer(e *timerEntry) {
	j.timerMu.Lock()
	found := false
	for i, x := range j.timers {
		if x == e {
			j.timers = append(j.timers[:i], j.timers[i+1:]...)
			found = true
			break
		}
	}
	j.timerMu.Unlock()
	if !found {
		return
	}
	msg := "Dein Timer ist abgelaufen."
	if e.label != "" {
		msg = "Erinnerung: " + e.label
	}
	j.hub.alarm(msg)
}

func (j *Jarvis) listTimers() string {
	j.timerMu.Lock()
	defer j.timerMu.Unlock()
	if len(j.timers) == 0 {
		return "Es läuft kein Timer."
	}
	var p []string
	for _, e := range j.timers {
		s := "Noch " + speakDuration(time.Until(e.due))
		if e.label != "" {
			s += " bis: " + e.label
		}
		p = append(p, s+".")
	}
	return strings.Join(p, " ")
}

func (j *Jarvis) cancelTimers() string {
	j.timerMu.Lock()
	defer j.timerMu.Unlock()
	if len(j.timers) == 0 {
		return "Es läuft kein Timer."
	}
	for _, e := range j.timers {
		e.t.Stop()
	}
	j.timers = nil
	return "Alle Timer sind gestoppt."
}

// ---- Notizen ----

func (j *Jarvis) notesPath() string {
	return filepath.Join(j.pc.Folder("dokumente"), "Jarvis-Notizen.txt")
}

func (j *Jarvis) addNote(text string) (Result, error) {
	if text == "" {
		return Result{}, errors.New("Was soll ich notieren?")
	}
	f, err := os.OpenFile(j.notesPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	text = strings.Join(strings.Fields(text), " ")
	if _, err := fmt.Fprintf(f, "%s  %s\r\n", time.Now().Format("02.01.2006 15:04"), text); err != nil {
		return Result{}, err
	}
	return Result{Text: "Notiert: " + text}, nil
}

func (j *Jarvis) readNotes() (Result, error) {
	b, err := os.ReadFile(j.notesPath())
	if os.IsNotExist(err) || err == nil && strings.TrimSpace(string(b)) == "" {
		return Result{Text: "Du hast noch keine Notizen."}, nil
	}
	if err != nil {
		return Result{}, err
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n")
	if len(lines) > 10 {
		lines = lines[len(lines)-10:]
	}
	return Result{Text: "Deine letzten Notizen:\n" + strings.Join(lines, "\n")}, nil
}

// ---- Wetter (open-meteo.com, kostenlos und ohne Konto) ----

var (
	geoURL     = "https://geocoding-api.open-meteo.com/v1/search"
	weatherURL = "https://api.open-meteo.com/v1/forecast"
)

func getJSON(ctx context.Context, u string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func weatherWord(code int) string {
	switch {
	case code == 0:
		return "klar"
	case code <= 2:
		return "leicht bewölkt"
	case code == 3:
		return "bedeckt"
	case code <= 48:
		return "neblig"
	case code <= 57:
		return "Nieselregen"
	case code <= 67:
		return "Regen"
	case code <= 77:
		return "Schnee"
	case code <= 82:
		return "Regenschauer"
	case code <= 86:
		return "Schneeschauer"
	}
	return "Gewitter"
}

func (j *Jarvis) weather(ctx context.Context, city string) (Result, error) {
	if city == "" {
		city = j.cfg.View().City
	}
	if city == "" {
		return Result{}, errors.New("Für welche Stadt? Du kannst deine Stadt in den Einstellungen speichern.")
	}
	var geo struct {
		Results []struct {
			Name                string
			Latitude, Longitude float64
		}
	}
	unreachable := errors.New("Der Wetterdienst antwortet gerade nicht.")
	if getJSON(ctx, geoURL+"?count=1&language=de&name="+url.QueryEscape(city), &geo) != nil {
		return Result{}, unreachable
	}
	if len(geo.Results) == 0 {
		return Result{}, fmt.Errorf("Die Stadt „%s“ finde ich nicht.", city)
	}
	g := geo.Results[0]
	var w struct {
		Current struct {
			T    float64 `json:"temperature_2m"`
			Code int     `json:"weather_code"`
		}
		Daily struct {
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []float64 `json:"precipitation_probability_max"`
			Code []int     `json:"weather_code"`
		}
	}
	u := fmt.Sprintf("%s?latitude=%f&longitude=%f&current=temperature_2m,weather_code&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max&timezone=auto&forecast_days=2", weatherURL, g.Latitude, g.Longitude)
	if getJSON(ctx, u, &w) != nil {
		return Result{}, unreachable
	}
	s := fmt.Sprintf("In %s sind es %.0f Grad, %s.", g.Name, w.Current.T, weatherWord(w.Current.Code))
	if d := w.Daily; len(d.Max) > 1 && len(d.Min) > 1 && len(d.Rain) > 1 && len(d.Code) > 1 {
		s += fmt.Sprintf(" Heute bis %.0f Grad, Regenrisiko %.0f Prozent. Morgen %.0f bis %.0f Grad, %s.", d.Max[0], d.Rain[0], d.Min[1], d.Max[1], weatherWord(d.Code[1]))
	}
	return Result{Text: s}, nil
}

// ---- mehrere Programme, Befehle ----

func (j *Jarvis) closeApps(ctx context.Context, names []string) (Result, error) {
	if len(names) == 0 {
		return Result{}, errors.New("Welche Programme soll ich schließen?")
	}
	if err := j.confirm(ctx, "Darf ich diese Programme schließen?", strings.Join(names, "\n")); err != nil {
		return Result{}, err
	}
	var out []string
	for _, n := range names {
		k, err := j.pc.CloseApp(n)
		switch {
		case err != nil:
			out = append(out, n+": "+err.Error())
		case k == 0:
			out = append(out, n+": war nicht offen")
		default:
			out = append(out, n+": wird geschlossen, fragt bei ungespeicherten Dateien selbst nach")
		}
	}
	return Result{Text: strings.Join(out, "\n")}, nil
}

func (j *Jarvis) runCommand(ctx context.Context, a Args) (Result, error) {
	cmd := strings.TrimSpace(a.raw("command"))
	if cmd == "" {
		return Result{}, errors.New("Es fehlt der Befehl.")
	}
	dir := j.pc.Folder("dokumente")
	if d := a.str("folder"); d != "" {
		p, err := j.place(d)
		if err != nil {
			return Result{}, err
		}
		dir = p
	}
	// Der Nutzer sieht den ganzen Befehl, nie nur eine Beschreibung davon.
	detail := cmd + "\n\nOrdner: " + dir
	if why := shorten(a.str("reason"), 200); why != "" {
		detail += "\nWozu: " + why
	}
	if err := j.confirm(ctx, "Darf ich diesen Befehl auf deinem PC ausführen?", detail); err != nil {
		return Result{}, err
	}
	sec := a.num("timeout")
	if sec <= 0 {
		sec = 120
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(min(sec, 900))*time.Second)
	defer cancel()
	out, err := j.pc.Command(ctx, cmd, dir)
	if r := []rune(out); len(r) > 20000 {
		out = string(r[:6000]) + "\n[… gekürzt …]\n" + string(r[len(r)-14000:])
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out += "\n[Nach Zeitablauf beendet]"
	} else if err != nil {
		out += "\n[Fehler: " + err.Error() + "]"
	}
	return Result{Text: orElse(strings.TrimSpace(out), "Fertig, ohne Ausgabe.")}, nil
}
