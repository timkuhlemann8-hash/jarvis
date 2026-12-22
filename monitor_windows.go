package main

import (
	"errors"
	"image"
	"os"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/kbinani/screenshot"
	"golang.org/x/sys/windows"
)

var (
	pMetrics    = user32.NewProc("GetSystemMetrics")
	pProcMemory = kernel32.NewProc("K32GetProcessMemoryInfo")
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

func (d *winDesktop) ShowSelf() {
	for _, w := range windowsList() {
		if w.title == windowTitle {
			focusWindow(w.h)
			return
		}
	}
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
