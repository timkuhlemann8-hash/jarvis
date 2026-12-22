package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Alle Dateiaktionen bleiben in den eigenen Ordnern des Nutzers (roots).

var folderAlias = map[string]string{
	"desktop": "desktop", "schreibtisch": "desktop", "downloads": "downloads", "download": "downloads", "dokumente": "dokumente", "documents": "dokumente",
	"bilder": "bilder", "pictures": "bilder", "fotos": "bilder", "videos": "videos", "musik": "musik", "music": "musik",
}

var errOutside = errors.New("Ich arbeite nur in deinen eigenen Ordnern: Desktop, Downloads, Dokumente, Bilder, Videos und Musik.")

// place macht aus "Desktop/Schule/a.txt" oder einem ganzen Pfad einen echten
// Pfad und stellt sicher, dass er in den eigenen Ordnern liegt, auch über
// Verknüpfungen hinweg. Die Datei selbst muss es noch nicht geben.
func (j *Jarvis) place(p string) (string, error) {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	if p == "" {
		return "", errors.New("Es fehlt der Name der Datei.")
	}
	if !filepath.IsAbs(p) {
		parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
		base := j.pc.Folder("dokumente")
		if len(parts) > 0 {
			if a, ok := folderAlias[strings.ToLower(parts[0])]; ok {
				base, parts = j.pc.Folder(a), parts[1:]
			}
		}
		if base == "" {
			return "", errOutside
		}
		p = filepath.Join(append([]string{base}, parts...)...)
	}
	p = filepath.Clean(p)
	// Den Teil auflösen, den es schon gibt.
	have, rest := p, ""
	for {
		if r, err := filepath.EvalSymlinks(have); err == nil {
			p = filepath.Join(r, rest)
			break
		}
		if _, err := os.Lstat(have); err == nil {
			return "", errOutside // Verknüpfung ins Leere
		}
		up := filepath.Dir(have)
		if up == have {
			return "", errOutside
		}
		rest, have = filepath.Join(filepath.Base(have), rest), up
	}
	for _, root := range j.roots() {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {
			for _, part := range strings.Split(rel, string(filepath.Separator)) {
				if badName(part) {
					return "", fmt.Errorf("„%s“ ist unter Windows kein erlaubter Name.", part)
				}
			}
			return p, nil
		}
	}
	return "", errOutside
}

// Windows schneidet Punkte und Leerzeichen am Ende ab: Aus "x.txt" und "x.bat."
// würde sonst heimlich etwas anderes, als die Prüfung gesehen hat.
func badName(n string) bool {
	return n != "." && (strings.ContainsAny(n, "<>:\"|?*\x00\n\r\t") || strings.HasSuffix(n, ".") || strings.HasSuffix(n, " "))
}

// isRoot schützt die Hauptordner selbst vor Verschieben und Löschen.
func (j *Jarvis) isRoot(p string) bool {
	for _, root := range j.roots() {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if rel, err := filepath.Rel(p, root); err == nil && filepath.IsLocal(rel) {
			return true // p ist ein Hauptordner oder liegt darüber
		}
	}
	return false
}

func (j *Jarvis) listFolder(p string) (Result, error) {
	p, err := j.place(p)
	if err != nil {
		return Result{}, err
	}
	es, err := os.ReadDir(p)
	if err != nil {
		return Result{}, errors.New("Diesen Ordner kann ich nicht öffnen.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %d Einträge\n", p, len(es))
	for i, e := range es {
		if i == 300 {
			fmt.Fprintf(&b, "… und %d weitere\n", len(es)-i)
			break
		}
		if e.IsDir() {
			fmt.Fprintf(&b, "[Ordner] %s\n", e.Name())
		} else if inf, err := e.Info(); err == nil {
			fmt.Fprintf(&b, "%s (%s, %s)\n", e.Name(), size(inf.Size()), inf.ModTime().Format("02.01.2006"))
		}
	}
	return Result{Text: b.String()}, nil
}

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)>>10)
}

const maxText = 200_000 // Zeichen je Lesevorgang

