package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Fertige Abläufe aus mehreren Schritten. Alles läuft auf dem PC und kostet nichts.

var (
	reGaming = regexp.MustCompile(`(?i)^(?:(?:bereite?|mach|mache|stell|stelle) .*(?:gaming|zocken|spieleabend).*|(?:gaming|zocker?)[- ]?(?:modus|abend)(?: an| starten)?)$`)
	reTidy   = regexp.MustCompile(`(?i)^(?:räume?|sortiere?|ordne)(?: mal| mir| bitte)* (?:(?:meinen|meine|mein|den|die) )?(downloads?|desktop|schreibtisch)(?:[- ]?ordner)?(?: auf)?$|^(?:(?:meinen|meine|den|die) )?(downloads?|desktop|schreibtisch)(?:[- ]?ordner)? (?:aufräumen|sortieren|ordnen)$`)
	reFile   = regexp.MustCompile(`(?i)^(such|suche|finde|öffne|zeig|zeige)(?: mal| mir| bitte)* (?:(?:die|das|meine|mein|eine) )?(?:datei|dokument|pdf)(?: namens)? (.+)$`)

	// Was beim Zocken offen bleiben darf.
	keepOpen = []string{"steam", "epicgameslauncher", "discord", "spotify", "explorer", "applicationframehost", "systemsettings", "taskmgr", "obs64", "battlenet", "riotclient"}
)

func (j *Jarvis) gaming(ctx context.Context) (Result, error) {
	var names, titles []string
	for _, w := range j.pc.Windows() {
		proc, title, _ := strings.Cut(w, " | ")
		s := simplify(proc)
		if s == "" || slices.ContainsFunc(keepOpen, func(k string) bool { return strings.HasPrefix(s, k) }) {
			continue
		}
		titles = append(titles, title)
		if !slices.Contains(names, proc) {
			names = append(names, proc)
		}
	}
	var out []string
	if len(names) > 0 {
		_, err := j.Do(ctx, "close_apps", Args{"names": names, "titles": titles})
		switch {
		case errors.Is(err, errNo):
			out = append(out, "Die offenen Programme lasse ich an.")
		case err != nil:
			return Result{}, err
		default:
			out = append(out, "Unnötiges wird geschlossen.")
		}
	}
	for _, s := range []Call{{Name: "open_app", Args: Args{"name": "Steam"}}, {Name: "play_music", Args: Args{"query": "gaming", "service": "spotify"}}} {
		r, err := j.Do(ctx, s.Name, s.Args)
		if ctx.Err() != nil {
			return Result{}, errStopped
		}
		if err != nil { // ein fehlendes Programm soll den Rest nicht aufhalten
			out = append(out, errText(err))
			continue
		}
		out = append(out, r.Text)
	}
	return Result{Text: strings.Join(out, " ") + " Viel Spaß."}, nil
}

var sortInto = map[string]string{}

func init() {
	for dir, ext := range map[string]string{
		"Bilder": "jpg jpeg png gif webp bmp heic tif tiff svg psd", "Videos": "mp4 mov mkv avi webm wmv", "Musik": "mp3 wav flac m4a aac ogg",
		"Dokumente": "pdf doc docx odt rtf txt md xls xlsx ods csv ppt pptx odp epub", "Archive": "zip rar 7z tar gz iso", "Programme": "exe msi msix appx",
	} {
		for _, e := range strings.Fields(ext) {
			sortInto["."+e] = dir
		}
	}
}

// tidy sortiert lose Dateien nach Art in Unterordner. Es löscht und überschreibt nichts.
func (j *Jarvis) tidy(ctx context.Context, folder string) (Result, error) {
	root := j.pc.Folder(folder)
	es, err := os.ReadDir(root)
	if root == "" || err != nil {
		return Result{}, errors.New("Diesen Ordner kann ich nicht öffnen.")
	}
	var moves []move
	var lines []string
	for _, e := range es {
		dir := sortInto[strings.ToLower(filepath.Ext(e.Name()))]
		if !e.Type().IsRegular() || dir == "" || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		to := filepath.Join(root, dir, e.Name())
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		moves = append(moves, move{filepath.Join(root, e.Name()), to})
		lines = append(lines, e.Name()+" → "+dir)
	}
	if len(moves) == 0 {
		return Result{Text: "Da ist nichts zu sortieren."}, nil
	}
	if err := j.confirm(ctx, fmt.Sprintf("Darf ich %d Dateien in Unterordner sortieren?", len(moves)), strings.Join(lines, "\n")); err != nil {
		return Result{}, err
	}
	n, err := j.moveFiles(ctx, moves)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: fmt.Sprintf("Fertig, %d Dateien sind sortiert.", n), More: "- " + strings.Join(lines, "\n- ")}, nil
}
