// Package notepad stores named notes in the local application directory.
package notepad

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cursorbridge/internal/safefile"
)

var mu sync.Mutex

type Store struct{ Dir string }

func (s Store) read() (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, "notepads.json"))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var notes map[string]string
	if err = json.Unmarshal(b, &notes); err != nil {
		return nil, err
	}
	if notes == nil {
		return nil, errors.New("invalid notepad file")
	}
	return notes, nil
}
func (s Store) List() (map[string]string, error) {
	mu.Lock()
	defer mu.Unlock()
	return s.read()
}

// Save creates a note when previous is empty, otherwise updates or renames it.
// A nil text deletes the previous note.
func (s Store) Save(previous, name string, text *string) (map[string]string, error) {
	mu.Lock()
	defer mu.Unlock()
	notes, err := s.read()
	if err != nil {
		return nil, err
	}
	if previous != "" {
		if _, ok := notes[previous]; !ok {
			return nil, os.ErrNotExist
		}
		delete(notes, previous)
	}
	if text != nil {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, errors.New("missing note name")
		}
		if _, ok := notes[name]; ok {
			return nil, os.ErrExist
		}
		notes[name] = *text
	} else if previous == "" {
		return nil, errors.New("missing note name")
	}
	b, err := json.MarshalIndent(notes, "", "  ")
	if err != nil {
		return nil, err
	}
	if err = safefile.Write(filepath.Join(s.Dir, "notepads.json"), b, 0600); err != nil {
		return nil, err
	}
	return notes, nil
}
