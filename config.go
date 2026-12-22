package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// Config liegt unter %AppData%\Jarvis\config.json. Was hier nicht steht, etwa ein
// alter Claude-Schlüssel, verschwindet beim Start aus der Datei.
type Config struct {
	LocalToken string `json:"local_token"`
	Installed  string `json:"installed,omitempty"` // zuletzt installierte Version
	Name       string `json:"name"`
	City       string `json:"city"`

	Wake       bool              `json:"wake"`                  // hört auf "Jarvis"
	ControlOff bool              `json:"control_off,omitempty"` // PC-Steuerung ganz aus
	Rights     map[string]string `json:"rights,omitempty"`

	mu   sync.Mutex
	path string
}

func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func dataDir() string {
	if d := os.Getenv("JARVIS_DATA"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Jarvis")
}

func loadConfig(dir string) (*Config, error) {
	c := &Config{path: filepath.Join(dir, "config.json")}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(c.path); err == nil {
		if json.Unmarshal(b, c) != nil {
			// Kaputte Datei nicht überschreiben, sondern beiseitelegen.
			_ = os.Rename(c.path, c.path+".kaputt")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if c.LocalToken == "" {
		c.LocalToken = newToken()
	}
	return c, c.save()
}

func (c *Config) save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Update ändert die Einstellungen und speichert sie.
func (c *Config) Update(f func(*Config)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(c)
	return c.save()
}

type configView struct {
	LocalToken, Name, City, Installed string
	Wake, ControlOff                  bool
	Rights                            map[string]string
}

func (c *Config) View() configView {
	c.mu.Lock()
	defer c.mu.Unlock()
	return configView{LocalToken: c.LocalToken, Name: c.Name, City: c.City, Installed: c.Installed, Wake: c.Wake, ControlOff: c.ControlOff, Rights: maps.Clone(c.Rights)}
}
