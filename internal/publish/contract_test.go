package publish

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"vehicledetector/internal/detect"
)

// broker is a fake that records everything published to it.
type broker struct {
	mu     sync.Mutex
	msgs   []Message
	wills  []Message
	down   bool
	dials  []time.Time
	closed int
	onLost func(error)
}

type conn struct{ b *broker }

func (c conn) Publish(m Message) error {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	if c.b.down {
		return errors.New("broker down")
	}
	c.b.msgs = append(c.b.msgs, m)
	return nil
}

func (c conn) Close() {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	c.b.closed++
}

func (b *broker) dial(_ context.Context, will Message, onLost func(error)) (Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dials = append(b.dials, time.Now())
	if b.down {
		return nil, errors.New("connection refused")
	}
	b.wills = append(b.wills, will)
	b.onLost = onLost
	return conn{b}, nil
}

func (b *broker) messages() []Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Message(nil), b.msgs...)
}

func (b *broker) setDown(down bool) {
	b.mu.Lock()
	b.down = down
	lost := b.onLost
	if down {
		b.onLost = nil
	}
	b.mu.Unlock()
	if down && lost != nil {
		lost(errors.New("connection reset"))
	}
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// start runs a publisher; the returned stop performs the orderly shutdown.
func start(t *testing.T, b *broker) (*Publisher, func()) {
	t.Helper()
	p := New("lot", [2]string{"car1", "car2"}, b.dial, discard)
	p.minBackoff, p.maxBackoff = 5*time.Millisecond, 40*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("publisher did not stop")
			}
		})
	}
	t.Cleanup(stop)
	return p, stop
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func state(name, payload string) Message {
	return Message{Topic: "lot/" + name + "/state", QoS: 1, Retained: true, Payload: payload}
}

func TestStateTopicsAndPayloads(t *testing.T) {
	b := &broker{}
	p, _ := start(t, b)
	waitFor(t, "initial messages", func() bool { return len(b.messages()) == 3 })
	p.SetState(0, detect.Present)
	waitFor(t, "change", func() bool { return len(b.messages()) == 4 })
	p.SetState(0, detect.Present) // unchanged: nothing published
	p.SetState(1, detect.Absent)
	waitFor(t, "second change", func() bool { return len(b.messages()) == 5 })
	got := b.messages()
	if got[3] != state("car1", "present") || got[4] != state("car2", "absent") {
		t.Fatalf("%+v", got)
	}
}
