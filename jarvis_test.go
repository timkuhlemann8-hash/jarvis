//go:build !windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestEveryToolHasARight(t *testing.T) {
	for _, tl := range tools {
		if _, ok := toolRight[tl.OfTool.Name]; !ok {
			t.Error("ohne Bereich:", tl.OfTool.Name)
		}
		if describe(tl.OfTool.Name, Args{}) == tl.OfTool.Name && tl.OfTool.Name != "plan" {
			t.Error("ohne Beschreibung:", tl.OfTool.Name)
		}
	}
	for n, id := range toolRight {
		if id != "" && findRight(id) == nil {
			t.Error("Bereich fehlt:", n, id)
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
	if n := len(toolset(j.cfg.View(), true)); n > 14 {
		t.Error("zu viele Werkzeuge ohne Steuerung:", n)
	}
	set(func(c *Config) {
		c.ControlOff = false
		c.Rights = map[string]string{"apps": ask, "music": off, "delete": allow, "command": allow}
	})
	if j.cfg.View().level("delete") != ask || j.cfg.View().level("command") != ask {
		t.Error("Löschen und Befehle dürfen nie ohne Rückfrage gehen")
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

func TestFiles(t *testing.T) {
	ctx := context.Background()
	j, d := testJarvis(t)
	d.home = filepath.Join(d.home, "heim")
	os.Mkdir(d.home, 0o755)
	do := func(name string, a Args) (string, error) { r, err := j.Do(ctx, name, a); return r.Text, err }
	must := func(name string, a Args) string {
		t.Helper()
		s, err := do(name, a)
		if err != nil {
			t.Fatal(name, a, err)
		}
		return s
	}
	never := func(name string, a Args) {
		t.Helper()
		if s, err := do(name, a); err == nil {
			t.Error("erlaubt:", name, a, s)
		}
		if j.openQuestion() != nil {
			t.Error("Frage offen")
		}
	}
	at := func(n string) string { return filepath.Join(d.home, n) }

	must("write_file", Args{"path": "Desktop/Schule/a.txt", "content": "  Grüße\n"})
	if b, _ := os.ReadFile(at("Schule/a.txt")); string(b) != "  Grüße\n" {
		t.Fatalf("%q", b)
	}
	must("write_file", Args{"path": "Schule/a.txt", "content": "Ende", "mode": "append"})
	if s := must("read_file", Args{"path": "Schule/a.txt"}); s != "  Grüße\nEnde" {
		t.Errorf("%q", s)
	}
	go answerNext(t, j, false)
	never("write_file", Args{"path": "Schule/a.txt", "content": "weg"})
	if b, _ := os.ReadFile(at("Schule/a.txt")); len(b) < 10 {
		t.Error("überschrieben trotz Nein")
	}
	go answerNext(t, j, false)
	never("write_file", Args{"path": "start.bat", "content": "x"})
	secret := filepath.Join(t.TempDir(), "geheim.txt")
	os.WriteFile(secret, []byte("geheim"), 0o600)
	os.Symlink(filepath.Dir(secret), at("tür"))
	for _, p := range []string{"../x.txt", secret, "/etc/passwd", "tür/geheim.txt", "tür/neu.txt", "", "Desktop/../../x", "start.bat.", "x.txt:bat", "a?.txt"} {
		never("read_file", Args{"path": p})
		never("write_file", Args{"path": p, "content": "x"})
		never("delete_files", Args{"paths": []any{p}})
		never("move_files", Args{"moves": []any{map[string]any{"from": "Schule/a.txt", "to": p}}})
	}
	never("delete_files", Args{"paths": []any{"Desktop"}})
	never("move_files", Args{"moves": []any{map[string]any{"from": "Desktop", "to": "Dokumente/x"}}})
	never("move_files", Args{"moves": []any{map[string]any{"from": "Schule", "to": "Schule/innen"}}})

	must("write_file", Args{"path": "b.txt", "content": "b"})
	must("move_files", Args{"moves": []any{map[string]any{"from": "b.txt", "to": "Schule"}}})
	must("write_file", Args{"path": "b.txt", "content": "neu"})
	never("move_files", Args{"moves": []any{map[string]any{"from": "b.txt", "to": "Schule"}}}) // nie überschreiben
	go answerNext(t, j, false)
	never("move_files", Args{"moves": []any{map[string]any{"from": "b.txt", "to": "b.bat"}}})
	must("move_files", Args{"copy": true, "moves": []any{map[string]any{"from": "Schule", "to": "Kopie"}}})
	if s := must("list_folder", Args{"path": "Kopie"}); !strings.Contains(s, "a.txt") || !strings.Contains(s, "b.txt") {
		t.Error(s)
	}
	var many []any
	for i := range 12 {
		os.WriteFile(at(fmt.Sprint(i, ".log")), nil, 0o600)
		many = append(many, map[string]any{"from": fmt.Sprint(i, ".log"), "to": "Alt/" + fmt.Sprint(i, ".log")})
	}
	go answerNext(t, j, false)
	never("move_files", Args{"moves": many})

	go answerNext(t, j, false)
	never("delete_files", Args{"paths": []any{"Schule/a.txt"}})
	if _, err := os.Stat(at("Schule/a.txt")); err != nil {
		t.Error("gelöscht trotz Nein")
	}
	asked := make(chan *question, 1)
	go func() { asked <- answerNext(t, j, true) }()
	must("delete_files", Args{"paths": []any{"Schule/a.txt"}})
	if q := <-asked; !strings.Contains(q.Detail, "a.txt") {
		t.Error("Rückfrage ohne Dateinamen", q)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(d.home), "papierkorb", "a.txt")); err != nil {
		t.Error("nicht im Papierkorb")
	}

	must("write_file", Args{"path": "Brief.docx", "content": "# Titel & mehr\n- Punkt <eins>\nText"})
	if s := must("read_file", Args{"path": "Brief.docx"}); s != "Titel & mehr\n•\u00a0Punkt <eins>\nText" {
		t.Errorf("%q", s)
	}
	os.WriteFile(at("lang.txt"), []byte(strings.Repeat("ä", maxText+5)), 0o600)
	if s := must("read_file", Args{"path": "lang.txt"}); !strings.Contains(s, "offset=200000") {
		t.Error("Abschneiden nicht gemeldet")
	}
	if s := must("read_file", Args{"path": "lang.txt", "offset": 200000}); s != "äääää" {
		t.Error(s)
	}
	os.WriteFile(at("alt.txt"), []byte("Gr\xfc\xdfe"), 0o600)
	if s := must("read_file", Args{"path": "alt.txt"}); s != "Grüße" {
		t.Error(s)
	}
	img, _ := d.Capture()
	pic, _ := jpg(img)
	os.WriteFile(at("bild.jpg"), pic, 0o600)
	if r, err := j.Do(ctx, "read_file", Args{"path": "bild.jpg"}); err != nil || r.Image == nil || !r.Private {
		t.Error("Bild", err)
	}

	go func() { asked <- answerNext(t, j, true) }()
	if s := must("run_command", Args{"command": "echo hallo; pwd", "reason": "Test"}); !strings.Contains(s, "hallo") || !strings.Contains(s, "heim") {
		t.Error(s)
	}
	if q := <-asked; !strings.Contains(q.Detail, "echo hallo; pwd") {
		t.Error("Befehl nicht gezeigt", q)
	}
}

func TestMemory(t *testing.T) {
	j, _ := testJarvis(t)
	if r := j.Handle(context.Background(), "Merk dir bitte, dass ich Techno und House mag"); r.Text != "Gemerkt." || j.memory.list()[0].Text != "Der Nutzer sagt, dass ich Techno und House mag" {
		t.Fatal(r, j.memory.list())
	}
	j.memory.remove(j.memory.list()[0].ID)
	ctx := context.WithValue(context.Background(), claudeKey{}, true) // Claude braucht ein Ja
	go answerNext(t, j, false)
	if j.Do(ctx, "remember", Args{"text": "mag Techno"}); len(j.memory.list()) != 0 {
		t.Fatal("trotz Nein gemerkt")
	}
	go answerNext(t, j, true)
	j.Do(ctx, "remember", Args{"text": "mag Techno"})
	m := openMemory(filepath.Dir(j.cfg.path))
	if l := m.list(); len(l) != 1 || l[0].Text != "mag Techno" || m.remove(l[0].ID) != nil || len(m.list()) != 0 {
		t.Fatal(l)
	}
}

func TestSpotify(t *testing.T) {
	spotifyWait = time.Millisecond
	var calls []string
	refresh, playing, verifier := 0, false, ""
	devices := `{"devices":[{"id":"tv","name":"TV","type":"TV","is_active":true},{"id":"pc","name":"PC","type":"Computer"}]}`
	fail := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/token" {
			r.ParseForm()
			if r.Form.Get("client_secret") != "" || r.Form.Get("client_id") == "" {
				t.Error("Anmeldung", r.Form)
			}
			if r.Form.Get("grant_type") == "refresh_token" {
				refresh++
			} else {
				verifier = r.Form.Get("code_verifier")
			}
			fmt.Fprintf(w, `{"access_token":"a%d","refresh_token":"r%d","expires_in":3600}`, refresh, refresh)
			return
		}
		if r.Header.Get("Authorization") == "Bearer a0" && refresh == 0 && r.URL.Path == "/me/player/devices" {
			w.WriteHeader(401) // Zugang mittendrin abgelaufen
			return
		}
		body, _ := io.ReadAll(r.Body)
		if r.Method != "GET" {
			calls = append(calls, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		}
		switch r.URL.Path {
		case "/me/player/devices":
			io.WriteString(w, devices)
		case "/me/player/play":
			if fail != "" {
				w.WriteHeader(403)
				io.WriteString(w, fail)
				return
			}
			playing = true
			w.WriteHeader(204)
		case "/me/player/currently-playing":
			if !playing {
				w.WriteHeader(204)
				return
			}
			io.WriteString(w, `{"is_playing":true,"item":{"name":"One More Time","uri":"spotify:track:1","artists":[{"name":"Daft Punk"}]}}`)
		case "/me/playlists":
			if r.Method == "POST" {
				io.WriteString(w, `{"id":"neu","uri":"spotify:playlist:neu","name":"Gym"}`)
				return
			}
			io.WriteString(w, `{"items":[null,{"name":"Beine","uri":"spotify:playlist:beine","id":"beine"}]}`)
		case "/me/top/artists":
			io.WriteString(w, `{"items":[{"name":"Fav","id":"fav","uri":"spotify:artist:fav"}]}`)
		case "/artists/fav/albums":
			io.WriteString(w, `{"items":[{"name":"Alt","uri":"spotify:album:alt","release_date":"2020"},{"name":"Neu","uri":"spotify:album:neu","release_date":"2026-11-02"},{"name":"Mittel","uri":"spotify:album:m","release_date":"2024-01"}]}`)
		case "/me/tracks":
			io.WriteString(w, `{"items":[{"track":{"name":"x","uri":"spotify:track:x"}},{"track":null}]}`)
		case "/search":
			if r.URL.Query().Get("limit") != "10" {
				t.Error("limit")
			}
			io.WriteString(w, `{"tracks":{"items":[{"name":"One More Time","uri":"spotify:track:1","artists":[{"name":"Daft Punk"}]}]},"artists":{"items":[{"name":"Daft Punk","uri":"spotify:artist:dp","id":"dp"}]},"albums":{"items":[]},"playlists":{"items":[null,{"name":"Chill","uri":"spotify:playlist:chill"}]}}`)
		default:
			w.WriteHeader(204)
		}
	}))
	defer s.Close()
	spotifyAPI, spotifyAccounts = s.URL, s.URL
	j, d := testJarvis(t)
	ctx := context.Background()
	if j.Handle(ctx, "spiel Daft Punk"); strings.Join(d.log, "|") != "play Daft Punk" {
		t.Fatal("ohne Verbindung über das Fenster:", d.log)
	}
	if _, err := j.spotify.loginURL(); err == nil {
		t.Fatal("ohne Client-ID")
	}
	j.cfg.Update(func(c *Config) { c.SpotifyClient = strings.Repeat("a", 32) })
	u, err := j.spotify.loginURL()
	q := mustQuery(t, u)
	if err != nil || q.Get("redirect_uri") != "http://127.0.0.1:8765/spotify/callback" || q.Get("code_challenge_method") != "S256" {
		t.Fatal(u, err)
	}
	h := (&Server{j: j, upd: &updater{}}).handler()
	visit := func(state string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/spotify/callback?code=c&state="+state, nil))
		return w.Body.String()
	}
	if b := visit("fremd"); !strings.Contains(b, "gehört nicht zu Jarvis") || j.spotify.connected() {
		t.Fatal(b)
	}
	if visit(q.Get("state")); j.spotify.connected() {
		t.Fatal("Anmeldung zweimal benutzbar")
	}
	u, _ = j.spotify.loginURL()
	q = mustQuery(t, u)
	if b := visit(q.Get("state")); !strings.Contains(b, "ist verbunden") || !j.spotify.connected() {
		t.Fatal(b)
	}
	if sum := sha256.Sum256([]byte(verifier)); base64.RawURLEncoding.EncodeToString(sum[:]) != q.Get("code_challenge") {
		t.Fatal("PKCE passt nicht")
	}
	for in, want := range map[string]string{
		"spiel Daft Punk": `{"context_uri":"spotify:artist:dp"}`, "spiel One More Time von Daft Punk": `{"uris":["spotify:track:1"]}`,
		"spiel meine Lieblingsmusik": `{"uris":["spotify:track:x"]}`, "Mach entspannte Musik an": `{"context_uri":"spotify:playlist:chill"}`,
		"Spiel den neuesten Song von meinem Lieblingskünstler": `{"context_uri":"spotify:album:neu"}`, "spiel meine Playlist Beine": `{"context_uri":"spotify:playlist:beine"}`,
	} {
		calls = nil
		r := j.Handle(ctx, in)
		if len(calls) != 1 || calls[0] != "PUT /me/player/play?device_id=pc "+want || !strings.HasPrefix(r.Text, "Läuft: One More Time von Daft Punk") {
			t.Errorf("%q: %q (%s)", in, calls, r.Text)
		}
	}
	if refresh != 1 {
		t.Error("Zugang erneuert:", refresh)
	}
	calls = nil
	if _, err := j.Do(ctx, "spotify", Args{"action": "create_playlist", "name": "Gym", "uris": []any{"spotify:track:1", "spotify:track:2"}}); err != nil {
		t.Error(err)
	}
	j.Do(ctx, "spotify", Args{"action": "like"})
	j.Do(ctx, "spotify", Args{"action": "queue", "uris": []any{"spotify:track:2"}})
	want := []string{`POST /me/playlists {"description":"Von Jarvis erstellt","name":"Gym","public":false}`, `POST /playlists/neu/items {"uris":["spotify:track:1","spotify:track:2"]}`,
		"PUT /me/library?uris=spotify%3Atrack%3A1", "POST /me/player/queue?uri=spotify%3Atrack%3A2"}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Error(strings.Join(calls, "\n"))
	}
	fail, d.log = `{"error":{"reason":"PREMIUM_REQUIRED"}}`, nil
	if j.Handle(ctx, "spiel Daft Punk"); strings.Join(d.log, "|") != "play Daft Punk" {
		t.Error("ohne Premium über das Fenster:", d.log)
	}
	b, _ := os.ReadFile(j.cfg.path)
	if j.spotify.logout(); j.spotify.connected() || !strings.Contains(string(b), "spotify_login") {
		t.Error("abmelden")
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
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

// sse schickt eine Antwort so, wie Claude sie streamt.
func sse(w http.ResponseWriter, content, stop string) {
	w.Header().Set("Content-Type", "text/event-stream")
	ev := func(typ string, v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, b)
	}
	type m = map[string]any
	ev("message_start", m{"type": "message_start", "message": m{"id": "m", "type": "message", "role": "assistant", "model": "claude-opus-5-6", "content": []any{}, "usage": m{"input_tokens": 500000, "output_tokens": 1}}})
	var blocks []m
	if err := json.Unmarshal([]byte(content), &blocks); err != nil {
		panic(err)
	}
	for i, b := range blocks {
		var deltas []m
		switch b["type"] {
		case "text":
			deltas = []m{{"type": "text_delta", "text": b["text"]}}
			b["text"] = ""
		case "thinking":
			deltas = []m{{"type": "thinking_delta", "thinking": b["thinking"]}, {"type": "signature_delta", "signature": b["signature"]}}
			b["thinking"], b["signature"] = "", ""
		case "tool_use":
			in, _ := json.Marshal(b["input"])
			k := len(in) / 2
			deltas = []m{{"type": "input_json_delta", "partial_json": string(in[:k])}, {"type": "input_json_delta", "partial_json": string(in[k:])}}
			b["input"] = m{}
		}
		ev("content_block_start", m{"type": "content_block_start", "index": i, "content_block": b})
		for _, d := range deltas {
			ev("content_block_delta", m{"type": "content_block_delta", "index": i, "delta": d})
		}
		ev("content_block_stop", m{"type": "content_block_stop", "index": i})
	}
	ev("message_delta", m{"type": "message_delta", "delta": m{"stop_reason": stop}, "usage": m{"output_tokens": 100000}})
	ev("message_stop", m{"type": "message_stop"})
}

