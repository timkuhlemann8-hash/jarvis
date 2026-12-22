//go:build !windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	return &Jarvis{cfg: cfg, pc: d, hub: &Hub{clients: map[chan Event]bool{}}}, d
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

func TestShutdownNeedsYes(t *testing.T) {
	ctx := context.Background()
	j, d := testJarvis(t)
	if r := j.Handle(ctx, "fahr den PC runter"); !r.Ask || len(d.log) != 0 {
		t.Fatal(r, d.log)
	}
	if j.Handle(ctx, "Nein"); len(d.log) != 0 {
		t.Fatal(d.log)
	}
	if j.Handle(ctx, "Ja"); len(d.log) != 0 {
		t.Fatal("Ja ohne Frage:", d.log)
	}
	j.Handle(ctx, "PC herunterfahren")
	j.Handle(ctx, "wie spät ist es")
	if j.Handle(ctx, "ja"); len(d.log) != 0 {
		t.Fatal("veraltete Frage:", d.log)
	}
	j.Handle(ctx, "PC herunterfahren")
	j.pending.expires = time.Now().Add(-time.Second)
	if j.Handle(ctx, "ja"); len(d.log) != 0 {
		t.Fatal("abgelaufen:", d.log)
	}
	j.Handle(ctx, "PC neu starten")
	if j.Handle(ctx, "Ja, bitte."); strings.Join(d.log, "") != "power restart" {
		t.Fatal(d.log)
	}
}

func TestOpenFileLimits(t *testing.T) {
	j, d := testJarvis(t)
	ctx := context.Background()
	outside := t.TempDir()
	write := func(p string) string { os.WriteFile(p, []byte("x"), 0o600); return p }
	ok := write(filepath.Join(d.home, "Rechnung Mai.pdf"))
	exe := write(filepath.Join(d.home, "virus.exe"))
	out := write(filepath.Join(outside, "geheim.pdf"))
	link := filepath.Join(d.home, "link.pdf")
	os.Symlink(exe, link)
	for _, p := range []string{exe, out, link, filepath.Join(d.home, "..", filepath.Base(outside), "geheim.pdf"), "nix.pdf"} {
		if _, err := j.Do(ctx, "open_file", Args{"path": p}); err == nil {
			t.Error("geöffnet:", p)
		}
	}
	if _, err := j.Do(ctx, "open_file", Args{"path": ok}); err != nil {
		t.Error(err)
	}
	if r, err := j.Do(ctx, "find_files", Args{"query": "rechnung mai"}); err != nil || !strings.Contains(r.Text, ok) {
		t.Error(r, err)
	}
	for _, u := range []string{"file:///C:/x.exe", "javascript:alert(1)", "ms-settings:display", "https://"} {
		if _, err := j.Do(ctx, "open_url", Args{"url": u}); err == nil {
			t.Error("geöffnet:", u)
		}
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
	if err := j.cfg.SetKey("sk-ant-test"); err != nil || j.cfg.Key() != "sk-ant-test" {
		t.Fatal(err)
	}
	c2, err := loadConfig(filepath.Dir(j.cfg.path))
	if err != nil || c2.LocalToken != j.cfg.LocalToken || c2.Key() != "sk-ant-test" {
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

func TestClaudeLoop(t *testing.T) {
	var bodies []map[string]any
	status := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		if status != 200 {
			w.WriteHeader(status)
			io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid"}}`)
			return
		}
		content, stop := `[{"type":"text","text":"Läuft, Sir."}]`, "end_turn"
		switch len(bodies) {
		case 1:
			stop = "tool_use"
			content = `[{"type":"thinking","thinking":"","signature":"sig"},{"type":"tool_use","id":"a","name":"open_app","input":{"name":"Spotify"}},{"type":"tool_use","id":"b","name":"volume","input":{"mode":"set","value":20}},{"type":"tool_use","id":"c","name":"power","input":{"command":"shutdown"}},{"type":"tool_use","id":"d","name":"screenshot","input":{}},{"type":"tool_use","id":"e","name":"open_file","input":{"path":"/etc/passwd"}}]`
		}
		fmt.Fprintf(w, `{"id":"m","type":"message","role":"assistant","model":"x","content":%s,"stop_reason":%q,"usage":{"input_tokens":1,"output_tokens":1}}`, content, stop)
	}))
	defer s.Close()
	t.Setenv("ANTHROPIC_BASE_URL", s.URL)
	j, d := testJarvis(t)
	j.cfg.SetKey("sk-ant-test")
	r := j.Handle(context.Background(), "Mach es mir gemütlich zum Lernen")
	if r.Text != "Läuft, Sir." || !r.Ask || r.Image == nil {
		t.Fatalf("%+v", r)
	}
	if got := strings.Join(d.log, "|"); got != "app spotify|volume set 20|screenshot" {
		t.Fatal(got)
	}
	msgs := bodies[1]["messages"].([]any)
	res := msgs[2].(map[string]any)["content"].([]any)
	if len(res) != 5 || res[4].(map[string]any)["is_error"] != true {
		t.Fatalf("%v", res)
	}
	th := msgs[1].(map[string]any)["content"].([]any)[0].(map[string]any)
	if th["signature"] != "sig" {
		t.Fatal("Denkblock verändert", th)
	}
	if bodies[0]["fallbacks"] != "default" || bodies[0]["model"] != "claude-opus-5-6" {
		t.Fatal(bodies[0]["fallbacks"], bodies[0]["model"])
	}
	j.Handle(context.Background(), "nein")
	j.Handle(context.Background(), "leiser")
	j.Handle(context.Background(), "Und was läuft da gerade?")
	last := bodies[len(bodies)-1]["messages"].([]any)
	if len(last) != 5 || !strings.Contains(fmt.Sprint(last[4]), "leiser") {
		t.Fatalf("Verlauf: %v", last)
	}
	status = 401
	if r := j.Handle(context.Background(), "Erzähl was"); !strings.Contains(r.Text, "Schlüssel wird nicht angenommen") {
		t.Fatal(r.Text)
	}
}

func TestServerAccess(t *testing.T) {
	j, _ := testJarvis(t)
	h := (&Server{j: j, upd: &updater{}}).handler()
	for tok, want := range map[string]int{"": 401, "falsch": 401, j.cfg.View().LocalToken: 200} {
		r := httptest.NewRequest("POST", "/api/say", strings.NewReader(`{"text":"leiser"}`))
		r.Header.Set("X-Jarvis-Token", tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%q: %d", tok, w.Code)
		}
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
