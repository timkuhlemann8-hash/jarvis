package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---- Kleinstes COM: Verknüpfungen und Taskleisten-Eigenschaften ----

var (
	shell32       = windows.NewLazySystemDLL("shell32.dll")
	ole32         = windows.NewLazySystemDLL("ole32.dll")
	pCoCreate     = ole32.NewProc("CoCreateInstance")
	pWindowProps  = shell32.NewProc("SHGetPropertyStoreForWindow")
	clsShellLink  = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLink  = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersist    = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPropStore  = windows.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	fmtidAppModel = windows.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

const appID = "Jarvis.Assistent"

type comObj struct{ vtbl *[32]uintptr }

func (o *comObj) call(i int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("COM-Fehler 0x%08X", uint32(r))
	}
	return nil
}
func (o *comObj) release() { syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o))) }
func (o *comObj) query(iid *windows.GUID) (*comObj, error) {
	var out *comObj
	err := o.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

// withCOM führt f auf einem Thread aus, auf dem die Windows-Shell bereit ist.
func withCOM(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || err == syscall.Errno(1) {
		defer windows.CoUninitialize()
	}
	return f()
}

func setProp(store *comObj, pid uint32, value string) error {
	key := struct {
		fmtid windows.GUID
		pid   uint32
	}{fmtidAppModel, pid}
	p, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return err
	}
	v := struct {
		vt uint16
		_  [3]uint16
		p  *uint16
		_  uintptr
	}{vt: 31 /* VT_LPWSTR */, p: p}
	err = store.call(6, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&v)))
	runtime.KeepAlive(p)
	return err
}

// brandWindow sorgt dafür, dass das Fenster in der Taskleiste Jarvis gehört:
// Anheften startet dann Jarvis.exe und nicht bloß den Browser.
func brandWindow(h windows.HWND, exe string) error {
	return withCOM(func() error {
		var store *comObj
		r, _, _ := pWindowProps.Call(uintptr(h), uintptr(unsafe.Pointer(&iidPropStore)), uintptr(unsafe.Pointer(&store)))
		if int32(r) < 0 || store == nil {
			return fmt.Errorf("Fenster-Eigenschaften nicht erreichbar (0x%08X)", uint32(r))
		}
		defer store.release()
		return errors.Join(setProp(store, 5, appID), setProp(store, 2, `"`+exe+`"`), setProp(store, 4, "Jarvis"), setProp(store, 3, exe+",0"), store.call(7))
	})
}

func makeShortcut(lnk, exe string) error {
	return withCOM(func() error {
		var link *comObj
		r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link)))
		if int32(r) < 0 || link == nil {
			return fmt.Errorf("Verknüpfung nicht möglich (0x%08X)", uint32(r))
		}
		defer link.release()
		var keep []*uint16 // bis zum Ende festhalten, Windows bekommt nur Adressen
		defer func() { runtime.KeepAlive(keep) }()
		str := func(s string) uintptr {
			p, _ := windows.UTF16PtrFromString(s)
			keep = append(keep, p)
			return uintptr(unsafe.Pointer(p))
		}
		if err := errors.Join(link.call(20, str(exe)), link.call(17, str(exe), 0), link.call(9, str(filepath.Dir(exe))), link.call(7, str("Jarvis"))); err != nil {
			return err
		}
		if store, err := link.query(&iidPropStore); err == nil {
			if err := errors.Join(setProp(store, 5, appID), store.call(7)); err != nil {
				log.Print("Verknüpfung ohne Kennung: ", err)
			}
			store.release()
		}
		file, err := link.query(&iidPersist)
		if err != nil {
			return err
		}
		defer file.release()
		return file.call(6, str(lnk), 1)
	})
}

// ---- Feste Installation ----

func installPath() string {
	return filepath.Join(os.Getenv("LocalAppData"), "Programs", "Jarvis", "Jarvis.exe")
}

func startMenuLink() string {
	return filepath.Join(os.Getenv("AppData"), `Microsoft\Windows\Start Menu\Programs\Jarvis.lnk`)
}

func start(exe string, args ...string) error {
	c := exec.Command(exe, args...)
	c.Dir = filepath.Dir(exe)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func startUpdated(exe string, quiet bool) error {
	if quiet { // niemandem ein Fenster vor die Nase setzen
		return start(exe, "--nach-update", "--hintergrund")
	}
	return start(exe, "--nach-update")
}

// installSelf kopiert Jarvis beim ersten Start an einen festen Platz und legt
// die Symbole an. true: Die installierte Kopie läuft, dieses Programm endet.
func installSelf(cfg *Config) bool {
	exe, err := os.Executable()
	if err != nil || os.Getenv("JARVIS_PORTABLE") != "" || os.Getenv("LocalAppData") == "" {
		return false
	}
	target := installPath()
	installed := cfg.View().Installed
	if strings.EqualFold(exe, target) {
		time.AfterFunc(8*time.Second, func() { _ = os.Remove(target + ".alt") })
		if installed != version {
			makeLinks(target)
			_ = cfg.Update(func(c *Config) { c.Installed = version })
		}
		return false
	}
	if _, err := os.Stat(target); err == nil && installed != "" && !newer(version, installed) {
		return start(target, os.Args[1:]...) == nil // gleiche oder ältere Datei: nichts überschreiben
	}

	older := otherCopies(exe)
	if alreadyRunning() {
		req, _ := http.NewRequest("POST", "http://"+localAddr+"/api/quit", strings.NewReader("{}"))
		req.Header.Set("X-Jarvis-Token", cfg.View().LocalToken)
		if r, err := http.DefaultClient.Do(req); err == nil {
			io.Copy(io.Discard, r.Body)
			r.Body.Close()
		}
		for i := 0; i < 40 && alreadyRunning(); i++ {
			time.Sleep(200 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return false
	}
	if err := replaceFile(target, data); err != nil {
		return false // dann läuft Jarvis eben von hier
	}
	// Symbole, die noch auf eine alte Kopie zeigen, starten so ebenfalls die neue.
	for _, p := range older {
		if !strings.EqualFold(p, target) {
			_ = replaceFile(p, data)
		}
	}
	return start(target, append(os.Args[1:], "--nach-update")...) == nil
}

func makeLinks(exe string) {
	links := []string{startMenuLink()}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil {
		links = append(links, filepath.Join(p, "Jarvis.lnk"))
	}
	for _, l := range links {
		if err := makeShortcut(l, exe); err != nil {
			log.Print("Symbol: ", err)
		}
	}
}

// otherCopies findet laufende ältere Jarvis.exe.
func otherCopies(self string) []string {
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(s)
	var out []string
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "Jarvis.exe") || e.ProcessID == uint32(os.Getpid()) {
			continue
		}
		p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) == nil {
			// Nur echte Jarvis-Dateien anfassen, keine fremden Programme gleichen Namens.
			path := windows.UTF16ToString(buf[:n])
			if b, err := os.ReadFile(path); err == nil && !strings.EqualFold(path, self) && bytes.Contains(b, []byte("X-Jarvis-Token")) {
				out = append(out, path)
			}
		}
		windows.CloseHandle(p)
	}
	return out
}
