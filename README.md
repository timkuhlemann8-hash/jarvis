# Jarvis

Persönlicher Sprachassistent für Windows, eine Go-Datei, Oberfläche in `web/`.

- `local.go`, `music.go` deutsche Befehle, `brain.go` freie Sätze über Claude, `actions.go` alle Aktionen
- `music_windows.go` Spotify, `control_windows.go` Fenster und Tasten, `shell_windows.go` Installation und Taskleiste
- `web/form.js` die Lichtform (WebGL), reagiert auf Zustand, Mikrofonpegel und jedes gesprochene Wort; Schrift Host Grotesk (OFL)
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
