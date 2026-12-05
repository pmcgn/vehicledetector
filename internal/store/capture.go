package store

import (
	"errors"
	"image"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Rotate deletes the oldest unmarked pictures until captures/ fits in maxBytes.
// Marked pictures are never touched and do not count.
func (s *Store) Rotate(maxBytes int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dir, capturesDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	sizes := map[string]int64{}
	var total int64
	for _, e := range entries {
		id := strings.TrimSuffix(strings.TrimSuffix(e.Name(), ".jpg"), ".json")
		info, err := e.Info()
		if err != nil || !ValidID(id) {
			continue
		}
		sizes[id] += info.Size()
		total += info.Size()
	}
	ids := make([]string, 0, len(sizes))
	for id := range sizes {
		ids = append(ids, id)
	}
	slices.Sort(ids) // ids start with the time
	for _, id := range ids {
		if total <= maxBytes {
			break
		}
		jpg, meta := s.paths(capturesDir, id)
		for _, p := range []string{jpg, meta} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		total -= sizes[id]
	}
	return nil
}

// Capturer saves pictures automatically when capture is enabled. Failures are
// logged and never stop detection.
type Capturer struct {
	Store    *Store
	Enabled  bool
	Interval time.Duration
	MaxBytes int64
	SpotHash string
	Log      *slog.Logger

	last time.Time
}

// Due reports whether an interval picture should be saved now.
func (c *Capturer) Due(now time.Time) bool {
	return c.Enabled && (c.last.IsZero() || now.Sub(c.last) >= c.Interval)
}

// Save stores one picture and rotates, if capture is enabled.
func (c *Capturer) Save(img image.Image, source string, night bool, now time.Time) {
	if !c.Enabled {
		return
	}
	if source == SourceInterval {
		c.last = now
	}
	if _, err := c.Store.SavePicture(img, source, night, c.SpotHash, now); err != nil {
		c.Log.Error("capture failed", "err", err)
	}
	if err := c.Store.Rotate(c.MaxBytes); err != nil {
		c.Log.Error("capture rotation failed", "err", err)
	}
}
