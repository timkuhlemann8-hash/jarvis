package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Config liegt unter %AppData%\Jarvis\config.json. Der Claude-Schlüssel wird
// unter Windows verschlüsselt abgelegt (nur dein Windows-Konto kann ihn lesen).
type Config struct {
	LocalToken   string `json:"local_token"`
	Installed    string `json:"installed,omitempty"` // zuletzt installierte Version
	EncryptedKey string `json:"claude_key,omitempty"`
	Model        string `json:"model"`
	Name         string `json:"name"`
	City         string `json:"city"`

	Wake          bool              `json:"wake"`                  // hört auf "Jarvis"
	ControlOff    bool              `json:"control_off,omitempty"` // PC-Steuerung ganz aus
	Rights        map[string]string `json:"rights,omitempty"`
	SpotifyClient string            `json:"spotify_client_id,omitempty"`
	SpotifyLogin  string            `json:"spotify_login,omitempty"` // verschlüsselt
	Limit         float64           `json:"limit_usd"`               // Kosten-Grenze pro Monat, 0 = keine
	SpentMonth    string            `json:"spent_month,omitempty"`
	Spent         float64           `json:"spent_usd,omitempty"` // geschätzt

	mu   sync.Mutex
	path string
}

var models = map[string]string{
	"claude-opus-5-6":   "Opus – am schlausten",
	"claude-sonnet-5-6": "Sonnet – günstiger",
	"claude-haiku-5-5":  "Haiku – am günstigsten",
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
	c := &Config{path: filepath.Join(dir, "config.json"), Limit: 10}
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
	if _, ok := models[c.Model]; !ok {
		c.Model = "claude-opus-5-6"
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
	LocalToken, Model, Name, City, EncryptedKey, Installed string
	SpotifyClient, SpotifyToken                            string
	Wake, ControlOff                                       bool
	Rights                                                 map[string]string
	Limit, Spent                                           float64
}

func (c *Config) View() configView {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := configView{LocalToken: c.LocalToken, Model: c.Model, Name: c.Name, City: c.City, EncryptedKey: c.EncryptedKey, Installed: c.Installed,
		SpotifyClient: c.SpotifyClient, SpotifyToken: c.SpotifyLogin, Wake: c.Wake, ControlOff: c.ControlOff, Rights: maps.Clone(c.Rights), Limit: c.Limit}
	if c.SpentMonth == month() {
		v.Spent = c.Spent
	}
	return v
}

func month() string { return time.Now().Format("2006-01") }

func (c *Config) spend(usd float64) {
	err := c.Update(func(c *Config) {
		if c.SpentMonth != month() {
			c.SpentMonth, c.Spent = month(), 0
		}
		c.Spent += usd
	})
	if err != nil {
		log.Print("Kosten nicht gespeichert: ", err)
	}
}

// Geheimes wird vor dem Speichern verschlüsselt.
func seal(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	b, err := protect([]byte(s))
	return base64.StdEncoding.EncodeToString(b), err
}

func unseal(s string) string {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return ""
	}
	p, err := unprotect(b)
	if err != nil {
		return ""
	}
	return string(p)
}

func (c *Config) SetKey(key string) error {
	enc, err := seal(key)
	if err != nil {
		return err
	}
	return c.Update(func(c *Config) { c.EncryptedKey = enc })
}

func (c *Config) SetSpotifyToken(t string) error {
	enc, err := seal(t)
	if err != nil {
		return err
	}
	return c.Update(func(c *Config) { c.SpotifyLogin = enc })
}

func (c *Config) Key() string          { return unseal(c.View().EncryptedKey) }
func (c *Config) SpotifyToken() string { return unseal(c.View().SpotifyToken) }
