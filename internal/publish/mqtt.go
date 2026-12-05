package publish

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"vehicledetector/internal/config"
)

const networkTimeout = 10 * time.Second

type pahoConn struct{ c mqtt.Client }

func (p pahoConn) Publish(m Message) error {
	if !p.c.IsConnectionOpen() {
		return errors.New("not connected")
	}
	t := p.c.Publish(m.Topic, m.QoS, m.Retained, m.Payload)
	if !t.WaitTimeout(networkTimeout) {
		return errors.New("publish timed out")
	}
	return t.Error()
}

// Close disconnects cleanly, so the broker discards the Last Will.
func (p pahoConn) Close() { p.c.Disconnect(250) }

// NewDialer connects with paho. Reconnecting is left to Publisher, so that
// failures are logged and nothing is queued. A failed TLS connection is never
// retried without TLS or without checks.
func NewDialer(m config.MQTT) (Dialer, error) {
	tlsConfig, err := TLSConfig(m)
	if err != nil {
		return nil, err
	}
	scheme := "tcp"
	if tlsConfig != nil {
		scheme = "ssl"
	}
	url := scheme + "://" + net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	return func(ctx context.Context, will Message, onLost func(error)) (Conn, error) {
		opts := mqtt.NewClientOptions().
			AddBroker(url).
			SetClientID(m.ClientID).
			SetCleanSession(true).
			SetAutoReconnect(false).
			SetConnectRetry(false).
			SetConnectTimeout(networkTimeout).
			SetWriteTimeout(networkTimeout).
			SetKeepAlive(30*time.Second).
			SetWill(will.Topic, will.Payload, will.QoS, will.Retained).
			SetConnectionLostHandler(func(_ mqtt.Client, err error) { onLost(err) })
		if m.Username != "" {
			opts.SetUsername(m.Username)
			if m.Password != "" {
				opts.SetPassword(m.Password)
			}
		}
		if tlsConfig != nil {
			opts.SetTLSConfig(tlsConfig.Clone())
		}
		c := mqtt.NewClient(opts)
		t := c.Connect()
		select {
		case <-ctx.Done():
			c.Disconnect(0)
			return nil, ctx.Err()
		case <-t.Done():
		}
		if err := t.Error(); err != nil {
			return nil, err
		}
		return pahoConn{c}, nil
	}, nil
}
