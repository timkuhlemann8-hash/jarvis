package main

import (
	"bytes"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
)

// Das Bildschirmbild wird nur im Jarvis-Fenster gezeigt und verlässt den PC nicht.
func (j *Jarvis) look() (Result, error) {
	img, err := j.pc.Capture()
	if err != nil {
		return Result{}, err
	}
	b, err := jpg(shrink(img, 1920))
	return Result{Text: "Das ist gerade auf deinem Bildschirm.", Image: b}, err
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
