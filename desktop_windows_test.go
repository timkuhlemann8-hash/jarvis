package main

import (
	"bytes"
	"image/jpeg"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsBasics(t *testing.T) {
	d := &winDesktop{}
	for _, n := range folderNames {
		if d.Folder(n) == "" {
			t.Error("kein Ordner:", n)
		}
	}
	s, err := d.Status()
	t.Log(s, err)
	if err != nil || !strings.Contains(s, "Arbeitsspeicher") || !strings.Contains(s, "Gigabyte") {
		t.Error("Status unvollständig")
	}
	enc, err := protect([]byte("sk-ant-geheim"))
	if err != nil || bytes.Contains(enc, []byte("geheim")) {
		t.Fatal("nicht verschlüsselt", err)
	}
	if dec, err := unprotect(enc); err != nil || string(dec) != "sk-ant-geheim" {
		t.Fatal(string(dec), err)
	}
	if d.Autostart() {
		t.Error("Autostart schon an")
	}
	if err := d.SetAutostart(true); err != nil || !d.Autostart() {
		t.Error("Autostart an:", err)
	}
	if err := d.SetAutostart(false); err != nil || d.Autostart() {
		t.Error("Autostart aus:", err)
	}
	for _, f := range []error{d.Volume("set", 30), d.Volume("mute", 0), d.Media("next")} {
		if f != nil {
			t.Error(f)
		}
	}
}

func TestWindowsClipboard(t *testing.T) {
	d := &winDesktop{}
	want := "Grüße 👋\r\nZeile 2"
	if err := d.SetClipboard("Grüße 👋\nZeile 2"); err != nil {
		t.Fatal(err)
	}
	pOpenClip.Call(0)
	defer pCloseClip.Call()
	h, _, _ := user32.NewProc("GetClipboardData").Call(13)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		t.Fatal("leer")
	}
	buf := make([]uint16, 64)
	pMove.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(syscall.StringToUTF16(want))*2))
	if got := syscall.UTF16ToString(buf); got != want {
		t.Errorf("%q", got)
	}
}

func TestWindowsCloseAndScreenshot(t *testing.T) {
	d := &winDesktop{}
	c := exec.Command("notepad.exe")
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	defer c.Process.Kill()
	time.Sleep(3 * time.Second)
	for _, w := range windowsList() {
		t.Logf("%q %q", w.title, w.proc)
	}
	img, err := d.Screenshot()
	if err != nil {
		t.Error(err)
	} else if cfg, err := jpeg.DecodeConfig(bytes.NewReader(img)); err != nil || cfg.Width != 1568 {
		t.Error(cfg, err)
	} else {
		os.WriteFile("shot.jpg", img, 0o600)
	}
	n, err := d.CloseApp("Editor")
	if err != nil || n != 1 {
		t.Error("geschlossen:", n, err)
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("Fenster ist noch offen")
	}
	if n, _ := d.CloseApp("gibtsnicht"); n != 0 {
		t.Error("falsches Fenster")
	}
}

func TestWindowsControl(t *testing.T) {
	d := &winDesktop{}
	c := exec.Command("notepad.exe")
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	defer c.Process.Kill()
	time.Sleep(2 * time.Second)
	w, err := topWindow(false)
	if err != nil || w.proc != "notepad" {
		t.Fatal(w, err)
	}
	t.Log("Taskleisten-Angaben:", brandWindow(w.h, `C:\x\Jarvis.exe`))
	if err := d.TypeText("Hallo Grüße 123"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	edit, _, _ := user32.NewProc("FindWindowExW").Call(uintptr(w.h), 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Edit"))), 0)
	buf := make([]uint16, 200)
	user32.NewProc("SendMessageW").Call(edit, 0x000D, 200, uintptr(unsafe.Pointer(&buf[0])))
	if got := syscall.UTF16ToString(buf); got != "Hallo Grüße 123" {
		t.Errorf("getippt: %q", got)
	}
	if err := d.Keys("select_all"); err != nil {
		t.Error(err)
	}
	zoomed := func() bool { r, _, _ := user32.NewProc("IsZoomed").Call(uintptr(w.h)); return r != 0 }
	iconic := func() bool { r, _, _ := pIsIconic.Call(uintptr(w.h)); return r != 0 }
	d.Window("maximize", "")
	time.Sleep(200 * time.Millisecond)
	if !zoomed() {
		t.Error("nicht groß")
	}
	d.Window("minimize", "editor")
	time.Sleep(200 * time.Millisecond)
	if !iconic() {
		t.Error("nicht klein")
	}
	if err := d.Window("focus", "editor"); err != nil || iconic() {
		t.Error("nicht vorne", err)
	}
	if err := d.Window("focus", "gibtsnicht"); err == nil {
		t.Error("Fehler fehlt")
	}
}

func TestWindowsOpenApp(t *testing.T) {
	d := &winDesktop{}
	begin := time.Now()
	seen, err := d.OpenApp(App{"Editor", "notepad.exe"})
	t.Log(seen, err, time.Since(begin))
	if !seen || err != nil {
		t.Error("Fenster nicht erkannt")
	}
	if n, _ := d.CloseApp("Editor"); n == 0 {
		t.Error("nicht geschlossen")
	}
	if _, err := d.OpenApp(App{"Quatsch", "quatsch-gibts-nicht.exe"}); err == nil {
		t.Error("Fehler fehlt")
	}
}

func TestWindowsShortcut(t *testing.T) {
	lnk := t.TempDir() + `\Jarvis.lnk`
	if err := makeShortcut(lnk, `C:\windows\notepad.exe`); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(lnk)
	if err != nil || !bytes.Contains(b, []byte("n\x00o\x00t\x00e\x00p\x00a\x00d")) && !bytes.Contains(b, []byte("notepad.exe")) {
		t.Error("Verknüpfung leer", err)
	}
	t.Log("Kennung gespeichert:", bytes.Contains(b, []byte("J\x00a\x00r\x00v\x00i\x00s\x00.\x00A")))
}

// Braucht ein Stellvertreter-Programm mit dem Namen Spotify.exe.
func TestWindowsMusic(t *testing.T) {
	fake := os.Getenv("FAKE_SPOTIFY")
	if fake == "" {
		t.Skip("kein Stellvertreter")
	}
	for _, mode := range []string{"", "lahm", "stur"} {
		os.Setenv("FAKE_MODE", mode)
		d := &winDesktop{apps: []App{{"Spotify", fake}}, loaded: time.Now()}
		s, err := d.PlayMusic("", "spotify")
		t.Logf("%q: Play: %q %v", mode, s, err)
		if mode == "stur" {
			if err == nil {
				t.Error("behauptet Musik, obwohl nichts spielt")
			}
		} else {
			if s != "Läuft: Daft Punk - One More Time." {
				t.Error("spielt nicht")
			}
			if s, _ := d.PlayMusic("", ""); !strings.HasPrefix(s, "Läuft schon") {
				t.Error("doppelt:", s)
			}
			d.PauseMusic(true)
			if w, _ := spotifyWindow(); playing(w.title) {
				t.Error("pausiert nicht")
			}
			d.PauseMusic(false)
			if w, _ := spotifyWindow(); !playing(w.title) {
				t.Error("geht nicht weiter")
			}
		}
		d.CloseApp("Spotify")
		time.Sleep(700 * time.Millisecond)
		if _, ok := spotifyWindow(); ok {
			t.Fatal("schließt nicht")
		}
	}
}
