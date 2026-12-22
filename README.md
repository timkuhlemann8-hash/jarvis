# Jarvis

Persönlicher Sprachassistent für Windows, eine Go-Datei, Oberfläche in `web/`.

Kostenlos: keine bezahlten Dienste, keine Konten, keine Schlüssel. Das soll so bleiben.

- `local.go`, `music.go` deutsche Befehle verstehen, `routines.go` fertige Abläufe
- `actions.go` der eine Weg (`Do`), über den jede Aktion läuft · `policy.go` Rechte, Rückfragen, Stopp und Protokoll
- `files.go` Verschieben, nur in den eigenen Ordnern · `screen.go` Bildschirmbild
- `control_windows.go` Fenster und Tasten · `monitor_windows.go` Auslastung · `music_windows.go` Spotify-Fenster · `shell_windows.go` Installation und Taskleiste
- `server.go` Oberfläche auf 127.0.0.1, nur mit Schlüssel · `web/` Oberfläche, `form.js` ist die Lichtform (WebGL), Schrift Host Grotesk (OFL)
- `update.go` holt neue Versionen selbst aus den Releases dieses Projekts
- `desktop_other.go` Attrappe zum Entwickeln

```bash
go test .
go run github.com/tc-hib/go-winres@latest make --arch amd64
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o Jarvis.exe .
```

## Neue Version veröffentlichen

`version` in `update.go` und die Nummern in `winres/winres.json` erhöhen, `go-winres` wie oben ausführen, auf `main` pushen. GitHub testet, baut und veröffentlicht dann von allein (`.github/workflows/release.yml`), und jeder laufende Jarvis holt sich die Version innerhalb von etwa 30 Minuten.

Dafür muss dieses Projekt öffentlich sein. Wer hier schreiben darf, bestimmt, welches Programm auf dem PC läuft: Schreibrechte nur an Leute geben, denen du voll vertraust.
