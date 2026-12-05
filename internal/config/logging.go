package config

import (
	"io"
	"log/slog"
	"regexp"
	"strings"
)

// userInfo matches the credentials part of any URL.
var userInfo = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s"']*@`)

// Redact removes URL credentials and the given secrets from s.
func Redact(s string, secrets []string) string {
	s = userInfo.ReplaceAllString(s, "${1}***@")
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "***")
		}
	}
	return s
}

// NewLogger writes JSON lines to w with all secrets redacted.
func NewLogger(w io.Writer, level slog.Level, secrets []string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			switch a.Value.Kind() {
			case slog.KindString:
				a.Value = slog.StringValue(Redact(a.Value.String(), secrets))
			case slog.KindAny:
				if err, ok := a.Value.Any().(error); ok {
					a.Value = slog.StringValue(Redact(err.Error(), secrets))
				}
			}
			return a
		},
	}))
}