// fakeClaude antwortet der Reihe nach mit den Schritten, danach mit "Fertig.".
func fakeClaude(t *testing.T, j *Jarvis, steps ...[2]string) *[]map[string]any {
	t.Helper()
	var bodies []map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		if n := len(bodies); n <= len(steps) {
			if steps[n-1][0] == "401" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(401)
				io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid"}}`)
				return
			}
			sse(w, steps[n-1][0], steps[n-1][1])
			return
		}
		sse(w, `[{"type":"text","text":"Fertig."}]`, "end_turn")
	}))
	t.Cleanup(s.Close)
	t.Setenv("ANTHROPIC_BASE_URL", s.URL)
	j.cfg.SetKey("sk-ant-test")
	return &bodies
}

func results(body map[string]any) []any {
	m := body["messages"].([]any)
	return m[len(m)-1].(map[string]any)["content"].([]any)
}

func TestClaudeLoop(t *testing.T) {
	j, d := testJarvis(t)
	bodies := fakeClaude(t, j,
		[2]string{`[{"type":"thinking","thinking":"Ich mache es gemütlich.","signature":"sig"},{"type":"tool_use","id":"a","name":"open_app","input":{"name":"Spotify"}},{"type":"tool_use","id":"b","name":"volume","input":{"mode":"set","value":20}},{"type":"tool_use","id":"c","name":"plan","input":{"steps":[{"text":"Musik","state":"läuft"}]}},{"type":"tool_use","id":"d","name":"look_at_screen","input":{}},{"type":"tool_use","id":"e","name":"open_file","input":{"path":"/etc/passwd"}},{"type":"tool_use","id":"f","name":"write_file","input":{"path":"x.txt"}}]`, "tool_use"},
		[2]string{`[{"type":"text","text":"Läuft, Sir.\n---\n- Spotify\n- leise"}]`, "end_turn"},
		[2]string{`[{"type":"text","text":"Lieber laut oder leise?"}]`, "end_turn"},
		[2]string{"401"})
	ch := j.hub.add()
	r := j.Handle(context.Background(), "Mach es mir gemütlich zum Lernen")
	if r.Text != "Läuft, Sir." || r.More != "- Spotify\n- leise" || r.Ask || r.Image == nil {
		t.Fatal(r.Text, r.More, r.Ask)
	}
	if got := strings.Join(d.log, "|"); got != "app spotify|volume set 20|screenshot" {
		t.Fatal(got)
	}
	kinds := ""
	for len(ch) > 0 {
		e := <-ch
		kinds += e.Type + e.State + " "
	}
	if !strings.HasPrefix(kinds, "note steprun stepok steprun stepok plan steprun stepok steprun stepfail ") {
		t.Fatal(kinds)
	}
	b := *bodies
	if b[0]["fallbacks"] != "default" || b[0]["model"] != "claude-opus-5-6" || b[0]["stream"] != true {
		t.Fatal(b[0]["fallbacks"], b[0]["model"])
	}
	msgs := b[1]["messages"].([]any)
	if res := results(b[1]); len(res) != 6 || res[4].(map[string]any)["is_error"] != true || res[5].(map[string]any)["is_error"] != true || res[0].(map[string]any)["is_error"] == true {
		t.Fatalf("%v", res)
	}
	if th := msgs[1].(map[string]any)["content"].([]any)[0].(map[string]any); th["signature"] != "sig" {
		t.Fatal("Denkblock verändert", th)
	}
	if v := j.cfg.View(); v.Spent < 7.9 || v.Spent > 8.1 { // 2 × (0,5 Mio. rein, 0,1 Mio. raus)
		t.Fatal("Kosten", v.Spent)
	}
	j.cfg.Update(func(c *Config) { c.Limit = 7 })
	j.brain.size = 0
	if r := j.Handle(context.Background(), "Und jetzt?"); !strings.Contains(r.Text, "Kosten-Grenze") {
		t.Fatal(r.Text)
	}
	j.cfg.Update(func(c *Config) { c.Limit = 0 })
	j.brain.size = 0
	j.Handle(context.Background(), "leiser")
	if r := j.Handle(context.Background(), "Und was läuft da gerade?"); !r.Ask {
		t.Fatal("Rückfrage nicht erkannt")
	}
	b = *bodies
	last := b[len(b)-1]["messages"].([]any)
	if len(last) != 5 || !strings.Contains(fmt.Sprint(last[4]), "leiser") {
		t.Fatalf("Verlauf: %v", last)
	}
	if r := j.Handle(context.Background(), "Erzähl was"); !strings.Contains(r.Text, "Schlüssel wird nicht angenommen") {
		t.Fatal(r.Text)
	}
}

