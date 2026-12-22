package main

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
	Screenshot() ([]byte, error) // JPEG
	Status() (string, error)
	Check() []CheckLine
	Autostart() bool
	SetAutostart(on bool) error
}

type App struct{ Name, ID string }

// CheckLine ist ein Ergebnis des Selbsttests.
type CheckLine struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Info string `json:"info"`
}

var folderNames = []string{"desktop", "downloads", "dokumente", "bilder", "videos", "musik"}
