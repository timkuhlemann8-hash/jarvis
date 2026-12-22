package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
	if img, err := d.Capture(); err != nil || img.Bounds().Dx() < 640 {
		t.Error(err)
	} else if b, err := jpg(shrink(img, shotSize)); err != nil {
		t.Error(err)
	} else {
		os.WriteFile("shot.jpg", b, 0o600)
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

func TestWindowsMouseAndKeys(t *testing.T) {
	d := &winDesktop{}
	if err := d.MoveMouse(120, 90); err != nil {
		t.Fatal(err)
	}
	if x, y := d.Cursor(); x != 120 || y != 90 {
		t.Error("Maus steht bei", x, y)
	}
	c := exec.Command("notepad.exe")
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	defer c.Process.Kill()
	time.Sleep(2 * time.Second)
	if err := focusTop(); err != nil {
		t.Fatal(err)
	}
	w, _ := topWindow(false)
	var r struct{ L, T, R, B int32 }
	user32.NewProc("GetWindowRect").Call(uintptr(w.h), uintptr(unsafe.Pointer(&r)))
	edit, _, _ := user32.NewProc("FindWindowExW").Call(uintptr(w.h), 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Edit"))), 0)
	read := func() string {
		time.Sleep(300 * time.Millisecond)
		buf := make([]uint16, 200)
		user32.NewProc("SendMessageW").Call(edit, 0x000D, 200, uintptr(unsafe.Pointer(&buf[0])))
		return syscall.UTF16ToString(buf)
	}
	if err := d.TypeRaw("Eins\nzwei ß"); err != nil || read() != "Eins\r\nzwei ß" {
		t.Errorf("%q %v", read(), err)
	}
	j := &Jarvis{pc: d}
	press := func(combo string) {
		up, err := j.keysDown(combo)
		if err != nil {
			t.Error(combo, err)
		}
		up()
	}
	press("ctrl+a")
	press("Delete")
	if s := read(); s != "" {
		t.Errorf("nicht gelöscht: %q", s)
	}
	press("shift+x")
	press("?")
	if s := read(); s != "X?" {
		t.Errorf("%q", s)
	}
	d.MoveMouse(int(r.L+r.R)/2, int(r.T+r.B)/2)
	if err := d.MouseButton("left", true); err != nil {
		t.Error(err)
	}
	d.MouseButton("left", false)
	// Sein eigenes Fenster darf Jarvis nicht bedienen.
	user32.NewProc("SetWindowTextW").Call(uintptr(w.h), uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(windowTitle))))
	before := read()
	for n, err := range map[string]error{"Klick": d.MouseButton("left", true), "Taste": d.Key("a", true), "Text": d.TypeRaw("a"), "Rad": d.Wheel(0, 1)} {
		if err != errOwnWindow {
			t.Error(n, "im eigenen Fenster:", err)
		}
	}
	if read() != before {
		t.Error("eigenes Fenster verändert")
	}
	d.HideSelf()
	time.Sleep(200 * time.Millisecond)
	if i, _, _ := pIsIconic.Call(uintptr(w.h)); i == 0 {
		t.Error("nicht verkleinert")
	}
	d.ShowSelf()
	time.Sleep(200 * time.Millisecond)
	if i, _, _ := pIsIconic.Call(uintptr(w.h)); i != 0 {
		t.Error("nicht wieder da")
	}
}

func TestWindowsTrashStatsCommand(t *testing.T) {
	d := &winDesktop{}
	dir := t.TempDir()
	a, b := filepath.Join(dir, "ä eins.txt"), filepath.Join(dir, "zwei")
	os.WriteFile(a, []byte("x"), 0o600)
	os.Mkdir(b, 0o700)
	if err := d.Trash([]string{a, b}); err != nil {
		t.Error(err)
	}
	for _, p := range []string{a, b} {
		if _, err := os.Stat(p); err == nil {
			t.Error("noch da:", p)
		}
	}
	d.Stats()
	time.Sleep(300 * time.Millisecond)
	s := d.Stats()
	t.Logf("%+v", s)
	if s.RAM == 0 || len(s.Procs) == 0 || s.Procs[0].MB == 0 {
		t.Error("Werte fehlen")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := d.Command(ctx, "Write-Output 'Grüße'; (Get-Location).Path", dir)
	t.Logf("PowerShell: %q %v", out, err)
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
