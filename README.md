# Jarvis

Persönlicher Sprachassistent für Windows, eine Go-Datei, Oberfläche in `web/`.

**Verstehen**
- `local.go`, `music.go` feste deutsche Befehle, kostenlos und ohne Internet
- `brain.go` freie Aufträge über Claude: Werkzeuge, Ablauf in mehreren Schritten, Kosten-Grenze

**Tun**
- `actions.go` der eine Weg (`Do`), über den jede Aktion läuft
- `policy.go` Rechte, Rückfragen, Stopp und Protokoll; ein neues Werkzeug braucht dort einen Bereich, sonst ist es verboten
- `files.go` Dateien, nur in den eigenen Ordnern · `computer.go` Bildschirm, Maus, Tastatur · `spotify.go` offizielle Spotify-Schnittstelle · `memory.go` Gedächtnis

**Windows**
- `input_windows.go` Maus, Tasten, Papierkorb, Befehle, Auslastung · `control_windows.go` Fenster · `music_windows.go` Spotify-Fenster · `shell_windows.go` Installation und Taskleiste
- `desktop_other.go` Attrappe zum Entwickeln

**Rundherum**
- `server.go` Oberfläche auf 127.0.0.1, nur mit Schlüssel · `web/` Oberfläche, `form.js` ist die Lichtform (WebGL), Schrift Host Grotesk (OFL)
- `config.go` Einstellungen; Claude-Schlüssel und Spotify-Zugang mit Windows verschlüsselt
- `update.go` holt neue Versionen selbst aus den Releases dieses Projekts

```bash
go test .
go run github.com/tc-hib/go-winres@latest make --arch amd64
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Jarvis.exe .
```

## Neue Version veröffentlichen

`version` in `update.go` und die Nummern in `winres/winres.json` erhöhen, `go-winres` wie oben ausführen, auf `main` pushen. GitHub testet, baut und veröffentlicht dann von allein (`.github/workflows/release.yml`), und jeder laufende Jarvis holt sich die Version innerhalb von etwa 30 Minuten.

Dafür muss dieses Projekt öffentlich sein. Wer hier schreiben darf, bestimmt, welches Programm auf dem PC läuft: Schreibrechte nur an Leute geben, denen du voll vertraust.
