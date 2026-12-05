package feed

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestReadPPMStream(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("P6\n2 1\n255\n")
	buf.Write([]byte{1, 2, 3, 4, 5, 6})
	buf.WriteString("P6\n# comment\n1 1\n255\n")
	buf.Write([]byte{7, 8, 9})
	r := bufio.NewReader(&buf)

	w, h, pix, err := ReadPPM(r)
	if err != nil || w != 2 || h != 1 || !bytes.Equal(pix, []byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("first: %d %d %v %v", w, h, pix, err)
	}
	w, _, pix, err = ReadPPM(r)
	if err != nil || w != 1 || pix[2] != 9 {
		t.Fatalf("second: %v %v", pix, err)
	}
	if _, _, _, err = ReadPPM(r); err == nil {
		t.Fatal("expected end of stream")
	}
}

func TestReadPPMRejectsBadInput(t *testing.T) {
	for _, in := range []string{"P5\n1 1\n255\nx", "P6\n99999 99999\n255\n", "P6\n1 1\n65535\nxxxxxx", "P6\n2 2\n255\nxx"} {
		if _, _, _, err := ReadPPM(bufio.NewReader(strings.NewReader(in))); err == nil {
			t.Fatalf("accepted %q", in)
		}
	}
}

func TestHolderIgnoresIdenticalPictures(t *testing.T) {
	var h Holder
	t0 := time.Unix(1000, 0)
	if h.Fresh(t0, time.Second) != nil {
		t.Fatal("empty holder has a frame")
	}
	if !h.Put(1, 1, []byte{1, 2, 3}, t0) {
		t.Fatal("first picture not new")
	}
	if h.Put(1, 1, []byte{1, 2, 3}, t0.Add(8*time.Second)) {
		t.Fatal("identical picture counted as new")
	}
	if h.Fresh(t0.Add(11*time.Second), 10*time.Second) != nil {
		t.Fatal("frozen feed still fresh")
	}
	h.Put(1, 1, []byte{3, 2, 1}, t0.Add(12*time.Second))
	f := h.Fresh(t0.Add(13*time.Second), 10*time.Second)
	if f == nil || f.Image().Pix[0] != 3 || f.Image().Pix[3] != 255 {
		t.Fatal("newest picture missing or wrongly converted")
	}
}
