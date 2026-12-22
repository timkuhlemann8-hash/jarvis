//go:build !windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// Auf anderen Systemen gibt es nur eine Attrappe zum Entwickeln und Testen.
type fakeDesktop struct {
	mu   sync.Mutex
	log  []string
	home string
}

func newDesktop() Desktop {
	h := os.Getenv("JARVIS_FAKE_HOME")
	if h == "" {
		h = os.TempDir()
	}
	return &fakeDesktop{home: h}
}

func (f *fakeDesktop) did(s string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, strings.TrimSpace(fmt.Sprintf(s, a...)))
	return nil
}
func (f *fakeDesktop) Apps() []App {
	return []App{{"Spotify", "spotify"}, {"Google Chrome", "chrome"}, {"Microsoft Edge", "edge"}, {"Word", "word"}, {"Excel", "excel"},
		{"Rechner", "calc"}, {"Editor", "notepad"}, {"Steam", "steam"}, {"Uninstall Steam", "unsteam"}, {"Blender 4.5", "blender"}}
}
func (f *fakeDesktop) CloseApp(n string) (int, error) {
	return 1, f.did("close %s", strings.ToLower(n))
}
func (f *fakeDesktop) OpenURL(u string) error       { return f.did("url %s", u) }
func (f *fakeDesktop) OpenPath(p string) error      { return f.did("path %s", p) }
func (f *fakeDesktop) Volume(m string, v int) error { return f.did("volume %s %d", m, v) }
func (f *fakeDesktop) Media(c string) error         { return f.did("media %s", c) }
func (f *fakeDesktop) Power(c string) error         { return f.did("power %s", c) }
func (f *fakeDesktop) ShowDesktop() error           { return f.did("desktop") }
func (f *fakeDesktop) SetClipboard(t string) error  { return f.did("clip %s", t) }
func (f *fakeDesktop) Capture() (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, 3136, 1764))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{20, 60, 120, 255}), image.Point{}, draw.Src)
	return img, f.did("screenshot")
}
func (f *fakeDesktop) Windows() []string { return []string{"chrome | Neuer Tab", "spotify | Spotify"} }
func (f *fakeDesktop) ShowSelf()         {}
func (f *fakeDesktop) Stats() Stats {
	n := int(time.Now().Unix())
	return Stats{CPU: 18 + n%23, RAM: 47 + n%5, Disk: 61, Music: "Daft Punk - One More Time", Procs: []Proc{{"chrome", 6 + n%7, 1840}, {"spotify", 2, 410}, {"steam", 1, 380}, {"discord", 1, 350}, {"explorer", 0, 190}}}
}
func (f *fakeDesktop) Status() (string, error) { return "Alles ruhig.", f.did("status") }
func (f *fakeDesktop) Autostart() bool         { return false }
func (f *fakeDesktop) SetAutostart(bool) error { return nil }
func (f *fakeDesktop) Folder(n string) string {
	for _, k := range folderNames {
		if k == n {
			return f.home
		}
	}
	return ""
}

func (f *fakeDesktop) OpenApp(a App) (bool, error) { return true, f.did("app %s", a.ID) }
func (f *fakeDesktop) PlayMusic(q, _ string) (string, error) {
	return "Läuft: Test - Lied.", f.did("play %s", q)
}
func (f *fakeDesktop) PauseMusic(p bool) (string, error) {
	return "Okay.", f.did("%s", map[bool]string{true: "pause", false: "resume"}[p])
}
func (f *fakeDesktop) Window(c, n string) error         { return f.did("window %s %s", c, strings.ToLower(n)) }
func (f *fakeDesktop) Keys(n string) error              { return f.did("keys %s", n) }
func (f *fakeDesktop) TypeText(t string) error          { return f.did("type %s", t) }
func (f *fakeDesktop) Brightness(m string, v int) error { return f.did("bright %s %d", m, v) }
func (f *fakeDesktop) Check() []CheckLine {
	return []CheckLine{{"Programme gefunden", true, "10"}, {"Spotify", true, "installiert"}, {"Mikrofon-Fenster", false, "Edge und Chrome fehlen"}}
}

func showWindow(url, _ string, _ bool) { fmt.Println("Fenster:", url) }
func run(_, _ func())                  { select {} }
func fatal(msg string)                 { log.Fatal(msg) }

func installSelf(*Config) bool        { return false }
func startUpdated(string, bool) error { return nil }
func exit()                           { os.Exit(0) }
