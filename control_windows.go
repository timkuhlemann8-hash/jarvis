package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwmapi     = windows.NewLazySystemDLL("dwmapi.dll")
	pDwmAttr   = dwmapi.NewProc("DwmGetWindowAttribute")
	pWinLong   = user32.NewProc("GetWindowLongPtrW")
	pSendInput = user32.NewProc("SendInput")
)

func cloaked(h windows.HWND) bool {
	var v uint32
	if pDwmAttr.Find() != nil {
		return false
	}
	pDwmAttr.Call(uintptr(h), 14 /* DWMWA_CLOAKED */, uintptr(unsafe.Pointer(&v)), 4)
	return v != 0
}

func ignored(w window) bool {
	const toolWindow = 0x80
	style, _, _ := pWinLong.Call(uintptr(w.h), ^uintptr(19) /* GWL_EXSTYLE = -20 */)
	return w.title == windowTitle || w.title == "Program Manager" || style&toolWindow != 0
}

// matching liefert die Fenster eines Programms, das vorderste zuerst.
func matching(name string) []window {
	q := simplify(name)
	if len(q) < 2 {
		return nil
	}
	proc := q
	if p, ok := processNames[q]; ok {
		proc = p
	}
	var byProc, byTitle []window
	for _, w := range windowsList() {
		if ignored(w) {
			continue
		}
		pn := simplify(w.proc)
		// Der Explorer ist auch die Taskleiste: nur über den Fenstertitel ansprechen.
		if pn != "explorer" && pn != "" && (pn == proc || len(proc) >= 4 && strings.HasPrefix(pn, proc)) {
			byProc = append(byProc, w)
		} else if len(q) >= 4 && strings.Contains(simplify(w.title), q) {
			byTitle = append(byTitle, w)
		}
	}
	if len(byProc) > 0 {
		return byProc
	}
	return byTitle[:min(1, len(byTitle))]
}

func topWindow(minimized bool) (window, error) {
	for _, w := range windowsList() {
		if ignored(w) {
			continue
		}
		if r, _, _ := pIsIconic.Call(uintptr(w.h)); r != 0 && !minimized {
			continue
		}
		return w, nil
	}
	return window{}, errors.New("Es ist gerade kein anderes Fenster offen.")
}

type input struct {
	kind  uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

func sendInput(in []input) error {
	if len(in) == 0 {
		return nil
	}
	n, _, err := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return fmt.Errorf("Eingabe blockiert: %w", err)
	}
	return nil
}

func focusWindow(h windows.HWND) bool {
	if r, _, _ := pIsIconic.Call(uintptr(h)); r != 0 {
		pShowWindow.Call(uintptr(h), 9)
	}
	for i := range 4 {
		// Eine leere Eingabe erlaubt uns den Fensterwechsel (wie in Microsofts PowerToys).
		_ = sendInput([]input{{}})
		pForeground.Call(uintptr(h))
		time.Sleep(time.Duration(60+i*60) * time.Millisecond)
		if windows.GetForegroundWindow() == h {
			return true
		}
	}
	return false
}

func focusTop() error {
	w, err := topWindow(false)
	if err != nil {
		return err
	}
	if focusWindow(w.h) {
		return nil
	}
	return errors.New("Windows lässt mich gerade nicht in das Fenster. Klick es einmal an und versuch es noch einmal.")
}

func (d *winDesktop) Window(cmd, name string) error {
	var w window
	if name == "" {
		var err error
		if w, err = topWindow(cmd == "restore" || cmd == "focus"); err != nil {
			return err
		}
	} else if m := matching(name); len(m) > 0 {
		w = m[0]
	} else {
		return fmt.Errorf("Ich finde kein offenes Fenster zu „%s“.", name)
	}
	switch cmd {
	case "minimize":
		pShowWindow.Call(uintptr(w.h), 6)
	case "maximize":
		pShowWindow.Call(uintptr(w.h), 3)
	case "restore":
		pShowWindow.Call(uintptr(w.h), 9)
	case "close":
		pPostMessage.Call(uintptr(w.h), 0x0010, 0, 0)
	case "focus", "left", "right":
		if !focusWindow(w.h) {
			return errors.New("Windows lässt mich das Fenster gerade nicht nach vorne holen.")
		}
		if cmd == "left" {
			press(0x5B, 0x25)
		} else if cmd == "right" {
			press(0x5B, 0x27)
		}
	}
	return nil
}

const ctrl, shift = 0x11, 0x10

var shortcuts = map[string][]byte{
	"copy": {ctrl, 'C'}, "paste": {ctrl, 'V'}, "cut": {ctrl, 'X'}, "undo": {ctrl, 'Z'}, "redo": {ctrl, 'Y'}, "save": {ctrl, 'S'},
	"select_all": {ctrl, 'A'}, "new_tab": {ctrl, 'T'}, "close_tab": {ctrl, 'W'}, "reopen_tab": {ctrl, shift, 'T'}, "next_tab": {ctrl, 0x09},
	"refresh": {0x74}, "back": {0x12, 0x25}, "fullscreen": {0x7A}, "zoom_in": {ctrl, 0xBB}, "zoom_out": {ctrl, 0xBD},
	"page_down": {0x22}, "page_up": {0x21}, "enter": {0x0D}, "escape": {0x1B},
}