func (j *Jarvis) readFile(raw string, offset int) (Result, error) {
	p, err := j.place(raw)
	if err != nil {
		return Result{}, err
	}
	inf, err := os.Stat(p)
	if err != nil {
		return Result{}, errors.New("Diese Datei gibt es nicht.")
	}
	if inf.IsDir() {
		return j.listFolder(p)
	}
	if inf.Size() > 25<<20 {
		return Result{}, fmt.Errorf("Die Datei ist mit %s zu groß zum Lesen, höchstens gehen 25 MB.", size(inf.Size()))
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Result{}, errors.New("Diese Datei lässt sich nicht lesen. Vielleicht ist sie gerade gesperrt.")
	}
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".pdf":
		return Result{Text: filepath.Base(p), PDF: b}, nil
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		img, err := fitImage(b)
		if err != nil {
			return Result{}, errors.New("Dieses Bild kann ich nicht öffnen.")
		}
		return Result{Text: filepath.Base(p), Image: img, Private: true}, nil
	case ".docx", ".pptx", ".xlsx", ".odt":
		t, err := officeText(b, ext)
		if err != nil {
			return Result{}, errors.New("Dieses Dokument kann ich nicht lesen. Vielleicht hat es ein Passwort.")
		}
		return page(t, offset), nil
	}
	if !utf8.Valid(b) {
		if bytes.IndexByte(b, 0) >= 0 {
			return Result{}, fmt.Errorf("Dateien vom Typ „%s“ kann ich nicht lesen.", ext)
		}
		r := make([]rune, len(b)) // alte Windows-Textdateien
		for i, c := range b {
			r[i] = rune(c)
		}
		b = []byte(string(r))
	}
	return page(strings.TrimPrefix(string(b), "\ufeff"), offset), nil
}

// page gibt einen Teil zurück und sagt dazu, wenn noch etwas fehlt.
func page(t string, offset int) Result {
	r := []rune(t)
	offset = max(0, min(offset, len(r)))
	end := min(len(r), offset+maxText)
	s := string(r[offset:end])
	if end < len(r) {
		s += fmt.Sprintf("\n\n[Hier ist erst Zeichen %d von %d. Weiter mit offset=%d.]", end, len(r), end)
	}
	if strings.TrimSpace(s) == "" {
		s = "(leer)"
	}
	return Result{Text: s}
}

