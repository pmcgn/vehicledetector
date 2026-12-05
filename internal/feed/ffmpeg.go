package feed

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxBackoff  = 30 * time.Second
	keyframeGap = 5 * time.Second
)

// Reader supervises ffmpeg and keeps the newest picture in Holder.
type Reader struct {
	URL     string
	HWAccel string // "" or "vaapi"
	Timeout time.Duration
	Log     *slog.Logger // must redact credentials
	Command string       // ffmpeg executable; empty means "ffmpeg"

	Holder Holder

	connected atomic.Bool
}

// Connected reports whether the current ffmpeg process has delivered a picture.
func (r *Reader) Connected() bool { return r.connected.Load() }

// Args builds the ffmpeg arguments: decode keyframes only and pass them through
// unchanged as PPM pictures on stdout (research.md §2).
func Args(url, hwaccel string) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	if hwaccel != "" {
		args = append(args, "-hwaccel", hwaccel)
	}
	if strings.HasPrefix(url, "rtsp://") || strings.HasPrefix(url, "rtsps://") {
		// -timeout is in microseconds.
		args = append(args, "-rtsp_transport", "tcp", "-timeout", "10000000")
	}
	return append(args,
		// One decoder thread and no buffering: with keyframes only, every picture
		// held back would cost a whole keyframe interval, and the load stays low.
		"-threads", "1", "-flags", "low_delay",
		"-skip_frame", "nokey",
		"-i", url,
		"-an", "-sn", "-dn",
		"-vf", "scale='min(1280,iw)':-2",
		"-fps_mode", "passthrough",
		"-pix_fmt", "rgb24",
		"-f", "image2pipe", "-c:v", "ppm", "pipe:1",
	)
}

// Run keeps ffmpeg running until ctx ends.
func (r *Reader) Run(ctx context.Context) {
	backoff := time.Second
	hw := r.HWAccel
	for ctx.Err() == nil {
		got := r.once(ctx, hw)
		r.connected.Store(false)
		if ctx.Err() != nil {
			return
		}
		if got {
			backoff = time.Second
			r.Log.Warn("feed lost")
		} else {
			r.Log.Error("feed could not be opened", "retry_in", backoff.String())
			if r.HWAccel != "" {
				// Alternate with software decoding in case the device is the problem.
				if hw == "" {
					hw = r.HWAccel
				} else {
					hw = ""
					r.Log.Warn("trying software decoding")
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if !got {
			backoff = min(backoff*2, maxBackoff)
		}
	}
}

// once runs ffmpeg until it ends or stops delivering pictures.
func (r *Reader) once(ctx context.Context, hw string) (gotPicture bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	name := r.Command
	if name == "" {
		name = "ffmpeg"
	}
	cmd := exec.CommandContext(ctx, name, Args(r.URL, hw)...)
	cmd.WaitDelay = 3 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.Log.Error("ffmpeg pipe", "err", err)
		return false
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		r.Log.Error("ffmpeg pipe", "err", err)
		return false
	}
	if err := cmd.Start(); err != nil {
		r.Log.Error("ffmpeg start", "err", err)
		return false
	}

	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		s := bufio.NewScanner(stderr)
		for n := 0; s.Scan(); n++ {
			if n < 20 {
				r.Log.Warn("ffmpeg", "message", s.Text())
			}
		}
		_, _ = io.Copy(io.Discard, stderr)
	}()

	// The watchdog kills ffmpeg when no new picture arrives within the timeout.
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if time.Since(time.Unix(0, last.Load())) > r.Timeout+5*time.Second {
					r.Log.Warn("no new picture from feed, restarting ffmpeg")
					cancel()
					return
				}
			}
		}
	}()

	br := bufio.NewReaderSize(stdout, 1<<20)
	var previous time.Time
	warned := false
	for {
		w, h, pix, err := ReadPPM(br)
		if err != nil {
			break
		}
		now := time.Now()
		if !r.Holder.Put(w, h, pix, now) {
			continue
		}
		last.Store(now.UnixNano())
		if !gotPicture {
			gotPicture = true
			r.connected.Store(true)
			r.Log.Info("feed connected", "width", w, "height", h)
		} else if gap := now.Sub(previous); gap > keyframeGap+500*time.Millisecond && !warned {
			warned = true
			r.Log.Warn("pictures arrive more than 5 s apart; set the camera's keyframe interval to 5 s or less", "gap", gap.String())
		}
		previous = now
	}
	cancel()
	<-errDone
	_ = cmd.Wait()
	return gotPicture
}
