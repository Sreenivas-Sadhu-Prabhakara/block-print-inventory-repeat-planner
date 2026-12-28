package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/block-print-inventory-repeat-planner/internal/blockprint"
)

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestCutOffDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte(`{"blocks":[{"code":"A1"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off data file opened")
	}
}

func TestSavedAndReopened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *blockprint.Register) error {
		_, err := r.AddBlock(blockprint.Block{Code: "A1", Kind: "block", Width: 15000, Height: 15000}, "Rack 1", "", fixedNow())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file %v mode %v", err, info.Mode())
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *blockprint.Register) {
		if len(r.Blocks) != 1 || len(r.Moves) != 1 || r.Settings.OutDays != 7 {
			t.Fatalf("reopened %+v", r)
		}
	})
}

func TestFailedWriteChangesNothing(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *blockprint.Register) error { r.Settings.OutDays = 30; return errors.New("no") }); err == nil {
		t.Fatal("expected the error back")
	}
	s.Read(func(r *blockprint.Register) {
		if r.Settings.OutDays != 7 {
			t.Fatal("a rejected edit stayed in memory")
		}
	})
}
