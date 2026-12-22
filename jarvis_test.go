//go:build !windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) { log.SetOutput(io.Discard); os.Exit(m.Run()) }

func testJarvis(t *testing.T) (*Jarvis, *fakeDesktop) {
	t.Helper()
	cfg, err := loadConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDesktop{home: t.TempDir()}
	return newJarvis(cfg, d, &Hub{clients: map[chan Event]bool{}}), d
}

func TestLocalCommands(t *testing.T) {
	for in, want := range map[string]string{
		"Öffne Spotify.": "app spotify",
		"Hey Jarvis, kannst du mir bitte Chrome öffnen?": "app chrome",
		"Jarvis öffne den Browser":                       "app chrome",
		"mach mal Steam auf":                             "app steam",
		"starte Blender":                                 "app blender",
		"öffne Spotifi":                                  "app spotify",
		"öffne YouTube":                                  "url https://www.youtube.com",
		"öffne heise.de":                                 "url https://heise.de",
		"öffne den Downloads Ordner":                     "path HOME",
		"öffne Word und Excel":                           "app word|app excel",
		"öffne Spotify und mach lauter":                  "app spotify|volume up 10",
		"schließ Chrome":                                 "close chrome",
		"mach Word zu":                                   "close word",
		"Lautstärke auf 30 Prozent":                      "volume set 30",
		"mach die Musik viel lauter":                     "volume up 30",
		"leiser":                                         "volume down 10",
		"stumm":                                          "volume mute 0",
		"nächstes Lied":                                  "media next",
		"such nach Romeo und Julia":                      "url https://www.google.com/search?q=Romeo+und+Julia",
		"navigiere nach Köln":                            "url https://www.google.com/maps/search/K%C3%B6ln",
		"sperr den PC":                                   "power lock",
		"Zeig den Bildschirm":                            "screenshot",
		"zeig den Desktop":                               "desktop",
		"mach einen Screenshot":                          "screenshot",
		"wie gehts meinem PC":                            "status",
	} {
		j, d := testJarvis(t)
		r := j.Handle(context.Background(), in)
		got := strings.ReplaceAll(strings.Join(d.log, "|"), d.home, "HOME")
		if got != want {
			t.Errorf("%q: %q statt %q (Antwort: %s)", in, got, want, r.Text)
		}
	}
}

func TestNotUnderstoodDoesNothing(t *testing.T) {
	for _, in := range []string{"erzähl mir einen Witz", "hör mir zu", "mach das Licht an", "wie komme ich zu dir", "ich habe den PC aus dem Fenster geworfen", "", "Jarvis"} {
		j, d := testJarvis(t)
		j.Handle(context.Background(), in)
		if len(d.log) > 0 {
			t.Errorf("%q löst %v aus", in, d.log)
		}
	}
}

func TestDurations(t *testing.T) {
	for in, want := range map[string]int{"stell einen Timer auf 10 Minuten": 600, "Timer 90 Sekunden": 90, "Timer für eine Stunde und 5 Minuten": 3900,
		"5 Minuten Timer": 300, "Wecker in einer halben Stunde": 0, "erinnere mich in zwei Stunden an die Pizza": 7200, "Timer 1,5 Stunden": 5400} {
		j, _ := testJarvis(t)
		calls := j.parseLocal(in)
		got := 0
		if len(calls) == 1 && calls[0].Name == "timer" {
			got = calls[0].Args.num("seconds")
		}
		if want == 0 {
			t.Logf("%q -> %d", in, got)
		} else if got != want {
			t.Errorf("%q: %d statt %d", in, got, want)
		}
	}
	j, _ := testJarvis(t)
	if c := j.parseLocal("erinnere mich in 5 minuten an die Pizza"); c[0].Args.str("label") != "Pizza" {
		t.Errorf("%+v", c)
	}
}

