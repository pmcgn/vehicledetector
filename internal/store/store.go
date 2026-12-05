// Package store keeps pictures, marks and models as files (data-model.md).
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const (
	capturesDir = "captures"
	datasetDir  = "dataset"
	modelsDir   = "models"
	idTime      = "20060102T150405.000Z"
)

var idPattern = regexp.MustCompile(`^\d{8}T\d{6}\.\d{3}Z-[0-9a-f]{4}$`)

// ErrNotFound is returned for unknown or malformed ids.
var ErrNotFound = errors.New("not found")

// Store is the data directory.
type Store struct {
	dir string
	mu  sync.Mutex
}

// Open prepares the data directory. A missing or read-only directory is reported
// but still yields a usable Store, so detection can continue with what is readable.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir}
	for _, sub := range []string{capturesDir, datasetDir, modelsDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			return s, fmt.Errorf("data directory not usable: %w", err)
		}
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return s, fmt.Errorf("data directory not writable: %w", err)
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return s, nil
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// NewID builds an id from a UTC time and a random suffix.
func NewID(t time.Time) string {
	var b [2]byte
	_, _ = rand.Read(b[:])
	return t.UTC().Format(idTime) + "-" + hex.EncodeToString(b[:])
}

// ValidID reports whether s has the id format; it must be checked before any
// id is used in a path.
func ValidID(s string) bool { return idPattern.MatchString(s) }

// IDTime returns the time encoded in an id.
func IDTime(id string) (time.Time, error) {
	if !ValidID(id) {
		return time.Time{}, ErrNotFound
	}
	return time.Parse(idTime, id[:len(idTime)])
}

// WriteAtomic writes a file so that readers see either the old or the new content.
func WriteAtomic(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return WriteAtomic(path, data)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
