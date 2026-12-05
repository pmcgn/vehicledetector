// Package feed reads pictures from the camera stream through ffmpeg.
package feed

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"strconv"
	"sync"
	"time"
)

// maxPixels bounds the memory used by one picture.
const maxPixels = 4096 * 2304

// Frame is one decoded picture (data-model.md Frame). Pix holds packed RGB.
type Frame struct {
	Width, Height int
	Pix           []byte
	Arrived       time.Time
}

// Image converts the frame to an RGBA image.
func (f *Frame) Image() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	for i, j := 0, 0; i+2 < len(f.Pix); i, j = i+3, j+4 {
		img.Pix[j] = f.Pix[i]
		img.Pix[j+1] = f.Pix[i+1]
		img.Pix[j+2] = f.Pix[i+2]
		img.Pix[j+3] = 255
	}
	return img
}

func token(r *bufio.Reader) (string, error) {
	var b []byte
	for {
		c, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		switch {
		case c == '#' && len(b) == 0:
			if _, err := r.ReadString('\n'); err != nil {
				return "", err
			}
		case c == ' ' || c == '\n' || c == '\r' || c == '\t':
			if len(b) > 0 {
				return string(b), nil
			}
		default:
			if len(b) > 16 {
				return "", errors.New("ppm: header field too long")
			}
			b = append(b, c)
		}
	}
}

// ReadPPM reads the next binary PPM (P6, 8 bit) picture from a stream.
func ReadPPM(r *bufio.Reader) (width, height int, pix []byte, err error) {
	magic, err := token(r)
	if err != nil {
		return 0, 0, nil, err
	}
	if magic != "P6" {
		return 0, 0, nil, fmt.Errorf("ppm: unexpected magic %q", magic)
	}
	var v [3]int
	for i := range v {
		s, err := token(r)
		if err != nil {
			return 0, 0, nil, err
		}
		if v[i], err = strconv.Atoi(s); err != nil || v[i] <= 0 {
			return 0, 0, nil, fmt.Errorf("ppm: bad header value %q", s)
		}
	}
	width, height = v[0], v[1]
	if v[2] != 255 || width > maxPixels || height > maxPixels || width*height > maxPixels {
		return 0, 0, nil, fmt.Errorf("ppm: unsupported picture %dx%d max %d", width, height, v[2])
	}
	pix = make([]byte, width*height*3)
	if _, err := io.ReadFull(r, pix); err != nil {
		return 0, 0, nil, err
	}
	return width, height, pix, nil
}

// Holder keeps only the newest frame.
type Holder struct {
	mu     sync.Mutex
	latest *Frame
}

// Put stores a picture. A picture identical to the previous one is ignored, so a
// frozen camera does not look alive. It reports whether the picture was new.
func (h *Holder) Put(width, height int, pix []byte, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.latest != nil && h.latest.Width == width && h.latest.Height == height && bytes.Equal(h.latest.Pix, pix) {
		return false
	}
	h.latest = &Frame{Width: width, Height: height, Pix: pix, Arrived: now}
	return true
}

// Latest returns the newest frame, or nil. The frame must not be modified.
func (h *Holder) Latest() *Frame {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.latest
}

// Fresh returns the newest frame if it arrived within timeout, else nil.
func (h *Holder) Fresh(now time.Time, timeout time.Duration) *Frame {
	f := h.Latest()
	if f == nil || now.Sub(f.Arrived) > timeout {
		return nil
	}
	return f
}
