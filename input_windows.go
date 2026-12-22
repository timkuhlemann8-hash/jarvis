package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/kbinani/screenshot"
	"golang.org/x/sys/windows"
)

var (
	pSetCursor     = user32.NewProc("SetCursorPos")
	pGetCursor     = user32.NewProc("GetCursorPos")
	pWindowAt      = user32.NewProc("WindowFromPoint")
	pAncestor      = user32.NewProc("GetAncestor")
	pMetrics       = user32.NewProc("GetSystemMetrics")
	pKeyScan       = user32.NewProc("VkKeyScanW")
	pFileOperation = shell32.NewProc("SHFileOperationW")
	pProcMemory    = kernel32.NewProc("K32GetProcessMemoryInfo")
)

func (d *winDesktop) Capture() (*image.RGBA, error) {
	w, _, _ := pMetrics.Call(0)
	h, _, _ := pMetrics.Call(1)
	img, err := screenshot.CaptureRect(image.Rect(0, 0, int(w), int(h)))
	if err != nil {
		return nil, errors.New("Der Bildschirm lässt sich gerade nicht aufnehmen. Vielleicht ist der PC gesperrt.")
	}
	return img, nil
}

// ---- Maus und Tastatur ----

// Jarvis darf sein eigenes Fenster nicht bedienen: Sonst könnte er sich seine
// Rückfragen selbst beantworten oder sich Rechte geben.
var errOwnWindow = errors.New("Das Jarvis-Fenster selbst bediene ich nicht. Es ist gesperrt, damit nur der Nutzer Rückfragen beantwortet.")

func isOwn(h windows.HWND) bool {
	if r, _, _ := pAncestor.Call(uintptr(h), 2 /* GA_ROOT */); r != 0 {
		h = windows.HWND(r)
	}
	return windowTextOf(h) == windowTitle
}

func cursor() (x, y int32) {
	var p struct{ X, Y int32 }
	pGetCursor.Call(uintptr(unsafe.Pointer(&p)))
	return p.X, p.Y
}

func guardMouse() error {
	x, y := cursor()
	h, _, _ := pWindowAt.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
	if h != 0 && isOwn(windows.HWND(h)) {
		return errOwnWindow
	}
	return nil
}

func guardKeys() error {
	if h := windows.GetForegroundWindow(); h != 0 && isOwn(h) {
		return errOwnWindow
	}
	return nil
}

type mouseInput struct {
	kind   uint32
	_      uint32
	dx, dy int32
	data   uint32
	flags  uint32
	time   uint32
	_      uint32
	extra  uintptr
}

func sendMouse(flags, data uint32) error {
	in := mouseInput{flags: flags, data: data}
	n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("Windows blockiert die Maus hier: %w", err)
	}
	return nil
}

func (d *winDesktop) MoveMouse(x, y int) error {
	if r, _, _ := pSetCursor.Call(uintptr(int32(x)), uintptr(int32(y))); r == 0 {
		return errors.New("Windows lässt mich die Maus gerade nicht bewegen.")
	}
	_ = sendMouse(1, 0) // damit Programme die Bewegung auch bemerken
	return nil
}

func (d *winDesktop) MouseButton(b string, down bool) error {
	if down { // Loslassen muss immer gehen
		if err := guardMouse(); err != nil {
			return err
		}
	}
	f := map[string]uint32{"left": 2, "right": 8, "middle": 0x20}[b]
	if !down {
		f *= 2
	}
	return sendMouse(f, 0)
}

func (d *winDesktop) Wheel(dx, dy int) error {
	if err := guardMouse(); err != nil {
		return err
	}
	if dx != 0 {
		return sendMouse(0x1000, uint32(int32(dx*120)))
	}
	return sendMouse(0x0800, uint32(int32(dy*120)))
}

func (d *winDesktop) Cursor() (int, int) {
	x, y := cursor()
	return int(x), int(y)
}

var keyCodes = map[string]uint16{
	"ctrl": 0x11, "control": 0x11, "control_l": 0x11, "shift": 0x10, "shift_l": 0x10, "alt": 0x12, "alt_l": 0x12, "altgr": 0xA5, "alt_r": 0xA5,
	"super": 0x5B, "super_l": 0x5B, "win": 0x5B, "windows": 0x5B, "cmd": 0x5B, "meta": 0x5B,
	"return": 0x0D, "enter": 0x0D, "kp_enter": 0x0D, "tab": 0x09, "escape": 0x1B, "esc": 0x1B, "space": 0x20, "backspace": 0x08, "delete": 0x2E, "del": 0x2E, "insert": 0x2D,
	"home": 0x24, "end": 0x23, "page_up": 0x21, "pageup": 0x21, "prior": 0x21, "page_down": 0x22, "pagedown": 0x22, "next": 0x22,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28, "caps_lock": 0x14, "print": 0x2C, "menu": 0x5D,
	"plus": 0xBB, "minus": 0xBD, "comma": 0xBC, "period": 0xBE,
}

