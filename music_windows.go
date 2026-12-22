package main

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"
)

func spotifyWindow() (window, bool) {
	for _, w := range windowsList() {
		if w.proc == "spotify" {
			return w, true
		}
	}
	return window{}, false
}

// playing: Spotify zeigt beim Abspielen "Künstler - Titel" als Fenstertitel,
// sonst nur seinen eigenen Namen.
func playing(title string) bool { return strings.Contains(title, " - ") }

func waitSpotify(d time.Duration, ok func(window) bool) (window, bool) {
	end := time.Now().Add(d)
	for {
		w, there := spotifyWindow()
		if there && ok(w) {
			return w, true
		}
		if time.Now().After(end) {
			return w, false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func appCommand(w window, cmd uintptr) {
	pPostMessage.Call(uintptr(w.h), 0x0319 /* WM_APPCOMMAND */, uintptr(w.h), cmd<<16)
}

const (
	cmdPlayPause = 14
	cmdPlay      = 46
	cmdPause     = 47
)

func (d *winDesktop) openSpotify() (w window, fresh bool, err error) {
	if w, ok := spotifyWindow(); ok {
		return w, false, nil
	}
	started := false
	for _, a := range d.Apps() {
		if simplify(a.Name) == "spotify" {
			started = shellOpen(a.ID) == nil
			break
		}
	}
	any := func(window) bool { return true }
	if started {
		if w, ok := waitSpotify(8*time.Second, any); ok {
			return w, true, nil
		}
	}
	if shellOpen("spotify:") != nil && !started {
		_ = shellOpen("https://open.spotify.com")
		return w, false, errors.New("Spotify ist auf deinem PC nicht installiert. Ich habe die Webseite geöffnet, dort musst du selbst auf Play klicken.")
	}
	w, ok := waitSpotify(20*time.Second, any)
	if !ok {
		return w, false, errors.New("Spotify ist gestartet, aber ich sehe kein Fenster davon. Bist du dort angemeldet?")
	}
	return w, true, nil
}

func (d *winDesktop) PlayMusic(query, _ string) (string, error) {
	w, fresh, err := d.openSpotify()
	if err != nil {
		return "", err
	}
	if fresh {
		time.Sleep(3 * time.Second) // Spotify lädt nach dem Fenster noch
		w, _ = spotifyWindow()
	}
	if query == "" {
		if playing(w.title) {
			return "Läuft schon: " + w.title + ".", nil
		}
		steps := []func(window){
			func(w window) { appCommand(w, cmdPlay) },
			func(w window) { appCommand(w, cmdPlayPause) },
			func(window) { press(0xB3) },
			func(w window) { appCommand(w, cmdPlay) },
		}
		for i, step := range steps {
			step(w)
			if w, ok := waitSpotify(2500*time.Millisecond, func(w window) bool { return playing(w.title) }); ok {
				log.Print("Musik gestartet mit Schritt ", i+1)
				return "Läuft: " + w.title + ".", nil
			}
		}
		query = "liked" // nichts zum Fortsetzen da: Lieblingssongs nehmen
	}

	uri, words := "spotify:search:"+url.PathEscape(query), searchWords(query)
	if query == "liked" {
		uri, words = "spotify:collection:tracks", []string{"lieblingssongs", "liked songs"}
	}
	before := w.title
	if err := shellOpen(uri); err != nil {
		return "", errors.New("Spotify nimmt meine Suche nicht an.")
	}
	time.Sleep(1200 * time.Millisecond)
	if w, ok := spotifyWindow(); ok {
		focusWindow(w.h)
		name, err := clickPlay(w, words)
		if err == nil {
			if w, ok := waitSpotify(7*time.Second, func(w window) bool { return playing(w.title) && w.title != before }); ok {
				return "Läuft: " + w.title + ".", nil
			}
			if w, ok := spotifyWindow(); ok && playing(w.title) {
				return "Läuft: " + w.title + ".", nil
			}
			log.Printf("Spotify: %q geklickt, aber es spielt nichts", name)
		} else {
			log.Print("Spotify: ", err)
		}
	}
	if query == "liked" {
		return "", errors.New("Spotify ist offen, aber die Musik startet nicht. Klick einmal selbst auf Play, danach kann ich weitermachen.")
	}
	return "", fmt.Errorf("Ich habe „%s“ in Spotify gesucht, konnte es aber nicht starten. Klick bitte einmal selbst auf Play.", query)
}

func searchWords(q string) []string {
	var out []string
	all := strings.Fields(strings.ToLower(q))
	for _, w := range all {
		if len(w) > 2 && w != "von" && w != "und" && w != "the" && w != "die" && w != "der" && w != "das" {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// Klickt den Abspielen-Knopf über die Bedienungshilfen von Windows, also ohne
// Mausbewegung. Es zählt nur ein Knopf, dessen Name zur Suche passt.
const clickScript = `$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
$h=[IntPtr][int64]$env:JARVIS_HWND
$words=@($env:JARVIS_WORDS -split '\|' | Where-Object {$_})
$need=[Math]::Ceiling($words.Count/2)
$cond=New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::Button)
$start=Get-Date; $names=@()
while(((Get-Date)-$start).TotalSeconds -lt 12){
  $best=$null; $bestScore=0; $names=@()
  try {
    $root=[System.Windows.Automation.AutomationElement]::FromHandle($h)
    foreach($b in $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,$cond)){
      $n=[string]$b.Current.Name
      if(-not $n){continue}
      $names+=$n; $l=$n.ToLowerInvariant()
      if($l -notmatch '^(play|wiedergabe|wiedergeben|abspielen) .+' -and $l -notmatch '.+ (abspielen|wiedergeben)$'){continue}
      $s=0; foreach($w in $words){ if($l.Contains($w)){$s++} }
      if($s -gt $bestScore){$bestScore=$s;$best=$b}
    }
    if(((Get-Date)-$start).TotalSeconds -gt 7){$need=1}
    if($best -and $bestScore -ge $need){
      $n=[string]$best.Current.Name
      $best.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
      "OK " + $n; exit 0
    }
  } catch { $names+=('Fehler: '+$_.Exception.Message) }
  Start-Sleep -Milliseconds 500
}
"NEIN " + (($names | Select-Object -First 40) -join ' / ')`

func powershell(script string, env ...string) (string, error) {
	c := hidden(system32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), env...)
	t := time.AfterFunc(25*time.Second, func() {
		if c.Process != nil {
			_ = c.Process.Kill()
		}
	})
	defer t.Stop()
	out, err := c.Output()
	return strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")), err
}

func clickPlay(w window, words []string) (string, error) {
	out, err := powershell(clickScript, fmt.Sprintf("JARVIS_HWND=%d", uintptr(w.h)), "JARVIS_WORDS="+strings.Join(words, "|"))
	if err != nil {
		return "", fmt.Errorf("Klick nicht möglich: %w", err)
	}
	if name, ok := strings.CutPrefix(out, "OK "); ok {
		return name, nil
	}
	return "", errors.New("kein passender Play-Knopf. " + out)
}

func (d *winDesktop) PauseMusic(pause bool) (string, error) {
	w, there := spotifyWindow()
	if !pause {
		if there {
			return d.PlayMusic("", "")
		}
		press(0xB3)
		return "Weiter geht's.", nil
	}
	if there && playing(w.title) {
		for _, c := range []uintptr{cmdPause, cmdPlayPause} {
			appCommand(w, c)
			if _, ok := waitSpotify(2*time.Second, func(w window) bool { return !playing(w.title) }); ok {
				return "Pause.", nil
			}
		}
	}
	press(0xB3)
	return "Pause.", nil
}
