package store

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Picture sources.
const (
	SourceInterval    = "interval"
	SourceStateChange = "state_change"
	SourceManual      = "manual"
)

// Mark is the operator's judgement of one spot.
type Mark string

// The possible marks; the empty string means unset.
const (
	Occupied Mark = "occupied"
	Empty    Mark = "empty"
	Unclear  Mark = "unclear"
)

// Picture is the metadata of a saved picture (data-model.md Picture).
type Picture struct {
	ID       string  `json:"id"`
	Source   string  `json:"source"`
	Night    bool    `json:"night"`
	Marks    [2]Mark `json:"marks"` // by vehicle index minus one
	SpotHash string  `json:"spot_hash"`
}

// Marked reports whether any spot has a mark.
func (p Picture) Marked() bool { return p.Marks[0] != "" || p.Marks[1] != "" }

func (s *Store) paths(sub, id string) (jpg, meta string) {
	base := filepath.Join(s.dir, sub, id)
	return base + ".jpg", base + ".json"
}

// SavePicture stores a new unmarked picture in captures/.
func (s *Store) SavePicture(img image.Image, source string, night bool, spotHash string, now time.Time) (Picture, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return Picture{}, err
	}
	p := Picture{ID: NewID(now), Source: source, Night: night, SpotHash: spotHash}
	jpg, meta := s.paths(capturesDir, p.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := WriteAtomic(jpg, buf.Bytes()); err != nil {
		return Picture{}, fmt.Errorf("save picture: %w", err)
	}
	if err := writeJSON(meta, p); err != nil {
		_ = os.Remove(jpg)
		return Picture{}, fmt.Errorf("save picture: %w", err)
	}
	return p, nil
}

// locate returns the directory holding a picture.
func (s *Store) locate(id string) (string, error) {
	if !ValidID(id) {
		return "", ErrNotFound
	}
	for _, sub := range []string{datasetDir, capturesDir} {
		if _, meta := s.paths(sub, id); exists(meta) {
			return sub, nil
		}
	}
	return "", ErrNotFound
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Picture returns the metadata of a picture.
func (s *Store) Picture(id string) (Picture, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, err := s.locate(id)
	if err != nil {
		return Picture{}, err
	}
	var p Picture
	_, meta := s.paths(sub, id)
	err = readJSON(meta, &p)
	return p, err
}

// ImagePath returns the path of the JPEG of a picture.
func (s *Store) ImagePath(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, err := s.locate(id)
	if err != nil {
		return "", err
	}
	jpg, _ := s.paths(sub, id)
	return jpg, nil
}

// Image loads and decodes a picture.
func (s *Store) Image(id string) (*image.RGBA, error) {
	path, err := s.ImagePath(id)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := jpeg.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Src)
	return out, nil
}

// Pictures lists pictures, oldest first: unmarked ones or marked ones.
func (s *Store) Pictures(marked bool) ([]Picture, error) {
	sub := capturesDir
	if marked {
		sub = datasetDir
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dir, sub))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Picture
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !ValidID(id) {
			continue
		}
		var p Picture
		if _, meta := s.paths(sub, id); readJSON(meta, &p) == nil {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Picture) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// SetMarks stores the marks. A first mark moves the picture to dataset/, where
// it is no longer rotated away.
func (s *Store) SetMarks(id string, marks [2]Mark) error {
	for _, m := range marks {
		if m != "" && m != Occupied && m != Empty && m != Unclear {
			return fmt.Errorf("invalid mark %q", m)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, err := s.locate(id)
	if err != nil {
		return err
	}
	jpg, meta := s.paths(sub, id)
	var p Picture
	if err := readJSON(meta, &p); err != nil {
		return err
	}
	p.Marks = marks
	if sub == capturesDir && p.Marked() {
		newJPG, newMeta := s.paths(datasetDir, id)
		if err := os.Rename(jpg, newJPG); err != nil {
			return err
		}
		if err := writeJSON(newMeta, p); err != nil {
			_ = os.Rename(newJPG, jpg)
			return err
		}
		return os.Remove(meta)
	}
	return writeJSON(meta, p)
}

// Delete removes a picture.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, err := s.locate(id)
	if err != nil {
		return err
	}
	jpg, meta := s.paths(sub, id)
	err = os.Remove(jpg)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return errors.Join(err, os.Remove(meta))
}