// answerNext beantwortet die nächste Rückfrage, wie es das Fenster täte.
func answerNext(t *testing.T, j *Jarvis, yes bool) *question {
	t.Helper()
	for range 300 {
		if q := j.openQuestion(); q != nil {
			j.answer(q.ID, yes)
			for j.openQuestion() == q {
				time.Sleep(time.Millisecond)
			}
			return q
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("keine Rückfrage")
	return &question{}
}

func TestShutdownNeedsYes(t *testing.T) {
	ctx := context.Background()
	j, d := testJarvis(t)
	say := func(cmd, answer string) Reply {
		out := make(chan Reply, 1)
		go func() { out <- j.Handle(ctx, cmd) }()
		for j.openQuestion() == nil {
			time.Sleep(time.Millisecond)
		}
		if j.answer("falsch", true) {
			t.Error("falsche Kennung angenommen")
		}
		if r := j.Handle(ctx, "wie spät ist es"); !r.Ask || j.openQuestion() == nil {
			t.Error("Frage verloren", r)
		}
		j.Handle(ctx, answer)
		return <-out
	}
	if r := say("fahr den PC runter", "Nein"); len(d.log) != 0 || !strings.Contains(r.Text, "lasse ich") {
		t.Fatal(r, d.log)
	}
	if j.Handle(ctx, "Ja"); len(d.log) != 0 {
		t.Fatal("Ja ohne Frage:", d.log)
	}
	if say("PC neu starten", "Ja, bitte."); strings.Join(d.log, "") != "power restart" {
		t.Fatal(d.log)
	}
}

func TestEveryActionHasARight(t *testing.T) {
	for n, id := range toolRight {
		if id != "" && findRight(id) == nil {
			t.Error("Bereich fehlt:", n, id)
		}
		if describe(n, Args{}) == n {
			t.Error("ohne Beschreibung:", n)
		}
	}
	j, d := testJarvis(t)
	if _, err := j.Do(context.Background(), "format_disk", nil); err == nil || len(d.log) > 0 {
		t.Error("Unbekanntes ausgeführt")
	}
}

func TestRights(t *testing.T) {
	ctx := context.Background()
	j, d := testJarvis(t)
	set := func(f func(*Config)) { j.cfg.Update(f) }
	set(func(c *Config) { c.ControlOff = true })
	for _, in := range []string{"öffne Spotify", "lauter", "spiel Musik", "zeig den Bildschirm", "sperr den PC", "such nach Katzen"} {
		if j.Handle(ctx, in); len(d.log) > 0 {
			t.Fatal("trotz ausgeschalteter Steuerung:", in, d.log)
		}
	}
	if r := j.Handle(ctx, "Timer 10 Minuten"); !strings.Contains(r.Text, "Timer läuft") {
		t.Error(r.Text)
	}
	set(func(c *Config) {
		c.ControlOff = false
		c.Rights = map[string]string{"apps": ask, "music": off, "write": allow}
	})
	if j.cfg.View().level("write") != ask {
		t.Error("Sortieren darf nie ohne Rückfrage gehen")
	}
	if r := j.Handle(ctx, "spiel Musik"); len(d.log) > 0 || !strings.Contains(r.Text, "ausgeschaltet") {
		t.Error(r, d.log)
	}
	go answerNext(t, j, false)
	if j.Handle(ctx, "öffne Spotify"); len(d.log) > 0 {
		t.Error("trotz Nein:", d.log)
	}
	go answerNext(t, j, true)
	if j.Handle(ctx, "öffne Spotify"); strings.Join(d.log, "") != "app spotify" {
		t.Error(d.log)
	}
	l := j.journal.recent()
	if n := len(l); n < 9 || !l[n-1].OK || l[n-1].What != "Öffne Spotify" || l[n-2].OK {
		t.Errorf("Protokoll: %+v", l)
	}
	if again := openJournal(filepath.Dir(j.cfg.path)).recent(); len(again) != len(l) {
		t.Error("Protokoll nicht gespeichert", len(again))
	}
}

func TestStop(t *testing.T) {
	j, _ := testJarvis(t)
	out := make(chan Reply, 1)
	go func() { out <- j.Handle(context.Background(), "PC herunterfahren") }()
	for j.openQuestion() == nil {
		time.Sleep(time.Millisecond)
	}
	if !j.busy() || !j.Stop() {
		t.Fatal("läuft nicht")
	}
	if r := <-out; r.Text != "Abgebrochen." || j.Stop() {
		t.Fatal(r)
	}
}

func TestOpenFileLimits(t *testing.T) {
	j, d := testJarvis(t)
	ctx := context.Background()
	outside := filepath.Join(t.TempDir(), "geheim.pdf")
	os.WriteFile(outside, []byte("x"), 0o600)
	os.WriteFile(filepath.Join(d.home, "virus.exe"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(d.home, "makro.ps1"), []byte("x"), 0o600)
	os.Symlink(outside, filepath.Join(d.home, "geheim.pdf"))
	ok := filepath.Join(d.home, "Rechnung Mai.pdf")
	os.WriteFile(ok, []byte("x"), 0o600)
	for _, in := range []string{"öffne die Datei virus", "öffne die Datei makro", "öffne die Datei geheim", "öffne die Datei gibtsnicht"} {
		if r := j.Handle(ctx, in); len(d.log) > 0 {
			t.Error(in, d.log, r.Text)
		}
	}
	if r := j.Handle(ctx, "Such die Datei Rechnung Mai"); !strings.Contains(r.Text, "Rechnung Mai.pdf") || !strings.Contains(r.More, ok) || len(d.log) > 0 {
		t.Error(r)
	}
	if j.Handle(ctx, "Öffne die PDF Rechnung"); strings.Join(d.log, "") != "path "+ok {
		t.Error(d.log)
	}
	for _, u := range []string{"file:///C:/x.exe", "javascript:alert(1)", "ms-settings:display", "https://"} {
		if _, err := j.Do(ctx, "open_url", Args{"url": u}); err == nil {
			t.Error("geöffnet:", u)
		}
	}
}

func TestGaming(t *testing.T) {
	for yes, want := range map[bool]string{true: "close chrome|app steam|play gaming", false: "app steam|play gaming"} {
		j, d := testJarvis(t)
		asked := make(chan *question, 1)
		go func() { asked <- answerNext(t, j, yes) }()
		r := j.Handle(context.Background(), "Bereite meinen PC für einen Gaming-Abend vor")
		if q := <-asked; q.Detail != "Neuer Tab" { // Spotify bleibt offen
			t.Error(q)
		}
		if got := strings.Join(d.log, "|"); got != want || !strings.Contains(r.Text, "Viel Spaß") {
			t.Errorf("%v: %q (%s)", yes, got, r.Text)
		}
	}
	j, d := testJarvis(t)
	j.cfg.Update(func(c *Config) { c.ControlOff = true })
	if j.Handle(context.Background(), "Gaming-Modus an"); len(d.log) > 0 {
		t.Error("trotz ausgeschalteter Steuerung", d.log)
	}
}

func TestTidy(t *testing.T) {
	j, d := testJarvis(t)
	ctx := context.Background()
	files := func() string {
		var out []string
		filepath.WalkDir(d.home, func(p string, e os.DirEntry, _ error) error {
			if !e.IsDir() {
				b, _ := os.ReadFile(p)
				rel, _ := filepath.Rel(d.home, p)
				out = append(out, rel+"="+string(b))
			}
			return nil
		})
		return strings.Join(out, " ")
	}
	os.Mkdir(filepath.Join(d.home, "Bilder"), 0o755)
	os.Mkdir(filepath.Join(d.home, "Projekt"), 0o755)
	for n, c := range map[string]string{"a.JPG": "1", "b.pdf": "2", "Bilder/c.png": "alt", "c.png": "neu", "x.crdownload": "3", "Projekt/d.pdf": "4", "setup.exe": "5"} {
		os.WriteFile(filepath.Join(d.home, n), []byte(c), 0o600)
	}
	before := files()
	go answerNext(t, j, false)
	if j.Handle(ctx, "Räum meine Downloads auf"); files() != before {
		t.Fatal("trotz Nein:", files())
	}
	go answerNext(t, j, true)
	r := j.Handle(ctx, "Kannst du bitte meine Downloads aufräumen?")
	if want := "Bilder/a.JPG=1 Bilder/c.png=alt Dokumente/b.pdf=2 Programme/setup.exe=5 Projekt/d.pdf=4 c.png=neu x.crdownload=3"; files() != want || !strings.Contains(r.Text, "3 Dateien") {
		t.Errorf("%s\n%s", files(), r.Text)
	}
	if r := j.Handle(ctx, "sortiere den Desktop"); r.Text != "Da ist nichts zu sortieren." {
		t.Error(r.Text)
	}
}

// Alte Zugangsdaten aus Version 3.0 verschwinden beim ersten Start.
func TestOldKeysAreDeleted(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	os.WriteFile(p, []byte(`{"local_token":"t","claude_key":"geheim","spotify_login":"geheim","spotify_client_id":"x","name":"Alex","wake":true}`), 0o600)
	c, err := loadConfig(dir)
	b, _ := os.ReadFile(p)
	if err != nil || strings.Contains(string(b), "geheim") || strings.Contains(string(b), "claude") || c.Name != "Alex" || !c.Wake || c.LocalToken != "t" {
		t.Fatal(string(b), err)
	}
}

func TestTimerNotesConfig(t *testing.T) {
	j, _ := testJarvis(t)
	ctx := context.Background()
	opened := make(chan bool, 1)
	j.hub.onEmpty = func() { opened <- true }
	j.Do(ctx, "timer", Args{"seconds": 1, "label": "Pizza"})
	select {
	case <-opened:
	case <-time.After(3 * time.Second):
		t.Fatal("kein Alarm")
	}
	if e := <-j.hub.add(); e.Text != "Erinnerung: Pizza" {
		t.Fatal(e)
	}
	j.Handle(ctx, "Notiz: Milch kaufen")
	if r := j.Handle(ctx, "zeig meine Notizen"); !strings.Contains(r.Text, "Milch kaufen") {
		t.Fatal(r.Text)
	}
	j.cfg.Update(func(c *Config) { c.City = "Köln" })
	c2, err := loadConfig(filepath.Dir(j.cfg.path))
	if err != nil || c2.LocalToken != j.cfg.LocalToken || c2.City != "Köln" {
		t.Fatal("Einstellungen nicht gespeichert", err)
	}
}

func TestWeather(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/geo" {
			io.WriteString(w, `{"results":[{"name":"Köln","latitude":50.9,"longitude":6.9}]}`)
			return
		}
		io.WriteString(w, `{"current":{"temperature_2m":4.4,"weather_code":61},"daily":{"weather_code":[61,3],"temperature_2m_max":[6,8],"temperature_2m_min":[1,2],"precipitation_probability_max":[80,10]}}`)
	}))
	defer s.Close()
	geoURL, weatherURL = s.URL+"/geo", s.URL+"/w"
	j, _ := testJarvis(t)
	want := "In Köln sind es 4 Grad, Regen. Heute bis 6 Grad, Regenrisiko 80 Prozent. Morgen 2 bis 8 Grad, bedeckt."
	if r := j.Handle(context.Background(), "Wie ist das Wetter in Köln?"); r.Text != want {
		t.Error(r.Text)
	}
}

