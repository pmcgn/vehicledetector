package store

import (
	"image"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestRotationRemovesOldestUnmarkedOnly(t *testing.T) {
	s := open(t)
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var ids []string
	for i := range 4 {
		p, err := s.SavePicture(img, SourceInterval, false, "h", base.Add(time.Duration(i)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	if err := s.SetMarks(ids[0], [2]Mark{Empty, Empty}); err != nil {
		t.Fatal(err)
	}
	if err := s.Rotate(1); err != nil {
		t.Fatal(err)
	}
	unmarked, _ := s.Pictures(false)
	marked, _ := s.Pictures(true)
	if len(unmarked) != 0 || len(marked) != 1 {
		t.Fatal(unmarked, marked)
	}
}

func TestCapturer(t *testing.T) {
	s := open(t)
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	now := time.Now()
	c := &Capturer{Store: s, Interval: time.Minute, MaxBytes: 1 << 20, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if c.Due(now) {
		t.Fatal("disabled capture is due")
	}
	c.Save(img, SourceStateChange, false, now)
	if got, _ := s.Pictures(false); len(got) != 0 {
		t.Fatal("disabled capture saved a picture")
	}
	c.Enabled = true
	if !c.Due(now) {
		t.Fatal("first picture not due")
	}
	c.Save(img, SourceInterval, false, now)
	if c.Due(now.Add(30*time.Second)) || !c.Due(now.Add(time.Minute)) {
		t.Fatal("interval")
	}
	broken, _ := Open("/dev/null/nowhere")
	c.Store = broken
	c.Save(img, SourceInterval, false, now) // must not panic
}
