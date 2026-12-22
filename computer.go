package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"strings"
	"time"

	"golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// Bildschirmsteuerung: Claude sieht verkleinerte Bilder und nennt Stellen in
// diesen Bildern. Hier werden sie auf den echten Bildschirm umgerechnet.

const shotSize = 1568 // längste Seite des Bildes in Pixeln

var computerLabels = map[string]string{
	"screenshot": "Schaue auf den Bildschirm", "zoom": "Schaue genauer hin", "left_click": "Klicke", "right_click": "Klicke rechts", "middle_click": "Klicke mit der Mitte",
	"double_click": "Doppelklicke", "triple_click": "Klicke dreifach", "left_click_drag": "Ziehe mit der Maus", "mouse_move": "Bewege die Maus", "left_mouse_down": "Halte die Maus",
	"left_mouse_up": "Lasse die Maus los", "cursor_position": "Prüfe die Maus", "scroll": "Scrolle", "type": "Tippe", "key": "Drücke Tasten", "hold_key": "Halte Tasten", "wait": "Warte kurz",
}

func shrink(img image.Image, limit int) image.Image {
	b := img.Bounds()
	long := max(b.Dx(), b.Dy())
	if long <= limit {
		return img
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*limit/long), max(1, b.Dy()*limit/long)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func jpg(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 82})
	return b.Bytes(), err
}

// fitImage macht aus einer Bilddatei ein handliches JPEG.
func fitImage(b []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if c.Width*c.Height > 150_000_000 {
		return nil, errors.New("zu groß")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	s := shrink(img, shotSize)
	flat := image.NewRGBA(image.Rect(0, 0, s.Bounds().Dx(), s.Bounds().Dy())) // Durchsichtiges wird weiß
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), s, s.Bounds().Min, draw.Over)
	return jpg(flat)
}

func (j *Jarvis) look() (Result, error) {
	img, err := j.pc.Capture()
	if err != nil {
		return Result{}, err
	}
	s := shrink(img, shotSize)
	j.scale = float64(img.Bounds().Dx()) / float64(s.Bounds().Dx())
	b, err := jpg(s)
	return Result{Text: "Das ist gerade auf deinem Bildschirm.", Image: b}, err
}

func (a Args) point(k string) (x, y float64, ok bool) {
	l, _ := a[k].([]any)
	if len(l) != 2 {
		return 0, 0, false
	}
	x, okx := l[0].(float64)
	y, oky := l[1].(float64)
	return x, y, okx && oky
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return errStopped
	case <-time.After(d):
		return nil
	}
}

var clicks = map[string]struct {
	button string
	n      int
}{"left_click": {"left", 1}, "right_click": {"right", 1}, "middle_click": {"middle", 1}, "double_click": {"left", 2}, "triple_click": {"left", 3}}

// keysDown drückt eine Kombination wie "ctrl+shift+t" und liefert die Funktion
// zum Loslassen.
func (j *Jarvis) keysDown(combo string) (func(), error) {
	var down []string
	up := func() {
		for i := len(down) - 1; i >= 0; i-- {
			_ = j.pc.Key(down[i], false)
		}
	}
	names := strings.Split(combo, "+")
	if combo == "+" {
		names = []string{"+"}
	}
	for _, k := range names {
		if k = strings.TrimSpace(k); k == "" {
			k = "+" // "ctrl++"
		}
		if err := j.pc.Key(k, true); err != nil {
			up()
			return func() {}, err
		}
		down = append(down, k)
	}
	return up, nil
}

