package config

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestQueryPasswordsAreSecrets(t *testing.T) {
	c, err := Load(env(map[string]string{"VD_RTSP_URL": "rtsp://cam/stream?user=bob&password=querypw"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := Redact("cannot open "+c.RTSPURL, c.Secrets()); strings.Contains(got, "querypw") {
		t.Fatal(got)
	}
}

func TestLoggerRedacts(t *testing.T) {
	c, err := Load(env(map[string]string{"VD_MQTT_USERNAME": "u", "VD_MQTT_PASSWORD": "brokerpw", "VD_UI_PASSWORD": "uipass"}))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log := NewLogger(&buf, slog.LevelInfo, c.Secrets())
	log.Info("cannot open "+c.RTSPURL, "url", c.RTSPURL, "err", errors.New("auth brokerpw uipass failed"))
	log.Info("other", "line", "rtsp://bob:other@host/x")
	out := buf.String()
	for _, secret := range []string{"s3cretpw", "brokerpw", "uipass", "bob:other"} {
		if strings.Contains(out, secret) {
			t.Fatalf("%q leaked: %s", secret, out)
		}
	}
	if !strings.Contains(out, `"time"`) || !strings.Contains(out, "cam/stream") {
		t.Fatalf("expected JSON with time and host: %s", out)
	}
}
