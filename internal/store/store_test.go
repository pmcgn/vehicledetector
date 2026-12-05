package store

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIDs(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 8e6, time.UTC)
	id := NewID(now)
	if !ValidID(id) {
		t.Fatal(id)
	}
	if got, err := IDTime(id); err != nil || !got.Equal(now) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"", "..", "../etc/passwd", id + "/..", "20260304T050607.008Z-zzzz"} {
		if ValidID(bad) {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestWriteAtomicLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x")
	for _, v := range []string{"one", "two"} {
		if err := WriteAtomic(path, []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	entries, _ := os.ReadDir(dir)
	if string(data) != "two" || len(entries) != 1 {
		t.Fatal(string(data), entries)
	}
}

func TestUnusableDirectoryStillGivesAStore(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(file, "data"))
	if err == nil || s == nil {
		t.Fatal("expected an error and a store")
	}
	if s.ActiveID() != "" {
		t.Fatal("active model in unusable directory")
	}
	if _, err := s.SavePicture(image.NewRGBA(image.Rect(0, 0, 2, 2)), SourceManual, false, "h", time.Now()); err == nil {
		t.Fatal("save should fail")
	}
}
