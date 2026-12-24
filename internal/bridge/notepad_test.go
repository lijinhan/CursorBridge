package bridge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNotePersistence(t *testing.T) {
	s := ProxyService{cfgDir: t.TempDir()}
	if _, err := s.SaveNote("", "笔记", "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveNote("", "笔记", "other"); err == nil {
		t.Fatal("duplicate allowed")
	}
	s2 := ProxyService{cfgDir: s.cfgDir}
	notes, err := s2.ListNotes()
	if err != nil || notes["笔记"] != "one" {
		t.Fatal(notes, err)
	}
	notes, err = s2.SaveNote("笔记", "renamed", "二")
	if err != nil || len(notes) != 1 || notes["renamed"] != "二" {
		t.Fatal(notes, err)
	}
	if notes, err = s2.DeleteNote("renamed"); err != nil || len(notes) != 0 {
		t.Fatal(notes, err)
	}
	path := filepath.Join(s.cfgDir, "notepads.json")
	if err = os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveNote("", "test", ""); err == nil {
		t.Fatal("overwrote malformed file")
	}
}
