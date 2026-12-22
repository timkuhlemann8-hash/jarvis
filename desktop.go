package main

import (
	"context"
	"image"
)

// Desktop kapselt alles, was wirklich am PC passiert.
type Desktop interface {
	Apps() []App
	OpenApp(App) (seen bool, err error) // seen: ein Fenster ist wirklich da
	PlayMusic(query, service string) (string, error)
	PauseMusic(pause bool) (string, error)
	Window(command, name string) error
	Keys(name string) error
	TypeText(text string) error
	Brightness(mode string, value int) error
	CloseApp(name string) (int, error)
	OpenURL(url string) error
	OpenPath(path string) error
	Folder(name string) string // "downloads", "dokumente", ... -> Pfad
	Volume(mode string, value int) error
	Media(command string) error
	Power(command string) error
	ShowDesktop() error
	SetClipboard(text string) error
	Capture() (*image.RGBA, error) // Hauptbildschirm in voller Größe
	MoveMouse(x, y int) error
	MouseButton(button string, down bool) error
	Wheel(dx, dy int) error
	Cursor() (x, y int)
	Key(name string, down bool) error
	TypeRaw(text string) error // ins vorderste Fenster, Zeilenumbruch = Enter
	Windows() []string
	OpenSpotify() error
	Trash(paths []string) error // nur in den Papierkorb
	Command(ctx context.Context, script, dir string) (string, error)
	ShowSelf() // eigenes Fenster nach vorne
	HideSelf()
	Stats() Stats
	Status() (string, error)
	Check() []CheckLine
	Autostart() bool
	SetAutostart(on bool) error
}

type App struct{ Name, ID string }

// Stats sind die Werte für die Anzeige im Fenster.
type Stats struct {
	CPU   int    `json:"cpu"`
	RAM   int    `json:"ram"`
	Disk  int    `json:"disk"`
	Music string `json:"music"`
	Procs []Proc `json:"procs"`
}

type Proc struct {
	Name string `json:"name"`
	CPU  int    `json:"cpu"`
	MB   int    `json:"mb"`
}

// CheckLine ist ein Ergebnis des Selbsttests.
type CheckLine struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Info string `json:"info"`
}

var folderNames = []string{"desktop", "downloads", "dokumente", "bilder", "videos", "musik"}
