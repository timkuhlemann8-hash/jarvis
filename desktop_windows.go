package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	_ "embed"

	"fyne.io/systray"
	"github.com/kbinani/screenshot"
	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed icon.ico
var trayIcon []byte

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")

	pKeybd       = user32.NewProc("keybd_event")
	pLock        = user32.NewProc("LockWorkStation")
	pPostMessage = user32.NewProc("PostMessageW")
	pWindowText  = user32.NewProc("GetWindowTextW")
	pForeground  = user32.NewProc("SetForegroundWindow")
	pShowWindow  = user32.NewProc("ShowWindow")
	pIsIconic    = user32.NewProc("IsIconic")
	pRegHotKey   = user32.NewProc("RegisterHotKey")
	pUnregHotKey = user32.NewProc("UnregisterHotKey")
	pPostThread  = user32.NewProc("PostThreadMessageW")
	pGetMessage  = user32.NewProc("GetMessageW")
	pOpenClip    = user32.NewProc("OpenClipboard")
	pCloseClip   = user32.NewProc("CloseClipboard")
	pEmptyClip   = user32.NewProc("EmptyClipboard")
	pSetClip     = user32.NewProc("SetClipboardData")
	pGlobalAlloc = kernel32.NewProc("GlobalAlloc")
	pGlobalLock  = kernel32.NewProc("GlobalLock")
	pGlobalUnl   = kernel32.NewProc("GlobalUnlock")
	pGlobalFree  = kernel32.NewProc("GlobalFree")
	pMove        = kernel32.NewProc("RtlMoveMemory")
	pMemStatus   = kernel32.NewProc("GlobalMemoryStatusEx")
	pPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	pSysTimes    = kernel32.NewProc("GetSystemTimes")
	pSuspend     = powrprof.NewProc("SetSuspendState")
)

const windowTitle = "J.A.R.V.I.S."

type winDesktop struct {
	mu     sync.Mutex
	apps   []App
	loaded time.Time
}

func newDesktop() Desktop { return &winDesktop{} }

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

func system32(name string) string {
	d, err := windows.GetSystemDirectory()
	if err != nil {
		d = `C:\Windows\System32`
	}
	return filepath.Join(d, name)
}

func shellOpen(target string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return withCOM(func() error { return windows.ShellExecute(0, nil, t, nil, nil, windows.SW_SHOWNORMAL) })
}

// ---- Programme ----

func (d *winDesktop) Apps() []App {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.apps) > 0 && time.Since(d.loaded) < 10*time.Minute {
		return d.apps
	}
	apps := startApps()
	if len(apps) == 0 {
		apps = startMenuLinks()
	}
	if len(apps) > 0 {
		d.apps, d.loaded = apps, time.Now()
	}
	return d.apps
}

