package publish

import (
	"slices"
	"testing"

	"vehicledetector/internal/detect"
)

func availability(payload string) Message {
	return Message{Topic: "lot/availability", QoS: 1, Retained: true, Payload: payload}
}

func TestConnectPublishesStatesThenOnlineWithLastWill(t *testing.T) {
	b := &broker{}
	p, _ := start(t, b)
	waitFor(t, "connect", func() bool { return len(b.messages()) == 3 })
	want := []Message{state("car1", "unknown"), state("car2", "unknown"), availability("online")}
	if got := b.messages(); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	if b.wills[0] != availability("offline") {
		t.Fatalf("will %+v", b.wills[0])
	}
	if !p.Connected() {
		t.Fatal("not connected")
	}
}

func TestOrderlyStopPublishesUnknownThenOffline(t *testing.T) {
	b := &broker{}
	p, stop := start(t, b)
	p.SetState(0, detect.Present)
	p.SetState(1, detect.Absent)
	waitFor(t, "states", func() bool {
		got := b.messages()
		return slices.Contains(got, state("car2", "absent")) && slices.Contains(got, availability("online"))
	})
	before := len(b.messages())
	stop()
	want := []Message{state("car1", "unknown"), state("car2", "unknown"), availability("offline")}
	if got := b.messages()[before:]; !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	if b.closed != 1 {
		t.Fatal("connection not closed")
	}
}
