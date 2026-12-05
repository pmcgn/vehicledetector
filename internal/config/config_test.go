package config

import (
	"strings"
	"testing"
)

func env(over map[string]string) func(string) string {
	m := map[string]string{
		"VD_RTSP_URL":      "rtsp://admin:s3cretpw@cam/stream",
		"VD_VEHICLE1_NAME": "car1",
		"VD_VEHICLE1_SPOT": "0.05,0.4,0.4,0.55",
		"VD_VEHICLE2_NAME": "car2",
		"VD_VEHICLE2_SPOT": "0.55,0.4,0.4,0.55",
		"VD_MQTT_HOST":     "broker",
	}
	for k, v := range over {
		m[k] = v
	}
	return func(k string) string { return m[k] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.MQTT.Port != 1883 || c.MQTT.TLS || c.CaptureEnabled || c.HTTPPort != 8080 || c.MinConfidence != 0.9 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.Vehicles[0].Index != 1 || c.Vehicles[1].Index != 2 {
		t.Fatal("vehicle index")
	}
	if len(c.LooseGates()) != 0 {
		t.Fatal("default gates reported as loose")
	}
	c, err = Load(env(map[string]string{"VD_MQTT_TLS": "true", "VD_EVAL_MIN_PICTURES": "10"}))
	if err != nil || c.MQTT.Port != 8883 || len(c.LooseGates()) != 1 {
		t.Fatalf("tls port or loose gates: %v", err)
	}
}

func TestInvalidSettingsNameTheVariable(t *testing.T) {
	cases := []struct {
		name string
		over map[string]string
		want string
	}{
		{"missing url", map[string]string{"VD_RTSP_URL": ""}, "VD_RTSP_URL"},
		{"bad name", map[string]string{"VD_VEHICLE1_NAME": "My Car"}, "VD_VEHICLE1_NAME"},
		{"same name", map[string]string{"VD_VEHICLE2_NAME": "car1"}, "VD_VEHICLE2_NAME"},
		{"spot outside", map[string]string{"VD_VEHICLE1_SPOT": "0.8,0,0.5,0.5"}, "VD_VEHICLE1_SPOT"},
		{"spot short", map[string]string{"VD_VEHICLE1_SPOT": "0,0,1"}, "VD_VEHICLE1_SPOT"},
		{"same spot", map[string]string{"VD_VEHICLE2_SPOT": "0.05,0.4,0.4,0.55"}, "VD_VEHICLE2_SPOT"},
		{"interval", map[string]string{"VD_ANALYZE_INTERVAL": "10s"}, "VD_ANALYZE_INTERVAL"},
		{"password only", map[string]string{"VD_MQTT_PASSWORD": "hunter22"}, "VD_MQTT_PASSWORD"},
		{"bad ca", map[string]string{"VD_MQTT_TLS_CA": "not a certificate"}, "VD_MQTT_TLS_CA"},
		{"confidence", map[string]string{"VD_MIN_CONFIDENCE": "0.4"}, "VD_MIN_CONFIDENCE"},
		{"wildcard", map[string]string{"VD_MQTT_TOPIC_PREFIX": "a/#"}, "VD_MQTT_TOPIC_PREFIX"},
		{"hwaccel", map[string]string{"VD_FFMPEG_HWACCEL": "cuda"}, "VD_FFMPEG_HWACCEL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(env(tc.over))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want mention of %s", err, tc.want)
			}
			for _, secret := range []string{"s3cretpw", "hunter22"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("secret in error: %v", err)
				}
			}
		})
	}
}
