package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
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
}

func (c *Config) View() configView {
	c.mu.Lock()
	defer c.mu.Unlock()
	return configView{c.LocalToken, c.Model, c.Name, c.City, c.EncryptedKey, c.Installed}
}

func (c *Config) SetKey(key string) error {
	enc := ""
	if key != "" {
		b, err := protect([]byte(key))
		if err != nil {
			return err
		}
		enc = base64.StdEncoding.EncodeToString(b)
	}
	return c.Update(func(c *Config) { c.EncryptedKey = enc })
}

func (c *Config) Key() string {
	b, err := base64.StdEncoding.DecodeString(c.View().EncryptedKey)
	if err != nil || len(b) == 0 {
		return ""
	}
	p, err := unprotect(b)
	if err != nil {
		return ""
	}
	return string(p)
}
