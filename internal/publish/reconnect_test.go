package publish

import (
	"slices"
	"testing"
	"time"

	"vehicledetector/internal/detect"
)

func TestReconnectSendsOnlyTheLatestState(t *testing.T) {
	b := &broker{}
	p, _ := start(t, b)
	waitFor(t, "connect", func() bool { return len(b.messages()) == 3 })

	b.setDown(true)
	waitFor(t, "disconnect", func() bool { return !p.Connected() })
	before := len(b.messages())
	p.SetState(0, detect.Present)
	p.SetState(0, detect.Absent)
	p.SetState(0, detect.Present)
	time.Sleep(60 * time.Millisecond)
	b.setDown(false)

	waitFor(t, "republish", func() bool { return len(b.messages()) == before+3 })
	time.Sleep(20 * time.Millisecond)
	want := []Message{state("car1", "present"), state("car2", "unknown"), availability("online")}
	if got := b.messages()[before:]; !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	p := New("lot", [2]string{"a", "b"}, nil, discard)
	if p.minBackoff != time.Second || p.maxBackoff != 30*time.Second {
		t.Fatal("defaults")
	}
	d, got := p.minBackoff, []time.Duration{}
	for range 7 {
		got = append(got, d)
		d = p.next(d)
	}
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30}
	for i, w := range want {
		if got[i] != w*time.Second {
			t.Fatal(got)
		}
	}
}

func TestStopWhileBrokerIsDown(t *testing.T) {
	b := &broker{down: true}
	_, stop := start(t, b)
	waitFor(t, "attempts", func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		return len(b.dials) >= 3
	})
	stop() // must return promptly
}