func (d *winDesktop) Keys(name string) error {
	k, ok := shortcuts[name]
	if !ok {
		return errors.New("Dieses Kürzel kenne ich nicht.")
	}
	if err := focusTop(); err != nil {
		return err
	}
	press(k...)
	return nil
}

func (d *winDesktop) TypeText(text string) error {
	if err := focusTop(); err != nil {
		return err
	}
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	for _, c := range u[:len(u)-1] {
		if err := sendInput([]input{{kind: 1, scan: c, flags: 4}, {kind: 1, scan: c, flags: 4 | 2}}); err != nil {
			return errors.New("Windows blockiert das Tippen in diesem Fenster.")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return nil
}

func (d *winDesktop) Brightness(mode string, v int) error {
	_, err := powershell(`$ErrorActionPreference='Stop'
$v=[int]$env:JARVIS_VALUE
$now=[int](Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness | Select-Object -First 1).CurrentBrightness
if($env:JARVIS_MODE -eq 'up'){$v=$now+$v} elseif($env:JARVIS_MODE -eq 'down'){$v=$now-$v}
$v=[Math]::Max(0,[Math]::Min(100,$v))
Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightnessMethods | Select-Object -First 1 | Invoke-CimMethod -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]1;Brightness=[byte]$v} | Out-Null`,
		fmt.Sprintf("JARVIS_VALUE=%d", v), "JARVIS_MODE="+mode)
	if err != nil {
		return errors.New("Dein Bildschirm lässt sich nicht vom PC aus regeln. Das geht meist nur an Laptops.")
	}
	return nil
}

// OpenApp startet das Programm und schaut nach, ob wirklich ein Fenster kommt.
func (d *winDesktop) OpenApp(a App) (bool, error) {
	before := map[windows.HWND]bool{}
	for _, w := range windowsList() {
		before[w.h] = true
	}
	running := matching(a.Name)
	if err := shellOpen(a.ID); err != nil {
		if !strings.HasPrefix(a.ID, "shell:") {
			return false, err
		}
		if err := start(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), a.ID); err != nil {
			return false, err
		}
	}
	begin, retried := time.Now(), false
	for time.Since(begin) < 9*time.Second {
		time.Sleep(200 * time.Millisecond)
		for _, w := range windowsList() {
			if !before[w.h] && !ignored(w) {
				focusWindow(w.h)
				return true, nil
			}
		}
		if len(running) > 0 && time.Since(begin) > 800*time.Millisecond { // war schon offen
			return focusWindow(running[0].h), nil
		}
		if !retried && time.Since(begin) > 4*time.Second && strings.HasPrefix(a.ID, "shell:AppsFolder") {
			retried = true
			_ = start(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), a.ID)
		}
	}
	return false, nil
}

func (d *winDesktop) Check() []CheckLine {
	var out []CheckLine
	add := func(n string, ok bool, f string, a ...any) { out = append(out, CheckLine{n, ok, fmt.Sprintf(f, a...)}) }
	exe, _ := os.Executable()
	add("Fest installiert", strings.EqualFold(exe, installPath()), "%s", exe)
	_, err := os.Stat(startMenuLink())
	add("Symbol im Startmenü", err == nil, "Jarvis")
	jw := false
	for _, w := range windowsList() {
		if w.title == windowTitle {
			err := brandWindow(w.h, exe)
			jw = true
			add("Taskleiste", err == nil, "%v", map[bool]any{true: "Fenster gehört zu Jarvis", false: err}[err == nil])
		}
	}
	if !jw {
		add("Taskleiste", false, "Fenster nicht gefunden")
	}
	apps := d.Apps()
	add("Programme gefunden", len(apps) > 5, "%d", len(apps))
	spot := ""
	for _, a := range apps {
		if simplify(a.Name) == "spotify" {
			spot = a.ID
		}
	}
	if spot == "" {
		if k, err := registry.OpenKey(registry.CLASSES_ROOT, "spotify", registry.QUERY_VALUE); err == nil {
			k.Close()
			spot = "über spotify:"
		}
	}
	add("Spotify", spot != "", "%s", map[bool]string{true: spot, false: "nicht gefunden"}[spot != ""])
	if w, ok := spotifyWindow(); ok {
		add("Spotify-Fenster", true, "%s", w.title)
	}
	v, err := powershell("$PSVersionTable.PSVersion.ToString()")
	add("Windows PowerShell", err == nil, "%s", v)
	add("Offene Fenster", true, "%d", len(windowsList()))
	b := browserPath()
	add("Edge oder Chrome", b != "", "%s", b)
	return out
}
