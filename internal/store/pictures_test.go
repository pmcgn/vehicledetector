package store

import (
	"image"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMarkMovesToDatasetAndDelete(t *testing.T) {
	s := open(t)
	p, err := s.SavePicture(image.NewRGBA(image.Rect(0, 0, 8, 8)), SourceManual, true, "hash", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	unmarked, _ := s.Pictures(false)
	if len(unmarked) != 1 || unmarked[0].Source != SourceManual || !unmarked[0].Night || unmarked[0].SpotHash != "hash" {
		t.Fatalf("%+v", unmarked)
	}
	if err := s.SetMarks(p.ID, [2]Mark{"nonsense", ""}); err == nil {
		t.Fatal("invalid mark accepted")
	}
	if err := s.SetMarks(p.ID, [2]Mark{Occupied, ""}); err != nil {
		t.Fatal(err)
	}
	unmarked, _ = s.Pictures(false)
	marked, _ := s.Pictures(true)
	if len(unmarked) != 0 || len(marked) != 1 || marked[0].Marks[0] != Occupied {
		t.Fatal(unmarked, marked)
	}
	if err := s.SetMarks(p.ID, [2]Mark{Occupied, Empty}); err != nil {
		t.Fatal(err)
	}
	// Marks survive a restart.
	again, err := Open(s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := again.Picture(p.ID)
	if err != nil || got.Marks != [2]Mark{Occupied, Empty} {
		t.Fatal(got, err)
	}
	if img, err := again.Image(p.ID); err != nil || img.Bounds().Dx() != 8 {
		t.Fatal(err)
	}
	if err := s.Delete(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Picture(p.ID); err != ErrNotFound {
		t.Fatal(err)
	}
	if err := s.Delete("../../x"); err != ErrNotFound {
		t.Fatal(err)
	}
}
