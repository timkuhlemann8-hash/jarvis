package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type move struct{ from, to string }

// inside prüft, ob ein Pfad wirklich in den eigenen Ordnern liegt, auch über
// Verknüpfungen hinweg.
func (j *Jarvis) inside(p string) bool {
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false
	}
	for _, root := range j.roots() {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// moveFiles verschiebt innerhalb der eigenen Ordner und überschreibt nie etwas.
func (j *Jarvis) moveFiles(ctx context.Context, moves []move) (int, error) {
	for i, m := range moves {
		if ctx.Err() != nil {
			return i, fmt.Errorf("Abgebrochen nach %d von %d Dateien.", i, len(moves))
		}
		err := os.MkdirAll(filepath.Dir(m.to), 0o755)
		if err == nil && (!j.inside(m.from) || !j.inside(filepath.Dir(m.to))) {
			return i, errors.New("Ich arbeite nur in deinen eigenen Ordnern.")
		}
		if _, e := os.Lstat(m.to); err == nil && e == nil {
			err = os.ErrExist
		}
		if err == nil {
			err = os.Rename(m.from, m.to)
		}
		if err != nil {
			return i, fmt.Errorf("Bei „%s“ hat es nicht geklappt, vielleicht ist die Datei offen. Fertig sind %d von %d.", filepath.Base(m.from), i, len(moves))
		}
	}
	return len(moves), nil
}