func TestClaudeUsesScreen(t *testing.T) {
	j, d := testJarvis(t)
	c := func(id, name, in string) string {
		return fmt.Sprintf(`{"type":"tool_use","id":%q,"toolset_name":"computer","name":%q,"input":%s}`, id, name, in)
	}
	bodies := fakeClaude(t, j,
		[2]string{"[" + c("a", "screenshot", "{}") + "]", "tool_use"},
		[2]string{"[" + c("b", "left_click", `{"coordinate":[100,50]}`) + "," + c("c", "type", `{"text":"hi\n"}`) + "," + c("d", "key", `{"text":"ctrl+s"}`) + "," + c("e", "left_click", `{"coordinate":"x"}`) + "," + c("f", "scroll", `{"scroll_direction":"down","scroll_amount":2}`) + "]", "tool_use"})
	go answerNext(t, j, true) // genau eine Frage für die ganze Aufgabe
	if r := j.Handle(context.Background(), "Klick mal da drauf"); r.Text != "Fertig." || r.Image != nil {
		t.Fatalf("%+v", r)
	}
	want := "screenshot|move 200,100|left down|left up|raw hi|+ctrl|+s|-s|-ctrl"
	if got := strings.Join(d.log, "|"); got != want {
		t.Fatalf("%q", got)
	}
	b := *bodies
	if res := results(b[1])[0].(map[string]any); res["toolset_name"] != "computer" || !strings.Contains(fmt.Sprint(res["content"]), "image/jpeg") {
		t.Fatal(res)
	}
	res := results(b[2])
	if len(res) != 5 || res[3].(map[string]any)["is_error"] != true || !strings.Contains(fmt.Sprint(res[4]), "Not executed: an earlier computer action in this turn failed.") {
		t.Fatal(res)
	}
	has := func(b map[string]any) bool { return strings.Contains(fmt.Sprint(b["tools"]), "computer_toolset") }
	if !has(b[0]) {
		t.Fatal("Bildschirm-Werkzeuge fehlen")
	}
	j.cfg.Update(func(c *Config) { c.Rights = map[string]string{"input": off}; c.Limit = 0 })
	j.Handle(context.Background(), "Und noch etwas anderes")
	if has((*bodies)[len(*bodies)-1]) {
		t.Fatal("trotz ausgeschaltetem Recht")
	}
}

