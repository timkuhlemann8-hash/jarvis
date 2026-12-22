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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var version = "2.2.2"

// newer vergleicht Versionen wie 2.0.1 und 2.0.
func newer(a, b string) bool {
	pa, pb := strings.Split(strings.TrimSpace(a), "."), strings.Split(strings.TrimSpace(b), ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Hier liegen die Veröffentlichungen. Zum Testen beim Bauen änderbar (-X main.feed=…).
var feed = "https://github.com/timkuhlemann8-hash/jarvis/releases"

const (
	checkEvery = 30 * time.Minute
	quietFor   = 3 * time.Minute // so lange muss Jarvis unbenutzt sein, bevor er sich selbst neu startet
)

// release ist der Inhalt von version.json.
type release struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// updater holt neue Versionen von GitHub und spielt sie an derselben Stelle ein,
// sobald Jarvis gerade nicht gebraucht wird. Das Taskleisten-Symbol bleibt.
type updater struct {
	feed  string
	exe   string // diese Datei wird ersetzt
	start func(exe string, quiet bool) error
	probe func(exe string) (string, error) // startet die neue Datei kurz und fragt nach ihrer Version
	found func(version string)
	idle  func() bool
	quit  func()

	fetching sync.Mutex
	mu       sync.Mutex
	data     []byte
	ver      string
	status   CheckLine
}

func (u *updater) available() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.ver
}

func (u *updater) loop() {
	for next := time.Now(); ; time.Sleep(10 * time.Second) {
		if time.Now().After(next) {
			next = time.Now().Add(checkEvery)
			u.check()
		}
		if u.available() == "" || !u.idle() {
			continue
		}
		if err := u.apply(true); err != nil {
			log.Print("Update fehlgeschlagen: ", err)
			u.mu.Lock()
			u.data, u.ver = nil, "" // beim nächsten Nachsehen neu laden
			u.mu.Unlock()
			continue
		}
		u.quit()
		return
	}
}

// check sieht nach und lädt eine neuere Version gleich herunter.
func (u *updater) check() CheckLine {
	u.fetching.Lock()
	defer u.fetching.Unlock()
	line := CheckLine{Name: "Updates", OK: true, Info: "aktuell, Version " + version}
	v, b, err := u.fetch()
	switch {
	case err != nil:
		line.OK, line.Info = false, err.Error()
	case v != "":
		line.Info = "Version " + v + " wird gleich eingespielt"
	}
	u.mu.Lock()
	if line != u.status {
		log.Print("Updates: ", line.Info)
	}
	u.status = line
	if b != nil {
		u.ver, u.data = v, b
	}
	u.mu.Unlock()
	if b != nil {
		u.found(v)
	}
	return line
}

var reVersion = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,3}$`)

// fetch liefert eine leere Version, wenn nichts Neueres da ist, und keine
// Daten, wenn die neuere Version schon geladen wurde.
func (u *updater) fetch() (string, []byte, error) {
	b, err := download(u.feed+"/latest/download/version.json", 4<<10)
	if err != nil {
		return "", nil, err
	}
	var r release
	if json.Unmarshal(b, &r) != nil || !reVersion.MatchString(r.Version) {
		return "", nil, errors.New("unverständliche Antwort von GitHub")
	}
	if !newer(r.Version, version) {
		return "", nil, nil
	}
	if r.Version == u.available() {
		return r.Version, nil, nil
	}
	b, err = download(u.feed+"/download/v"+r.Version+"/Jarvis.exe", 200<<20)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), r.SHA256) || len(b) < 1<<16 || string(b[:2]) != "MZ" {
		return "", nil, errors.New("die geladene Datei ist beschädigt")
	}
	return r.Version, b, nil
}

func download(url string, limit int64) ([]byte, error) {
	c := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || via[0].URL.Scheme == "https" && r.URL.Scheme != "https" {
			return errors.New("unsichere Weiterleitung")
		}
		return nil
	}}
	resp, err := c.Get(url)
	if err != nil {
		log.Print("Updates: ", err)
		return nil, errors.New("GitHub ist nicht erreichbar")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auf GitHub nicht gefunden (%d). Ist das Projekt öffentlich?", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, errors.New("der Download ist abgebrochen")
	}
	if int64(len(b)) > limit {
		return nil, errors.New("die Datei ist zu groß")
	}
	return b, nil
}

// apply spielt die geladene Version ein. quiet: ohne ein Fenster zu öffnen.
func (u *updater) apply(quiet bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.data == nil {
		return errors.New("Es gibt gerade keine neue Version")
	}
	// Erst prüfen, ob die neue Datei auf diesem PC wirklich startet.
	dir, err := os.MkdirTemp("", "jarvis")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	try := filepath.Join(dir, "Jarvis-neu.exe")
	if err := os.WriteFile(try, u.data, 0o700); err != nil {
		return err
	}
	if v, err := u.probe(try); err != nil || v != u.ver {
		log.Printf("Probelauf: %q %v", v, err)
		return errors.New("Die neue Version startet nicht")
	}
	if err := replaceFile(u.exe, u.data); err != nil {
		return err
	}
	if err := u.start(u.exe, quiet); err != nil {
		_ = os.Remove(u.exe)
		_ = os.Rename(u.exe+".alt", u.exe) // das alte Programm läuft weiter
		return err
	}
	return nil
}

// probeExe startet die Datei mit --version; sie nennt ihre Version und endet.
func probeExe(exe string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "--version").Output()
	return strings.TrimSpace(string(out)), err
}

// replaceFile tauscht auch ein laufendes Programm aus: Windows erlaubt
// Umbenennen, aber kein Überschreiben. Klappt etwas nicht, kommt das alte zurück.
func replaceFile(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, old := target+".neu", target+".alt"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	_ = os.Remove(old)
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, old); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return nil
}

func openLog(dir string) {
	p := filepath.Join(dir, "jarvis.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(p); err == nil && i.Size() > 200<<10 {
		flags |= os.O_TRUNC
	}
	if f, err := os.OpenFile(p, flags, 0o600); err == nil {
		log.SetOutput(f)
	}
	log.Print("Jarvis ", version, " startet")
}

func logTail(n int) string {
	b, err := os.ReadFile(filepath.Join(dataDir(), "jarvis.log"))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