func TestServerAccess(t *testing.T) {
	j, d := testJarvis(t)
	h := (&Server{j: j, upd: &updater{}}).handler()
	call := func(method, path, body, tok string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Jarvis-Token", tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	tok := j.cfg.View().LocalToken
	for _, p := range []string{"POST /api/say", "GET /api/reply", "POST /api/stop", "POST /api/confirm", "GET /api/stats", "GET /api/log", "GET /api/settings", "POST /api/settings", "GET /api/events", "POST /api/quit", "POST /api/update"} {
		m, path, _ := strings.Cut(p, " ")
		for _, bad := range []string{"", "falsch"} {
			if w := call(m, path, `{"text":"leiser"}`, bad); w.Code != 401 {
				t.Errorf("%s ohne Schlüssel: %d", p, w.Code)
			}
		}
	}
	var id struct{ ID string }
	json.Unmarshal(call("POST", "/api/say", `{"text":"leiser"}`, tok).Body.Bytes(), &id)
	if w := call("GET", "/api/reply?id="+id.ID, "", tok); !strings.Contains(w.Body.String(), "Leiser.") || strings.Join(d.log, "") != "volume down 10" {
		t.Error(w.Body.String(), d.log)
	}
	call("POST", "/api/settings", `{"control":false,"rights":{"write":"erlaubt","apps":"aus","quatsch":"aus"},"wake":true}`, tok)
	if v := j.cfg.View(); !v.ControlOff || len(v.Rights) != 1 || v.level("apps") != off || !v.Wake {
		t.Errorf("%+v", v)
	}
}

func TestNaturalSentences(t *testing.T) {
	const h = "app spotify|play"
	for in, want := range map[string]string{
		"Öffne Spotify und spiel Musik":                                       h,
		"Öffne Spotify und spiele Musik ab":                                   h,
		"Hey Jarvis, kannst du bitte mal Spotify öffnen und Musik abspielen?": h,
		"öffne Spotify, spiel Musik":                                          h,
		"öffne Spotify und spiele Daft Punk":                                  h + " Daft Punk",
		"mach Spotify auf und mach Musik an":                                  h,
		"Ich möchte, dass du Spotify öffnest und Musik spielst":               h,
		"mach mal Spotify an und spiel irgendwas":                             h,
		"spiel Musik":                                "play",
		"spiel mal was":                              "play",
		"mach Musik an":                              "play",
		"Musik an":                                   "play",
		"ich will Musik hören":                       "play",
		"spiel Musik auf Spotify":                    "play",
		"spiel Musik von Drake":                      "play Drake",
		"spiel One More Time von Daft Punk":          "play One More Time von Daft Punk",
		"spiel das Lied Blinding Lights auf Spotify": "play Blinding Lights",
		"spiel Die Ärzte":                            "play Die Ärzte",
		"spiel meine Lieblingssongs":                 "play liked",
		"spiel Romeo und Julia":                      "play Romeo und Julia",
		"spiel Steam":                                "app steam",
		"spiel Daft Punk auf YouTube":                "url https://duckduckgo.com/?q=%21ducky+site%3Ayoutube.com%2Fwatch+Daft+Punk",
		"Pause":                                      "pause",
		"mach die Musik aus":                         "pause",
		"stopp":                                      "pause",
		"weiter":                                     "resume",
		"nächstes Lied":                              "media next",
		"ich möchte dass du Spotify öffnest":         "app spotify",
		"kannst du Spotify aufmachen":                "app spotify",
		"mach Spotify an":                            "app spotify",
		"kannst du mir mal schnell Google Chrome starten": "app chrome",
		"geh mal auf YouTube":                             "url https://www.youtube.com",
		"öffne die Einstellungen":                         "app ms-settings:",
		"öffne den Papierkorb":                            "app shell:RecycleBinFolder",
		"öffne den Task-Manager":                          "app taskmgr.exe",
		"mach WLAN Einstellungen auf":                     "app ms-settings:network-wifi",
		"minimiere das Fenster":                           "window minimize",
		"mach das Fenster groß":                           "window maximize",
		"mach Spotify klein":                              "window minimize spotify",
		"schließ das Fenster":                             "window close",
		"mach Chrome zu":                                  "close chrome",
		"kannst du Chrome schließen":                      "close chrome",
		"schieb das Fenster nach links":                   "window left",
		"wechsel zu Chrome":                               "window focus chrome",
		"neuer Tab":                                       "keys new_tab",
		"tab schließen":                                   "keys close_tab",
		"scroll runter":                                   "keys page_down",
		"kopieren":                                        "keys copy",
		"schreib Hallo Welt":                              "type Hallo Welt",
		"mach den Bildschirm dunkler":                     "bright down 20",
		"Helligkeit auf 50 Prozent":                       "bright set 50",
		"kannst du die Musik etwas lauter machen":         "volume up 10",
		"mach lauter":                                     "volume up 10",
	} {
		j, d := testJarvis(t)
		r := j.Handle(context.Background(), in)
		if got := strings.Join(d.log, "|"); got != want {
			t.Errorf("%-60q\n     ist: %q\n    soll: %q (%.70s)", in, got, want, r.Text)
		}
	}
}

func TestGuessStaysHarmless(t *testing.T) {
	for _, in := range []string{"öffne bloß nicht Spotify", "spiel keine Musik", "ich finde Chrome doof", "mach das Licht an", "wie wird das Wetter auf dem Mars wohl so",
		"mein Rechner ist langsam", "erzähl mir was über Musik", "warum ist Spotify so teuer", "lösch alle meine Dateien"} {
		j, d := testJarvis(t)
		j.Handle(context.Background(), in)
		if len(d.log) > 0 {
			t.Errorf("%q löst %v aus", in, d.log)
		}
	}
}

func TestUpdate(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "Jarvis.exe")
	os.WriteFile(exe, []byte("alt"), 0o755)
	good := append([]byte("MZ"), make([]byte, 1<<17)...)
	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	var ver, hash string
	var file []byte
	loads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case ver == "":
			http.NotFound(w, r)
		case r.URL.Path == "/latest/download/version.json":
			json.NewEncoder(w).Encode(release{ver, hash})
		case r.URL.Path == "/download/v"+ver+"/Jarvis.exe":
			loads++
			w.Write(file)
		default:
			t.Error("unerwartet:", r.URL.Path)
		}
	}))
	defer srv.Close()
	var found, probed, started string
	var startErr error
	quiet := false
	u := &updater{feed: srv.URL, exe: exe, found: func(v string) { found = v },
		probe: func(string) (string, error) { return probed, nil },
		start: func(e string, q bool) error { started, quiet = e, q; return startErr }}
	none := func(why string) {
		t.Helper()
		if found != "" || loads != 0 && file == nil || u.apply(true) == nil {
			t.Fatal(why, found)
		}
		if b, _ := os.ReadFile(exe); string(b) != "alt" {
			t.Fatal(why, "altes Programm verloren")
		}
	}
	if u.check().OK {
		t.Fatal("fehlendes Projekt nicht gemeldet")
	}
	none("nicht gefunden")
	for _, v := range []string{version, "1.0.0"} {
		if ver = v; !u.check().OK {
			t.Fatal(v)
		}
		none("gleiche oder alte Version")
	}
	if ver = "99.0/../x"; u.check().OK {
		t.Fatal("seltsame Version")
	}
	none("seltsame Version")
	ver, file, hash = "99.0", good, sum([]byte("anders"))
	if u.check().OK {
		t.Fatal("falsche Prüfsumme")
	}
	none("falsche Prüfsumme")
	file = []byte("MZ kurz")
	hash = sum(file)
	if u.check().OK {
		t.Fatal("zu kurze Datei")
	}
	none("zu kurze Datei")

	file, hash, loads = good, sum(good), 0
	if u.check(); found != "99.0" || !u.check().OK || loads != 1 {
		t.Fatal("nicht genau einmal geladen", found, loads)
	}
	found, probed = "", "98"
	none("Probelauf nennt falsche Version")
	probed, startErr = "99.0", errors.New("startet nicht")
	none("Start fehlgeschlagen")
	startErr = nil
	if err := u.apply(true); err != nil || started != exe || !quiet {
		t.Fatal(err, started, quiet)
	}
	if b, _ := os.ReadFile(exe); len(b) != len(good) {
		t.Fatal("nicht ersetzt")
	}
	if !newer("2.0.10", "2.0.9") || newer("2.0", "2.0.0") || newer("1.9", "2.0") {
		t.Fatal("Versionsvergleich")
	}
}

func TestIdle(t *testing.T) {
	j := &Jarvis{lastUsed: time.Now()}
	if j.idle() {
		t.Fatal("gerade benutzt")
	}
	j.lastUsed = time.Now().Add(-quietFor - time.Second)
	if !j.idle() {
		t.Fatal("sollte frei sein")
	}
	j.timers = []*timerEntry{{}}
	if j.idle() {
		t.Fatal("Timer läuft")
	}
	j.timers = nil
	j.mu.Lock()
	if j.idle() {
		t.Fatal("Befehl läuft")
	}
}
