package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Was Jarvis sich über den Nutzer merkt. Liegt als lesbare Datei auf dem PC und
// ist in den Einstellungen sichtbar und löschbar.
type fact struct {
	ID   string    `json:"id"`
	Text string    `json:"text"`
	Date time.Time `json:"date"`
}

type memory struct {
	mu    sync.Mutex
	path  string
	facts []fact
}

func openMemory(dir string) *memory {
	m := &memory{path: filepath.Join(dir, "gedaechtnis.json")}
	if b, err := os.ReadFile(m.path); err == nil && json.Unmarshal(b, &m.facts) != nil {
		_ = os.Rename(m.path, m.path+".kaputt")
	}
	return m
}

func (m *memory) save() error {
	b, err := json.MarshalIndent(m.facts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, b, 0o600)
}

func (m *memory) list() []fact {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]fact{}, m.facts...)
}

func (m *memory) add(text string) error {
	text = strings.Join(strings.Fields(text), " ")
	if m == nil || text == "" {
		return errors.New("Was soll ich mir merken?")
	}
	if len([]rune(text)) > 400 {
		return errors.New("Das ist zu lang zum Merken. Leg dafür lieber eine Datei an.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.facts) >= 200 {
		return errors.New("Mein Gedächtnis ist voll. Lösch bitte etwas in den Einstellungen.")
	}
	m.facts = append(m.facts, fact{newToken()[:8], text, time.Now()})
	return m.save()
}

func (m *memory) remove(id string) error {
	if m == nil {
		return errors.New("Das hatte ich mir nicht gemerkt.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, f := range m.facts {
		if f.ID == id {
			m.facts = append(m.facts[:i], m.facts[i+1:]...)
			return m.save()
		}
	}
	return errors.New("Das hatte ich mir nicht gemerkt.")
}
