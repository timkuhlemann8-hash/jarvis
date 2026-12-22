// Jarvis – ein persönlicher Sprachassistent für den eigenen PC.
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" { // Probelauf vor einem Update
		fmt.Println(version)
		return
	}
	background := slices.Contains(os.Args[1:], "--hintergrund")
	dir := dataDir()
	cfg, err := loadConfig(dir)
	if err != nil {
		fatal("Jarvis kann seine Einstellungen nicht speichern: " + err.Error())
	}
	if installSelf(cfg) { // die fest installierte Kopie übernimmt
		return
	}
	window := func(small bool) { showWindow("http://"+localAddr+"/#k="+cfg.View().LocalToken, dir, small) }
	show := func() { window(false) }

	l, err := net.Listen("tcp", localAddr)
	for i := 0; err != nil && i < 40; i++ {
		if !slices.Contains(os.Args[1:], "--nach-update") && alreadyRunning() {
			show() // zweiter Klick auf das Symbol: nur das Fenster zeigen
			return
		}
		time.Sleep(250 * time.Millisecond) // die alte Version beendet sich gerade
		l, err = net.Listen("tcp", localAddr)
	}
	if err != nil {
		fatal("Port 8765 ist belegt. Bitte starte den PC neu und versuch es noch einmal.")
	}
	openLog(dir)

	j := newJarvis(cfg, newDesktop(), &Hub{clients: map[chan Event]bool{}, onEmpty: func() { go show() }})
	exe, _ := os.Executable()
	upd := &updater{feed: feed, exe: exe, start: startUpdated, probe: probeExe, idle: j.idle, quit: exit,
		found: func(v string) { j.hub.notify(Event{Type: "update", Text: v}) }}
	s := &Server{j: j, quit: exit, upd: upd}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { log.Fatal(srv.Serve(l)) }()
	go j.pc.Apps() // Programmliste vorladen
	go upd.loop()
	if !background {
		go show()
	} else if cfg.View().Wake { // zum Zuhören braucht es das Fenster, aber nur klein in der Taskleiste
		go window(true)
	}
	run(show, func() { // Strg+Alt+J: zuhören, oder abbrechen, wenn gerade etwas läuft
		if j.Stop() {
			go show()
			return
		}
		j.hub.send(Event{Type: "listen"})
		go show()
	})
}

func alreadyRunning() bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get("http://" + localAddr + "/api/ping")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 16))
	return string(b) == "jarvis"
}