// Tasten im abgesetzten Block brauchen eine Markierung.
var extended = map[uint16]bool{0x21: true, 0x22: true, 0x23: true, 0x24: true, 0x25: true, 0x26: true, 0x27: true, 0x28: true, 0x2D: true, 0x2E: true, 0x5B: true, 0x5D: true, 0xA5: true, 0x2C: true}

func (d *winDesktop) Key(name string, down bool) error {
	if down {
		if err := guardKeys(); err != nil {
			return err
		}
	}
	low := strings.ToLower(name)
	vk, withShift := keyCodes[low], false
	if vk == 0 {
		var n int
		if _, err := fmt.Sscanf(low, "f%d", &n); err == nil && n >= 1 && n <= 24 && low == fmt.Sprintf("f%d", n) {
			vk = uint16(0x6F + n)
		} else if u := utf16.Encode([]rune(low)); len(u) == 1 {
			r, _, _ := pKeyScan.Call(uintptr(u[0]))
			if int16(r) == -1 {
				return fmt.Errorf("Die Taste %q gibt es auf deiner Tastatur nicht.", name)
			}
			vk, withShift = uint16(r&0xFF), r&0x100 != 0
		} else {
			return fmt.Errorf("Unknown key %q.", name)
		}
	}
	var fl uint32
	if extended[vk] {
		fl = 1
	}
	in := []input{{kind: 1, vk: vk, flags: fl}}
	if !down {
		in[0].flags |= 2
	}
	if withShift && down {
		in = append([]input{{kind: 1, vk: shift}}, in...)
	} else if withShift {
		in = append(in, input{kind: 1, vk: shift, flags: 2})
	}
	return sendInput(in)
}

func (d *winDesktop) TypeRaw(text string) error {
	if err := guardKeys(); err != nil {
		return err
	}
	for _, c := range utf16.Encode([]rune(strings.ReplaceAll(text, "\r\n", "\n"))) {
		in := []input{{kind: 1, scan: c, flags: 4}, {kind: 1, scan: c, flags: 4 | 2}}
		if c == '\n' || c == '\t' {
			vk := map[uint16]uint16{'\n': 0x0D, '\t': 0x09}[c]
			in = []input{{kind: 1, vk: vk}, {kind: 1, vk: vk, flags: 2}}
		}
		if err := sendInput(in); err != nil {
			return errors.New("Windows blockiert das Tippen in diesem Fenster.")
		}
		time.Sleep(3 * time.Millisecond)
	}
	return nil
}

// ---- Fenster ----

func (d *winDesktop) Windows() []string {
	var out []string
	for _, w := range windowsList() {
		if !ignored(w) {
			out = append(out, w.proc+" | "+shorten(w.title, 120))
		}
	}
	return out
}

func (d *winDesktop) OpenSpotify() error { _, _, err := d.openSpotify(); return err }

func (d *winDesktop) ShowSelf() {
	for _, w := range windowsList() {
		if w.title == windowTitle {
			focusWindow(w.h)
			return
		}
	}
}

func (d *winDesktop) HideSelf() {
	for _, w := range windowsList() {
		if w.title == windowTitle {
			pShowWindow.Call(uintptr(w.h), 6)
		}
	}
}

// ---- Papierkorb ----

func (d *winDesktop) Trash(paths []string) error {
	var from []uint16
	for _, p := range paths {
		u, err := windows.UTF16FromString(p)
		if err != nil {
			return err
		}
		from = append(from, u...)
	}
	from = append(from, 0)
	op := struct {
		hwnd     uintptr
		fn       uint32
		from, to *uint16
		flags    uint16
		aborted  int32
		names    uintptr
		title    *uint16
	}{fn: 3 /* FO_DELETE */, from: &from[0],
		// ALLOWUNDO: Papierkorb. WANTNUKEWARNING: Windows fragt selbst nach, falls
		// etwas nicht in den Papierkorb passt und endgültig weg wäre.
		flags: 0x40 | 0x10 | 0x4000}
	return withCOM(func() error {
		r, _, _ := pFileOperation.Call(uintptr(unsafe.Pointer(&op)))
		if r != 0 {
			return errors.New("Windows konnte das nicht in den Papierkorb legen. Vielleicht ist eine Datei noch offen.")
		}
		if op.aborted != 0 {
			return errors.New("Das Löschen wurde abgebrochen.")
		}
		return nil
	})
}

