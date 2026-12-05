// Package config loads and validates the settings from environment variables
// (specs/001-parking-vehicle-detection/contracts/configuration.md).
package config

import (
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Default activation gates.
const (
	DefaultMinPictures = 200
	DefaultMinAccuracy = 0.99
	DefaultMaxUnknown  = 0.05
)

// Rect is a parking spot as fractions of the picture.
type Rect struct{ X, Y, W, H float64 }

// Vehicle is one of the two known vehicles (data-model.md Vehicle).
type Vehicle struct {
	Index int // 1 or 2
	Name  string
	Spot  Rect
}

// MQTT holds the broker connection settings.
type MQTT struct {
	Host        string
	Port        int
	Username    string
	Password    string
	ClientID    string
	TopicPrefix string
	TLS         bool
	TLSInsecure bool
	TLSCA       string
}

// Config is the complete, validated configuration.
type Config struct {
	RTSPURL  string
	Vehicles [2]Vehicle
	MQTT     MQTT

	AnalyzeInterval time.Duration
	ConfirmPeriod   time.Duration
	FeedTimeout     time.Duration
	MinConfidence   float64
	HWAccel         string

	DataDir         string
	CaptureEnabled  bool
	CaptureInterval time.Duration
	CaptureMaxBytes int64

	EvalMinPictures int
	EvalMinAccuracy float64
	EvalMaxUnknown  float64

	HTTPPort   int
	UIUsername string
	UIPassword string
	LogLevel   slog.Level
}

var (
	namePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)
)

type loader struct {
	get  func(string) string
	errs []error
}

// fail records an error. The message must never contain a secret value.
func (l *loader) fail(name, format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf("%s: "+format, append([]any{name}, args...)...))
}

func (l *loader) str(name, def string) string {
	if v := strings.TrimSpace(l.get(name)); v != "" {
		return v
	}
	return def
}

func (l *loader) required(name string) string {
	v := l.str(name, "")
	if v == "" {
		l.fail(name, "is required")
	}
	return v
}

func (l *loader) boolean(name string) bool {
	v := l.str(name, "false")
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.fail(name, "must be true or false")
	}
	return b
}

func (l *loader) integer(name string, def, min, max int64) int64 {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < min || n > max {
		l.fail(name, "must be a whole number between %d and %d", min, max)
		return def
	}
	return n
}

func (l *loader) fraction(name string, def float64) float64 {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || f < 0 || f > 1 {
		l.fail(name, "must be a number between 0 and 1")
		return def
	}
	return f
}

func (l *loader) duration(name string, def time.Duration) time.Duration {
	v := l.str(name, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		l.fail(name, "must be a positive duration such as 5s or 10m")
		return def
	}
	return d
}

func (l *loader) rect(name string) Rect {
	v := l.required(name)
	if v == "" {
		return Rect{}
	}
	parts := strings.Split(v, ",")
	var f [4]float64
	ok := len(parts) == 4
	for i := 0; ok && i < 4; i++ {
		x, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		ok = err == nil && x >= 0 && x <= 1
		f[i] = x
	}
	const eps = 1e-9
	if !ok || f[2] <= 0 || f[3] <= 0 || f[0]+f[2] > 1+eps || f[1]+f[3] > 1+eps {
		l.fail(name, "must be x,y,w,h as fractions 0-1 lying inside the picture")
		return Rect{}
	}
	return Rect{f[0], f[1], f[2], f[3]}
}