func startApps() []App {
	out, err := powershell("[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-StartApps | ForEach-Object { $_.Name + [char]9 + $_.AppID }")
	if err != nil {
		log.Print("Programmliste: ", err)
		return nil
	}
	var apps []App
	for _, l := range strings.Split(out, "\n") {
		name, id, ok := strings.Cut(strings.TrimSpace(l), "\t")
		if ok && name != "" && !strings.Contains(id, "://") { // Weblinks im Startmenü überspringen
			apps = append(apps, App{name, `shell:AppsFolder\` + id})
		}
	}
	return apps
}

func startMenuLinks() []App {
	var apps []App
	for _, base := range []string{os.Getenv("ProgramData"), os.Getenv("AppData")} {
		if base == "" {
			continue
		}
		_ = filepath.WalkDir(filepath.Join(base, `Microsoft\Windows\Start Menu\Programs`), func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".lnk") {
				apps = append(apps, App{strings.TrimSuffix(e.Name(), filepath.Ext(p)), p})
			}
			return nil
		})
	}
	return apps
}

func windowTextOf(h windows.HWND) string {
	buf := make([]uint16, 512)
	pWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func processName(h windows.HWND) string {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(h, &pid); err != nil {
		return ""
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n]))), ".exe")
}

type window struct {
	h           windows.HWND
	title, proc string
}

var enumMu sync.Mutex
var enumOut []window
var enumCB = syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
	if windows.IsWindowVisible(h) && !cloaked(h) {
		if t := windowTextOf(h); t != "" {
			enumOut = append(enumOut, window{h, t, processName(h)})
		}
	}
	return 1
})

func windowsList() []window {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumOut = nil
	_ = windows.EnumWindows(enumCB, nil)
	return enumOut
}

// Prozessnamen, die anders heißen als das Programm.
var processNames = map[string]string{
	"word": "winword", "powerpoint": "powerpnt", "edge": "msedge", "microsoftedge": "msedge", "googlechrome": "chrome",
	"premiere": "adobepremierepro", "rechner": "calculatorapp", "taschenrechner": "calculatorapp", "editor": "notepad",
	"einstellungen": "systemsettings", "vscode": "code", "visualstudiocode": "code",
}

func (d *winDesktop) CloseApp(name string) (int, error) {
	q := simplify(name)
	if len(q) < 2 {
		return 0, errors.New("Welches Programm soll ich schließen?")
	}
	hits := matching(name)
	for _, w := range hits {
		pPostMessage.Call(uintptr(w.h), 0x0010 /* WM_CLOSE */, 0, 0)
	}
	return len(hits), nil
}

func (d *winDesktop) OpenURL(u string) error  { return shellOpen(u) }
func (d *winDesktop) OpenPath(p string) error { return shellOpen(p) }

func (d *winDesktop) Folder(name string) string {
	ids := map[string]*windows.KNOWNFOLDERID{
		"desktop": windows.FOLDERID_Desktop, "downloads": windows.FOLDERID_Downloads, "dokumente": windows.FOLDERID_Documents,
		"bilder": windows.FOLDERID_Pictures, "videos": windows.FOLDERID_Videos, "musik": windows.FOLDERID_Music,
	}
	id, ok := ids[strings.ToLower(name)]
	if !ok {
		return ""
	}
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return ""
	}
	return p
}

// ---- Tasten ----

func press(keys ...byte) {
	const ext, up = 1, 2
	for _, k := range keys {
		pKeybd.Call(uintptr(k), 0, ext, 0)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		pKeybd.Call(uintptr(keys[i]), 0, ext|up, 0)
	}
}

func (d *winDesktop) Volume(mode string, v int) error {
	const mute, down, up = 0xAD, 0xAE, 0xAF // ein Druck = 2 %
	repeat := func(k byte, n int) {
		for range n {
			press(k)
		}
	}
	switch mode {
	case "set":
		repeat(down, 50)
		repeat(up, v/2)
	case "up":
		repeat(up, max(1, v/2))
	case "down":
		repeat(down, max(1, v/2))
	case "mute":
		press(mute)
	}
	return nil
}

func (d *winDesktop) Media(c string) error {
	press(map[string]byte{"next": 0xB0, "previous": 0xB1, "play_pause": 0xB3}[c])
	return nil
}

func (d *winDesktop) ShowDesktop() error { press(0x5B, 'D'); return nil }

func (d *winDesktop) Power(c string) error {
	switch c {
	case "lock":
		if r, _, err := pLock.Call(); r == 0 {
			return err
		}
		return nil
	case "sleep":
		if r, _, err := pSuspend.Call(0, 0, 0); r == 0 {
			return err
		}
		return nil
	case "shutdown":
		return hidden(system32("shutdown.exe"), "/s", "/t", "20").Run()
	case "restart":
		return hidden(system32("shutdown.exe"), "/r", "/t", "20").Run()
	case "cancel":
		return hidden(system32("shutdown.exe"), "/a").Run()
	}
	return errors.New("unbekannt")
}

// ---- Zwischenablage ----

func (d *winDesktop) SetClipboard(text string) error {
	u, err := windows.UTF16FromString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n"))
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ok := false
	for range 20 { // kurz belegt, wenn ein anderes Programm gerade kopiert
		if r, _, _ := pOpenClip.Call(0); r != 0 {
			ok = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ok {
		return errors.New("Die Zwischenablage ist gerade belegt.")
	}
	defer pCloseClip.Call()
	pEmptyClip.Call()
	size := uintptr(len(u) * 2)
	h, _, err := pGlobalAlloc.Call(2 /* GMEM_MOVEABLE */, size)
	if h == 0 {
		return err
	}
	p, _, err := pGlobalLock.Call(h)
	if p == 0 {
		pGlobalFree.Call(h)
		return err
	}
	pMove.Call(p, uintptr(unsafe.Pointer(&u[0])), size)
	pGlobalUnl.Call(h)
	if r, _, err := pSetClip.Call(13 /* CF_UNICODETEXT */, h); r == 0 {
		pGlobalFree.Call(h)
		return err
	}
	return nil
}

// ---- Bildschirm und Zustand ----

func (d *winDesktop) Screenshot() ([]byte, error) {
	if screenshot.NumActiveDisplays() == 0 {
		return nil, errors.New("Ich sehe keinen Bildschirm.")
	}
	img, err := screenshot.CaptureDisplay(0)
	if err != nil {
		return nil, errors.New("Der Bildschirm lässt sich gerade nicht aufnehmen. Vielleicht ist der PC gesperrt.")
	}
	var src image.Image = img
	if w := img.Bounds().Dx(); w > 1568 {
		dst := image.NewRGBA(image.Rect(0, 0, 1568, img.Bounds().Dy()*1568/w))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		src = dst
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, src, &jpeg.Options{Quality: 82})
	return b.Bytes(), err
}

func cpuLoad() int {
	read := func() (idle, total uint64) {
		var i, k, u windows.Filetime
		pSysTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
		v := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
		return v(i), v(k) + v(u) // Kernelzeit enthält die Leerlaufzeit
	}
	i1, t1 := read()
	time.Sleep(400 * time.Millisecond)
	i2, t2 := read()
	if t2 <= t1 {
		return 0
	}
	return max(0, min(100, 100-int((i2-i1)*100/(t2-t1))))
}

func (d *winDesktop) Status() (string, error) {
	s := fmt.Sprintf("Prozessor bei %d Prozent", cpuLoad())
	var m struct {
		Length, Load uint32
		Total, Avail uint64
		_            [5]uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMemStatus.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		s += fmt.Sprintf(", Arbeitsspeicher bei %d Prozent", m.Load)
	}
	var free, total, all uint64
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	if p, err := windows.UTF16PtrFromString(drive + `\`); err == nil && windows.GetDiskFreeSpaceEx(p, &free, &total, &all) == nil {
		s += fmt.Sprintf(". Auf %s sind noch %d Gigabyte frei", drive, free>>30)
	}
	var p struct {
		AC, Flag, Percent, Saver byte
		Life, Full               uint32
	}
	if r, _, _ := pPowerStatus.Call(uintptr(unsafe.Pointer(&p))); r != 0 && p.Flag&128 == 0 && p.Percent <= 100 {
		s += fmt.Sprintf(". Akku bei %d Prozent", p.Percent)
		if p.AC == 1 {
			s += ", am Strom"
		}
	}
	return s + ".", nil
}

// ---- Autostart ----

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartValue() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return `"` + exe + `" --hintergrund`
}

func (d *winDesktop) Autostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Jarvis")
	return err == nil && v == autostartValue()
}

func (d *winDesktop) SetAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue("Jarvis", autostartValue())
	}
	return k.DeleteValue("Jarvis")
}

// ---- Schlüssel verschlüsseln (Windows DPAPI) ----

func blob(b []byte) *windows.DataBlob {
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(o windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(o.Data)))
	return bytes.Clone(unsafe.Slice(o.Data, o.Size))
}

func protect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(b), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(out), nil
}

func unprotect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(b), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(out), nil
}

// ---- Fenster, Symbol, Tastenkürzel ----

func browserPath() string {
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("LocalAppData"), `Google\Chrome\Application\chrome.exe`),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func showWindow(url, dir string) {
	for _, w := range windowsList() {
		if w.title == windowTitle {
			focusWindow(w.h)
			return
		}
	}
	if p := browserPath(); p != "" {
		c := exec.Command(p, "--app="+url, "--user-data-dir="+filepath.Join(dir, "fenster"),
			"--no-first-run", "--no-default-browser-check", "--autoplay-policy=no-user-gesture-required", "--window-size=480,820")
		if c.Start() == nil {
			go c.Wait()
			brandSoon()
			return
		}
	}
	if err := shellOpen(url); err != nil {
		log.Print("Fenster: ", err)
	}
}

// brandSoon wartet auf das neue Fenster. Der Browser setzt beim Start eigene
// Taskleisten-Angaben, deshalb wird mehrmals nachgelegt.
func brandSoon() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	begin, hits := time.Now(), 0
	for time.Since(begin) < 20*time.Second && hits < 6 {
		for _, w := range windowsList() {
			if w.title == windowTitle {
				if err := brandWindow(w.h, exe); err != nil {
					log.Print("Taskleiste: ", err)
				}
				hits++
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
}

var (
	hotkeyThread atomic.Uint32
	hotkeyFree   = make(chan struct{})
)

func hotkeyLoop(f func()) {
	runtime.LockOSThread()
	const ctrlAltNoRepeat = 0x4000 | 0x2 | 0x1
	for i := 0; ; i++ { // vielleicht hat ein anderes Programm das Kürzel gerade noch
		r, _, err := pRegHotKey.Call(0, 1, ctrlAltNoRepeat, 'J')
		if r != 0 {
			break
		}
		if i == 3 {
			log.Print("Tastenkürzel noch belegt: ", err)
		}
		time.Sleep(min(time.Duration(i+1)*500*time.Millisecond, 15*time.Second))
	}
	hotkeyThread.Store(windows.GetCurrentThreadId())
	var m struct {
		Hwnd           uintptr
		Message        uint32
		WParam, LParam uintptr
		Time           uint32
		X, Y           int32
		Private        uint32
	}
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			pUnregHotKey.Call(0, 1)
			close(hotkeyFree)
			return
		}
		if m.Message == 0x0312 { // WM_HOTKEY
			f()
		}
	}
}

// exit gibt das Tastenkürzel frei, damit es nach einem Update die neue Version bekommt.
func exit() {
	if id := hotkeyThread.Load(); id != 0 {
		if r, _, _ := pPostThread.Call(uintptr(id), 0x0012, 0, 0); r != 0 { // WM_QUIT
			select {
			case <-hotkeyFree:
			case <-time.After(time.Second):
			}
		}
	}
	os.Exit(0)
}

func run(show, listen func()) {
	go hotkeyLoop(listen)
	runtime.LockOSThread()
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTooltip("Jarvis (Strg+Alt+J)")
		systray.SetOnTapped(show)
		open := systray.AddMenuItem("Jarvis öffnen", "")
		quit := systray.AddMenuItem("Beenden", "")
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					show()
				case <-quit.ClickedCh:
					systray.Quit()
				}
			}
		}()
	}, exit)
}

func fatal(msg string) {
	t, _ := windows.UTF16PtrFromString(msg)
	c, _ := windows.UTF16PtrFromString("Jarvis")
	_, _ = windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}
