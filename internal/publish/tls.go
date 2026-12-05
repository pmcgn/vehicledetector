package publish

import (
	"crypto/tls"
	"crypto/x509"
	"errors"

	"vehicledetector/internal/config"
)

// TLSConfig returns the TLS settings, or nil when TLS is disabled.
func TLSConfig(m config.MQTT) (*tls.Config, error) {
	if !m.TLS {
		return nil, nil
	}
	c := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: m.Host}
	if m.TLSInsecure {
		c.InsecureSkipVerify = true // only on explicit request (FR-036)
		return c, nil
	}
	if m.TLSCA != "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(m.TLSCA)) {
			return nil, errors.New("VD_MQTT_TLS_CA does not contain a readable PEM certificate")
		}
		c.RootCAs = pool
	}
	return c, nil
}

// Warnings lists what the operator should be told at every start.
func Warnings(m config.MQTT) []string {
	var out []string
	if m.TLSInsecure {
		if m.TLS {
			out = append(out, "VD_MQTT_TLS_INSECURE is set: the broker certificate is NOT checked")
		} else {
			out = append(out, "VD_MQTT_TLS_INSECURE is ignored because TLS is disabled")
		}
	}
	if !m.TLS && (m.Username != "" || m.Password != "") {
		out = append(out, "TLS is disabled: the MQTT username and password are sent unencrypted")
	}
	return out
}