// Load reads the settings through get (normally os.Getenv).
func Load(get func(string) string) (*Config, error) {
	l := &loader{get: get}
	c := &Config{}

	c.RTSPURL = l.required("VD_RTSP_URL")
	if strings.HasPrefix(c.RTSPURL, "-") {
		l.fail("VD_RTSP_URL", "must be a stream address")
	}

	for i := range c.Vehicles {
		n := strconv.Itoa(i + 1)
		nameVar := "VD_VEHICLE" + n + "_NAME"
		v := Vehicle{Index: i + 1, Name: l.required(nameVar), Spot: l.rect("VD_VEHICLE" + n + "_SPOT")}
		if v.Name != "" && !namePattern.MatchString(v.Name) {
			l.fail(nameVar, "may only contain a-z, 0-9, _ and -")
		}
		c.Vehicles[i] = v
	}
	if c.Vehicles[0].Name != "" && c.Vehicles[0].Name == c.Vehicles[1].Name {
		l.fail("VD_VEHICLE2_NAME", "must differ from VD_VEHICLE1_NAME")
	}
	if c.Vehicles[0].Spot != (Rect{}) && c.Vehicles[0].Spot == c.Vehicles[1].Spot {
		l.fail("VD_VEHICLE2_SPOT", "must differ from VD_VEHICLE1_SPOT")
	}

	m := &c.MQTT
	m.Host = l.required("VD_MQTT_HOST")
	if strings.ContainsAny(m.Host, "/ @") {
		l.fail("VD_MQTT_HOST", "must be a host name or address without scheme or port")
	}
	m.TLS = l.boolean("VD_MQTT_TLS")
	m.TLSInsecure = l.boolean("VD_MQTT_TLS_INSECURE")
	defPort := int64(1883)
	if m.TLS {
		defPort = 8883
	}
	m.Port = int(l.integer("VD_MQTT_PORT", defPort, 1, 65535))
	m.Username = l.str("VD_MQTT_USERNAME", "")
	m.Password = l.get("VD_MQTT_PASSWORD")
	if m.Password != "" && m.Username == "" {
		l.fail("VD_MQTT_PASSWORD", "is set but VD_MQTT_USERNAME is empty")
	}
	m.ClientID = l.str("VD_MQTT_CLIENT_ID", "vehicledetector")
	m.TopicPrefix = l.str("VD_MQTT_TOPIC_PREFIX", "vehicledetector")
	if strings.ContainsAny(m.TopicPrefix, "+#") || strings.HasSuffix(m.TopicPrefix, "/") || strings.HasPrefix(m.TopicPrefix, "$") {
		l.fail("VD_MQTT_TOPIC_PREFIX", "must not contain wildcards, start with $ or end with /")
	}
	m.TLSCA = l.str("VD_MQTT_TLS_CA", "")
	if m.TLSCA != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(m.TLSCA)) {
		l.fail("VD_MQTT_TLS_CA", "does not contain a readable PEM certificate")
	}

	c.AnalyzeInterval = l.duration("VD_ANALYZE_INTERVAL", 5*time.Second)
	c.ConfirmPeriod = l.duration("VD_CONFIRM_PERIOD", 10*time.Second)
	if c.AnalyzeInterval >= c.ConfirmPeriod {
		l.fail("VD_ANALYZE_INTERVAL", "must be shorter than VD_CONFIRM_PERIOD")
	}
	c.FeedTimeout = l.duration("VD_FEED_TIMEOUT", 10*time.Second)
	c.MinConfidence = l.fraction("VD_MIN_CONFIDENCE", 0.90)
	if c.MinConfidence <= 0.5 || c.MinConfidence >= 1 {
		l.fail("VD_MIN_CONFIDENCE", "must be greater than 0.5 and below 1")
	}
	c.HWAccel = l.str("VD_FFMPEG_HWACCEL", "")
	if c.HWAccel != "" && c.HWAccel != "vaapi" {
		l.fail("VD_FFMPEG_HWACCEL", "must be empty or vaapi")
	}

	c.DataDir = l.str("VD_DATA_DIR", "/data")
	c.CaptureEnabled = l.boolean("VD_CAPTURE_ENABLED")
	c.CaptureInterval = l.duration("VD_CAPTURE_INTERVAL", 10*time.Minute)
	c.CaptureMaxBytes = l.integer("VD_CAPTURE_MAX_BYTES", 1<<30, 1, math.MaxInt64)

	c.EvalMinPictures = int(l.integer("VD_EVAL_MIN_PICTURES", DefaultMinPictures, 1, 1_000_000))
	c.EvalMinAccuracy = l.fraction("VD_EVAL_MIN_ACCURACY", DefaultMinAccuracy)
	c.EvalMaxUnknown = l.fraction("VD_EVAL_MAX_UNKNOWN", DefaultMaxUnknown)

	c.HTTPPort = int(l.integer("VD_HTTP_PORT", 8080, 1, 65535))
	c.UIUsername = l.str("VD_UI_USERNAME", "admin")
	c.UIPassword = l.get("VD_UI_PASSWORD")

	if err := c.LogLevel.UnmarshalText([]byte(l.str("VD_LOG_LEVEL", "info"))); err != nil {
		l.fail("VD_LOG_LEVEL", "must be debug, info, warn or error")
	}

	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	return c, nil
}

// LooseGates names the activation gates that are weaker than their defaults.
func (c *Config) LooseGates() []string {
	var out []string
	if c.EvalMinPictures < DefaultMinPictures {
		out = append(out, "VD_EVAL_MIN_PICTURES")
	}
	if c.EvalMinAccuracy < DefaultMinAccuracy {
		out = append(out, "VD_EVAL_MIN_ACCURACY")
	}
	if c.EvalMaxUnknown > DefaultMaxUnknown {
		out = append(out, "VD_EVAL_MAX_UNKNOWN")
	}
	return out
}

// Secrets returns every secret value so that it can be removed from log output.
func (c *Config) Secrets() []string {
	var out []string
	add := func(s string) {
		if len(s) >= 3 {
			out = append(out, s)
		}
	}
	add(c.MQTT.Password)
	add(c.UIPassword)
	if u, err := url.Parse(c.RTSPURL); err == nil {
		if u.User != nil {
			if p, ok := u.User.Password(); ok {
				add(u.User.String())
				add(p)
			}
		}
		// Some cameras take the login as query parameters.
		for key, values := range u.Query() {
			k := strings.ToLower(key)
			if strings.Contains(k, "pass") || strings.Contains(k, "pwd") || strings.Contains(k, "token") || strings.Contains(k, "secret") {
				for _, v := range values {
					add(v)
				}
			}
		}
	}
	return out
}
