package publish

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	server "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"

	"vehicledetector/internal/config"
)

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
}

func sign(t *testing.T, tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func newAuthority(t *testing.T) authority {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der := sign(t, tmpl, tmpl, &key.PublicKey, key)
	cert, _ := x509.ParseCertificate(der)
	return authority{cert, key, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

func (a authority) issue(t *testing.T, ip string, expired bool) tls.Certificate {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	until := time.Now().Add(time.Hour)
	if expired {
		until = time.Now().Add(-time.Minute)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "broker"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: until,
		IPAddresses: []net.IP{net.ParseIP(ip)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	return tls.Certificate{Certificate: [][]byte{sign(t, tmpl, a.cert, &key.PublicKey, a.key)}, PrivateKey: key}
}

type loginHook struct {
	server.HookBase
	user, password string
}

func (h *loginHook) ID() string { return "login" }
func (h *loginHook) Provides(b byte) bool {
	return b == server.OnConnectAuthenticate || b == server.OnACLCheck
}
func (h *loginHook) OnACLCheck(*server.Client, string, bool) bool { return true }
func (h *loginHook) OnConnectAuthenticate(_ *server.Client, p packets.Packet) bool {
	return string(p.Connect.Username) == h.user && string(p.Connect.Password) == h.password
}

// realBroker starts an in-process MQTT broker and returns its port.
func realBroker(t *testing.T, tlsConfig *tls.Config, login *loginHook) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	s := server.New(&server.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if login != nil {
		err = s.AddHook(login, nil)
	} else {
		err = s.AddHook(new(auth.AllowHook), nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	cfg := listeners.Config{ID: "t", Address: "127.0.0.1:" + strconv.Itoa(port), TLSConfig: tlsConfig}
	if err := s.AddListener(listeners.NewTCP(cfg)); err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return port
}

func tryConnect(t *testing.T, m config.MQTT) error {
	t.Helper()
	m.ClientID = "test"
	dial, err := NewDialer(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := dial(ctx, Message{Topic: "lot/availability", QoS: 1, Retained: true, Payload: "offline"}, func(error) {})
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Publish(Message{Topic: "lot/car1/state", QoS: 1, Retained: true, Payload: "present"})
}

// Spec User Story 3, scenarios 6 and 7.
func TestLogin(t *testing.T) {
	open := realBroker(t, nil, nil)
	if err := tryConnect(t, config.MQTT{Host: "127.0.0.1", Port: open}); err != nil {
		t.Fatalf("anonymous: %v", err)
	}
	protected := realBroker(t, nil, &loginHook{user: "u", password: "pw"})
	if err := tryConnect(t, config.MQTT{Host: "127.0.0.1", Port: protected, Username: "u", Password: "pw"}); err != nil {
		t.Fatalf("login: %v", err)
	}
	if err := tryConnect(t, config.MQTT{Host: "127.0.0.1", Port: protected}); err == nil {
		t.Fatal("anonymous accepted by protected broker")
	}
}

// Spec User Story 3, scenarios 8 to 11.
func TestTLS(t *testing.T) {
	ca, other := newAuthority(t), newAuthority(t)
	serve := func(cert tls.Certificate) int {
		return realBroker(t, &tls.Config{Certificates: []tls.Certificate{cert}}, nil)
	}
	good := serve(ca.issue(t, "127.0.0.1", false))
	cases := []struct {
		name string
		port int
		ca   string
	}{
		{"untrusted", good, ""},
		{"another authority", good, other.pem},
		{"expired", serve(ca.issue(t, "127.0.0.1", true)), ca.pem},
		{"wrong host", serve(ca.issue(t, "10.0.0.1", false)), ca.pem},
	}
	for _, c := range cases {
		m := config.MQTT{Host: "127.0.0.1", Port: c.port, TLS: true, TLSCA: c.ca}
		err := tryConnect(t, m)
		if err == nil || !strings.Contains(err.Error(), "certificate") {
			t.Fatalf("%s: want a certificate error, got %v", c.name, err)
		}
		m.TLSInsecure = true
		if err := tryConnect(t, m); err != nil {
			t.Fatalf("%s with insecure flag: %v", c.name, err)
		}
	}
	if err := tryConnect(t, config.MQTT{Host: "127.0.0.1", Port: good, TLS: true, TLSCA: ca.pem}); err != nil {
		t.Fatalf("own authority: %v", err)
	}
	// No fallback: a TLS client never talks to a plain listener.
	plain := realBroker(t, nil, nil)
	if err := tryConnect(t, config.MQTT{Host: "127.0.0.1", Port: plain, TLS: true, TLSInsecure: true}); err == nil {
		t.Fatal("fell back to an unencrypted connection")
	}
}

func TestSettingsAndWarnings(t *testing.T) {
	if c, err := TLSConfig(config.MQTT{TLSInsecure: true}); c != nil || err != nil {
		t.Fatal("TLS config without TLS")
	}
	c, err := TLSConfig(config.MQTT{TLS: true, Host: "broker"})
	if err != nil || c.InsecureSkipVerify || c.ServerName != "broker" || c.RootCAs != nil {
		t.Fatal("default checks")
	}
	count := func(m config.MQTT) int { return len(Warnings(m)) }
	if count(config.MQTT{}) != 0 || count(config.MQTT{TLS: true, Username: "u"}) != 0 {
		t.Fatal("unwanted warning")
	}
	if count(config.MQTT{TLS: true, TLSInsecure: true}) != 1 || count(config.MQTT{TLSInsecure: true, Username: "u"}) != 2 {
		t.Fatal("missing warning")
	}
}