var officeParts = map[string]*regexp.Regexp{
	".docx": regexp.MustCompile(`^word/document\.xml$`), ".odt": regexp.MustCompile(`^content\.xml$`),
	".pptx": regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`), ".xlsx": regexp.MustCompile(`^xl/(sharedStrings|worksheets/sheet\d+)\.xml$`),
}

func officeText(b []byte, ext string) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	var shared []string
	for _, pass := range []bool{true, false} { // bei Excel stehen die Texte getrennt
		for _, f := range z.File {
			isShared := f.Name == "xl/sharedStrings.xml"
			if !officeParts[ext].MatchString(f.Name) || isShared != pass {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return "", err
			}
			if ext == ".pptx" || ext == ".xlsx" && !isShared {
				fmt.Fprintf(&out, "\n## %s\n", strings.TrimSuffix(filepath.Base(f.Name), ".xml"))
			}
			err = xmlText(io.LimitReader(r, 60<<20), &out, &shared, isShared)
			r.Close()
			if err != nil {
				return "", err
			}
		}
	}
	return strings.TrimSpace(out.String()), nil
}

func xmlText(r io.Reader, out *strings.Builder, shared *[]string, collect bool) error {
	d := xml.NewDecoder(r)
	var cell strings.Builder
	inText, isRef := false, false
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "t", "v", "p", "h", "span":
				inText = true
			case "c":
				isRef = false
				for _, a := range e.Attr {
					isRef = isRef || a.Name.Local == "t" && a.Value == "s"
				}
			case "tab":
				out.WriteByte('\t')
			}
		case xml.CharData:
			if !inText {
				continue
			}
			if collect || isRef {
				cell.Write(e)
			} else {
				out.Write(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "si":
				*shared = append(*shared, cell.String())
				cell.Reset()
			case "c":
				if n := 0; isRef {
					if _, err := fmt.Sscan(cell.String(), &n); err == nil && n >= 0 && n < len(*shared) {
						out.WriteString((*shared)[n])
					}
					cell.Reset()
				}
				isRef = false
				out.WriteByte('\t')
			case "p", "h", "row", "br":
				if !collect {
					out.WriteByte('\n')
				}
				inText = false
			case "t", "v":
				inText = false
			}
		}
	}
}

// Skripte und Programme können beim Doppelklick etwas anrichten: immer fragen.
var runnable = regexp.MustCompile(`(?i)\.(exe|msi|bat|cmd|com|ps1|psm1|vbs|vbe|jse|wsf|wsh|hta|scr|lnk|reg|url|jar|cpl|msc|inf|dll|sys|application|appref-ms)$`)

func (j *Jarvis) writeFile(ctx context.Context, raw, text, mode string) (Result, error) {
	p, err := j.place(raw)
	if err != nil {
		return Result{}, err
	}
	old, statErr := os.Stat(p)
	if statErr == nil && old.IsDir() {
		return Result{}, errors.New("Das ist ein Ordner, keine Datei.")
	}
	exists := statErr == nil
	ext := strings.ToLower(filepath.Ext(p))
	data := []byte(text)
	if mode == "append" && exists {
		if ext == ".docx" {
			return Result{}, errors.New("An Word-Dateien kann ich nichts anhängen. Schreib sie neu.")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return Result{}, errors.New("Die Datei lässt sich nicht lesen.")
		}
		data = append(b, data...)
	} else if ext == ".docx" {
		if data, err = makeDocx(text); err != nil {
			return Result{}, err
		}
	}
	if exists && mode != "append" {
		if err := j.confirm(ctx, "Darf ich diese Datei überschreiben?", p); err != nil {
			return Result{}, err
		}
	} else if runnable.MatchString(p) {
		if err := j.confirm(ctx, "Darf ich eine Datei anlegen, die sich starten lässt?", p); err != nil {
			return Result{}, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return Result{}, errors.New("Der Ordner lässt sich nicht anlegen.")
	}
	tmp := p + ".jarvis-neu"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return Result{}, errors.New("Die Datei lässt sich dort nicht speichern.")
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return Result{}, errors.New("Die Datei ist gerade in einem anderen Programm offen.")
	}
	return Result{Text: "Gespeichert: " + p}, nil
}

func (j *Jarvis) makeFolder(raw string) (Result, error) {
	p, err := j.place(raw)
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return Result{}, errors.New("Den Ordner kann ich dort nicht anlegen.")
	}
	return Result{Text: "Ordner ist da: " + p}, nil
}

func (j *Jarvis) moveFiles(ctx context.Context, moves []Args, copyOnly bool) (Result, error) {
	if len(moves) == 0 {
		return Result{}, errors.New("Es fehlen die Dateien.")
	}
	type step struct{ from, to string }
	var steps []step
	taken := map[string]bool{}
	for _, m := range moves {
		from, err := j.place(m.str("from"))
		if err != nil {
			return Result{}, err
		}
		if j.isRoot(from) {
			return Result{}, errors.New("Deine Hauptordner lasse ich, wo sie sind.")
		}
		inf, err := os.Stat(from)
		if err != nil {
			return Result{}, fmt.Errorf("„%s“ gibt es nicht. Ich habe nichts verschoben.", from)
		}
		to, err := j.place(m.str("to"))
		if err != nil {
			return Result{}, err
		}
		if t, err := os.Stat(to); err == nil && t.IsDir() && !strings.EqualFold(from, to) {
			to = filepath.Join(to, filepath.Base(from))
		}
		if rel, err := filepath.Rel(from, to); err == nil && inf.IsDir() && filepath.IsLocal(rel) {
			return Result{}, errors.New("Ein Ordner passt nicht in sich selbst.")
		}
		if _, err := os.Lstat(to); err == nil && !strings.EqualFold(from, to) || taken[strings.ToLower(to)] {
			return Result{}, fmt.Errorf("„%s“ gibt es schon. Ich habe nichts verschoben.", to)
		}
		taken[strings.ToLower(to)] = true
		steps = append(steps, step{from, to})
	}
	for _, s := range steps {
		if runnable.MatchString(s.to) && !runnable.MatchString(s.from) { // aus Text wird kein Programm ohne Ja
			if err := j.confirm(ctx, "Darf ich daraus eine Datei machen, die sich starten lässt?", s.from+"\n→ "+s.to); err != nil {
				return Result{}, err
			}
		}
	}
	if len(steps) > 10 {
		var l []string
		for _, s := range steps {
			l = append(l, filepath.Base(s.from)+" → "+s.to)
		}
		if err := j.confirm(ctx, fmt.Sprintf("Darf ich %d Dateien %s?", len(steps), map[bool]string{true: "kopieren", false: "verschieben"}[copyOnly]), strings.Join(l, "\n")); err != nil {
			return Result{}, err
		}
	}
	var done []string
	for _, s := range steps {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("Abgebrochen nach %d von %d Dateien.", len(done), len(steps))
		}
		err := os.MkdirAll(filepath.Dir(s.to), 0o755)
		if err == nil {
			if copyOnly {
				err = copyAny(s.from, s.to)
			} else if err = os.Rename(s.from, s.to); err != nil {
				// Anderes Laufwerk: erst kopieren, das Original wandert dann in den Papierkorb.
				if err = copyAny(s.from, s.to); err == nil {
					err = j.pc.Trash([]string{s.from})
				}
			}
		}
		if err != nil {
			return Result{}, fmt.Errorf("Bei „%s“ hat es nicht geklappt, vielleicht ist die Datei offen. Fertig sind %d von %d.", filepath.Base(s.from), len(done), len(steps))
		}
		done = append(done, filepath.Base(s.from)+" → "+s.to)
	}
	return Result{Text: "Fertig:\n" + strings.Join(done, "\n")}, nil
}

func copyAny(from, to string) error {
	inf, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if inf.IsDir() {
		return os.CopyFS(to, os.DirFS(from))
	}
	if !inf.Mode().IsRegular() {
		return errors.New("keine normale Datei")
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Close()
	} else {
		out.Close()
	}
	if err != nil {
		_ = os.Remove(to)
		return err
	}
	return os.Chtimes(to, inf.ModTime(), inf.ModTime())
}

func (j *Jarvis) deleteFiles(ctx context.Context, raw []string) (Result, error) {
	if len(raw) == 0 {
		return Result{}, errors.New("Was soll ich löschen?")
	}
	var ps []string
	for _, r := range raw {
		p, err := j.place(r)
		if err != nil {
			return Result{}, err
		}
		if j.isRoot(p) {
			return Result{}, errors.New("Deine Hauptordner lösche ich nicht.")
		}
		if _, err := os.Lstat(p); err != nil {
			return Result{}, fmt.Errorf("„%s“ gibt es nicht. Ich habe nichts gelöscht.", p)
		}
		ps = append(ps, p)
	}
	q := "Soll ich das in den Papierkorb legen?"
	if len(ps) > 1 {
		q = fmt.Sprintf("Soll ich diese %d Dateien in den Papierkorb legen?", len(ps))
	}
	if err := j.confirm(ctx, q, strings.Join(ps, "\n")); err != nil {
		return Result{}, err
	}
	if err := j.pc.Trash(ps); err != nil {
		return Result{}, err
	}
	return Result{Text: "Liegt im Papierkorb. Dort kannst du es zurückholen."}, nil
}

// makeDocx baut aus einfachem Text ein Word-Dokument: "# " wird Überschrift,
// "- " wird Aufzählung.
func makeDocx(text string) ([]byte, error) {
	var body strings.Builder
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		size, bold, ind := 22, "", ""
		switch {
		case strings.HasPrefix(l, "### "):
			l, size, bold = l[4:], 24, "<w:b/>"
		case strings.HasPrefix(l, "## "):
			l, size, bold = l[3:], 28, "<w:b/>"
		case strings.HasPrefix(l, "# "):
			l, size, bold = l[2:], 36, "<w:b/>"
		case strings.HasPrefix(l, "- "), strings.HasPrefix(l, "* "):
			l, ind = "•\u00a0"+l[2:], `<w:ind w:left="360" w:hanging="200"/>`
		}
		l = strings.ReplaceAll(l, "**", "")
		var esc bytes.Buffer
		if err := xml.EscapeText(&esc, []byte(l)); err != nil {
			return nil, err
		}
		fmt.Fprintf(&body, `<w:p><w:pPr>%s<w:spacing w:after="120"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/>%s<w:sz w:val="%d"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, ind, bold, size, esc.String())
	}
	const head = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{"[Content_Types].xml", head + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", head + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", head + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1418" w:right="1418" w:bottom="1134" w:left="1418" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`},
	} {
		w, err := z.Create(f[0])
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, f[1]); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return b.Bytes(), err
}