func (j *Jarvis) computer(ctx context.Context, a Args) (Result, error) {
	act := a.str("action")
	if act != "screenshot" && act != "zoom" && act != "wait" && act != "cursor_position" && j.scale == 0 {
		return Result{}, errors.New("Take a screenshot first.")
	}
	if !j.hidden { // das eigene Fenster soll nicht im Weg sein
		j.hidden = true
		j.pc.HideSelf()
		_ = sleep(ctx, 300*time.Millisecond)
	}
	if ctx.Err() != nil {
		return Result{}, errStopped
	}
	move := func(k string) error {
		x, y, ok := a.point(k)
		if !ok {
			if a[k] == nil && k == "coordinate" {
				return nil // Klick an der aktuellen Stelle
			}
			return errors.New("Bad coordinate.")
		}
		return j.pc.MoveMouse(int(x*j.scale), int(y*j.scale))
	}
	ok := Result{Text: "OK"}
	const settle = 250 * time.Millisecond

	if c, is := clicks[act]; is {
		if err := move("coordinate"); err != nil {
			return Result{}, err
		}
		if mods := a.str("text"); mods != "" {
			up, err := j.keysDown(mods)
			if err != nil {
				return Result{}, err
			}
			defer up()
		}
		for range c.n {
			if err := j.pc.MouseButton(c.button, true); err != nil {
				return Result{}, err
			}
			time.Sleep(30 * time.Millisecond)
			if err := j.pc.MouseButton(c.button, false); err != nil {
				return Result{}, err
			}
			time.Sleep(40 * time.Millisecond)
		}
		return ok, sleep(ctx, settle)
	}

	switch act {
	case "screenshot":
		r, err := j.look()
		r.Private = true
		return r, err
	case "zoom":
		l, _ := a["region"].([]any)
		var v [4]float64
		for i := range min(4, len(l)) {
			v[i], _ = l[i].(float64)
		}
		img, err := j.pc.Capture()
		if err != nil {
			return Result{}, err
		}
		s := j.scale
		if s == 0 {
			s = max(1, float64(max(img.Bounds().Dx(), img.Bounds().Dy()))/shotSize)
		}
		r := image.Rect(int(v[0]*s), int(v[1]*s), int(v[2]*s), int(v[3]*s)).Add(img.Bounds().Min).Intersect(img.Bounds())
		if len(l) != 4 || r.Empty() {
			return Result{}, errors.New("Bad region.")
		}
		b, err := jpg(shrink(img.SubImage(r), shotSize))
		return Result{Text: "OK", Image: b, Private: true}, err
	case "cursor_position":
		x, y := j.pc.Cursor()
		s := max(j.scale, 1)
		return Result{Text: fmt.Sprintf("X=%d,Y=%d", int(float64(x)/s), int(float64(y)/s))}, nil
	case "mouse_move":
		return ok, move("coordinate")
	case "left_mouse_down", "left_mouse_up":
		return ok, j.pc.MouseButton("left", act == "left_mouse_down")
	case "left_click_drag":
		if err := move("start_coordinate"); err != nil {
			return Result{}, err
		}
		if err := j.pc.MouseButton("left", true); err != nil {
			return Result{}, err
		}
		time.Sleep(120 * time.Millisecond)
		err := move("coordinate")
		time.Sleep(120 * time.Millisecond)
		return ok, errors.Join(err, j.pc.MouseButton("left", false), sleep(ctx, settle))
	case "scroll":
		if err := move("coordinate"); err != nil {
			return Result{}, err
		}
		if mods := a.str("text"); mods != "" {
			up, err := j.keysDown(mods)
			if err != nil {
				return Result{}, err
			}
			defer up()
		}
		n := max(1, min(50, a.num("scroll_amount")))
		d := map[string][2]int{"up": {0, 1}, "down": {0, -1}, "left": {-1, 0}, "right": {1, 0}}[a.str("scroll_direction")]
		for range n {
			if err := j.pc.Wheel(d[0], d[1]); err != nil {
				return Result{}, err
			}
			time.Sleep(15 * time.Millisecond)
		}
		return ok, sleep(ctx, settle)
	case "type":
		for part := range chunks(a.raw("text"), 40) { // in Stücken, damit Stopp sofort greift
			if ctx.Err() != nil {
				return Result{}, errStopped
			}
			if err := j.pc.TypeRaw(part); err != nil {
				return Result{}, err
			}
		}
		return ok, sleep(ctx, settle)
	case "key":
		for range max(1, min(50, a.num("repeat"))) {
			if ctx.Err() != nil {
				return Result{}, errStopped
			}
			up, err := j.keysDown(a.str("text"))
			if err != nil {
				return Result{}, err
			}
			time.Sleep(25 * time.Millisecond)
			up()
			time.Sleep(25 * time.Millisecond)
		}
		return ok, sleep(ctx, settle)
	case "hold_key", "wait":
		sec, _ := a["duration"].(float64)
		d := time.Duration(max(0, min(60, sec)) * float64(time.Second))
		if act == "hold_key" {
			up, err := j.keysDown(a.str("text"))
			if err != nil {
				return Result{}, err
			}
			defer up()
		}
		return ok, sleep(ctx, d)
	}
	return Result{}, fmt.Errorf("Unknown action %q.", act)
}

func chunks(s string, n int) func(func(string) bool) {
	return func(yield func(string) bool) {
		for r := []rune(s); len(r) > 0; {
			k := min(n, len(r))
			if !yield(string(r[:k])) {
				return
			}
			r = r[k:]
		}
	}
}