func TestClaudeStops(t *testing.T) {
	j, d := testJarvis(t)
	bodies := fakeClaude(t, j, [2]string{`[{"type":"tool_use","id":"a","name":"volume","input":{"mode":"mute"}},{"type":"tool_use","id":"b","name":"ask_user","input":{"question":"Soll ich bestellen?"}},{"type":"tool_use","id":"c","name":"open_app","input":{"name":"Spotify"}}]`, "tool_use"})
	out := make(chan Reply, 1)
	go func() { out <- j.Handle(context.Background(), "Bestell mir bitte neue Kopfhörer") }()
	for j.openQuestion() == nil {
		time.Sleep(time.Millisecond)
	}
	j.Stop()
	if r := <-out; r.Text != "Okay, ich habe aufgehört." || strings.Join(d.log, "|") != "volume mute 0" || len(*bodies) != 1 {
		t.Fatal(r, d.log, len(*bodies))
	}
	j.cfg.Update(func(c *Config) { c.Limit = 0 })
	j.Handle(context.Background(), "Was hast du bisher gemacht?")
	if m := (*bodies)[1]["messages"].([]any); len(m) != 1 || !strings.Contains(fmt.Sprint(m), "Schon gemacht: volume") {
		t.Fatal(m)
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
	for _, p := range []string{"POST /api/say", "GET /api/reply", "POST /api/stop", "POST /api/confirm", "GET /api/stats", "GET /api/log", "DELETE /api/memory", "POST /api/spotify", "GET /api/settings", "POST /api/settings", "GET /api/events", "POST /api/quit", "POST /api/update"} {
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
	if w := call("POST", "/api/settings", `{"spotifyClient":"zu kurz"}`, tok); w.Code != 400 {
		t.Error("Client-ID nicht geprüft")
	}
	w := call("POST", "/api/settings", `{"control":false,"rights":{"delete":"erlaubt","apps":"aus","quatsch":"aus"},"limit":5,"wake":true}`, tok)
	if v := j.cfg.View(); !v.ControlOff || len(v.Rights) != 1 || v.level("apps") != off || v.Limit != 5 || !v.Wake || strings.Contains(w.Body.String(), "sk-") {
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