// ---- Befehle ----

func (d *winDesktop) Command(ctx context.Context, script, dir string) (string, error) {
	if len(script) > 12000 {
		return "", errors.New("Der Befehl ist zu lang. Leg ihn als Datei an.")
	}
	h := hidden(system32(`WindowsPowerShell\v1.0\powershell.exe`))
	c := exec.CommandContext(ctx, h.Path, "-NoProfile", "-NonInteractive", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8\n"+script)
	c.SysProcAttr, c.Dir = h.SysProcAttr, dir
	c.Cancel = func() error { // auch alles beenden, was der Befehl gestartet hat
		_ = hidden(system32("taskkill.exe"), "/T", "/F", "/PID", fmt.Sprint(c.Process.Pid)).Run()
		return c.Process.Kill()
	}
	c.WaitDelay = 3 * time.Second
	b, err := c.CombinedOutput()
	return strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r\n", "\n"), err
}

// ---- Anzeige ----

type meter struct {
	mu          sync.Mutex
	idle, total uint64
	procs       map[uint32]uint64 // Rechenzeit je Prozess beim letzten Mal
}

func ticks(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }

func (d *winDesktop) Stats() Stats {
	d.meter.mu.Lock()
	defer d.meter.mu.Unlock()
	m := &d.meter
	var s Stats

	var i, k, u windows.Filetime
	pSysTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	idle, total := ticks(i), ticks(k)+ticks(u) // Kernelzeit enthält die Leerlaufzeit
	span := total - m.total
	if m.total != 0 && span > 0 {
		s.CPU = max(0, min(100, 100-int((idle-m.idle)*100/span)))
	}
	m.idle, m.total = idle, total
	s.RAM = memoryLoad()
	if free, all := diskSpace(); all > 0 {
		s.Disk = int(100 - free*100/all)
	}
	if w, ok := spotifyWindow(); ok && playing(w.title) {
		s.Music = w.title
	}

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return s
	}
	defer windows.CloseHandle(snap)
	type sum struct{ cpu, mem uint64 }
	sums, now := map[string]*sum{}, map[uint32]uint64{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue
		}
		var c, x, pk, pu windows.Filetime
		used := uint64(0)
		if windows.GetProcessTimes(h, &c, &x, &pk, &pu) == nil {
			used = ticks(pk) + ticks(pu)
		}
		pm := struct {
			cb, faults uint32
			v          [8]uintptr
		}{}
		pm.cb = uint32(unsafe.Sizeof(pm))
		pProcMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&pm)), uintptr(pm.cb))
		windows.CloseHandle(h)
		n := strings.TrimSuffix(strings.ToLower(windows.UTF16ToString(e.ExeFile[:])), ".exe")
		if sums[n] == nil {
			sums[n] = &sum{}
		}
		sums[n].mem += uint64(pm.v[1])
		now[e.ProcessID] = used
		if old, ok := m.procs[e.ProcessID]; ok && used > old {
			sums[n].cpu += used - old
		}
	}
	m.procs = now
	for n, v := range sums {
		p := Proc{Name: n, MB: int(v.mem >> 20)}
		if span > 0 {
			p.CPU = min(100, int(v.cpu*100/span))
		}
		s.Procs = append(s.Procs, p)
	}
	slices.SortFunc(s.Procs, func(a, b Proc) int { return (b.CPU*200 + b.MB) - (a.CPU*200 + a.MB) })
	s.Procs = s.Procs[:min(6, len(s.Procs))]
	return s
}

func memoryLoad() int {
	var m struct {
		Length, Load uint32
		Total, Avail uint64
		_            [5]uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMemStatus.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return int(m.Load)
}

func systemDrive() string {
	if d := os.Getenv("SystemDrive"); d != "" {
		return d
	}
	return "C:"
}

func diskSpace() (free, total uint64) {
	var all uint64
	if p, err := windows.UTF16PtrFromString(systemDrive() + `\`); err == nil {
		_ = windows.GetDiskFreeSpaceEx(p, &free, &total, &all)
	}
	return free, total
}
