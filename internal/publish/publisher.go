// Package publish sends vehicle states and availability to the MQTT broker
// (specs/001-parking-vehicle-detection/contracts/mqtt.md).
package publish

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"vehicledetector/internal/detect"
)

const (
	online  = "online"
	offline = "offline"
)

// Message is one MQTT message.
type Message struct {
	Topic    string
	QoS      byte
	Retained bool
	Payload  string
}

// Conn is an established broker connection.
type Conn interface {
	Publish(Message) error
	Close()
}

// Dialer connects to the broker, registering will as the Last Will. onLost is
// called if the connection drops later.
type Dialer func(ctx context.Context, will Message, onLost func(error)) (Conn, error)

// Publisher keeps a connection and publishes the latest states. Nothing is
// queued: after a reconnect only the current values are sent. All network work
// happens in Run, so SetState never blocks.
type Publisher struct {
	prefix string
	names  [2]string
	dial   Dialer
	log    *slog.Logger

	minBackoff, maxBackoff time.Duration

	mu        sync.Mutex
	states    [2]detect.State
	dirty     chan struct{}
	connected atomic.Bool
}

// New returns a publisher with both states unknown.
func New(prefix string, names [2]string, dial Dialer, log *slog.Logger) *Publisher {
	return &Publisher{
		prefix: prefix, names: names, dial: dial, log: log,
		minBackoff: time.Second, maxBackoff: 30 * time.Second,
		states: [2]detect.State{detect.Unknown, detect.Unknown},
		dirty:  make(chan struct{}, 1),
	}
}

// Connected reports whether the broker connection is up.
func (p *Publisher) Connected() bool { return p.connected.Load() }

// SetState records the state of vehicle i; it is sent as soon as possible.
func (p *Publisher) SetState(i int, s detect.State) {
	p.mu.Lock()
	p.states[i] = s
	p.mu.Unlock()
	select {
	case p.dirty <- struct{}{}:
	default:
	}
}

func (p *Publisher) snapshot() [2]detect.State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.states
}

func (p *Publisher) stateMessage(i int, s detect.State) Message {
	return Message{Topic: p.prefix + "/" + p.names[i] + "/state", QoS: 1, Retained: true, Payload: string(s)}
}

func (p *Publisher) availability(v string) Message {
	return Message{Topic: p.prefix + "/availability", QoS: 1, Retained: true, Payload: v}
}

func (p *Publisher) next(d time.Duration) time.Duration { return min(d*2, p.maxBackoff) }

// Run connects, publishes and reconnects until ctx ends. It then publishes
// unknown states and offline, and disconnects.
func (p *Publisher) Run(ctx context.Context) {
	backoff := p.minBackoff
	for ctx.Err() == nil {
		lost := make(chan error, 1)
		c, err := p.dial(ctx, p.availability(offline), func(err error) {
			select {
			case lost <- err:
			default:
			}
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			p.log.Error("broker connection failed", "err", err, "retry_in", backoff.String())
			if !sleep(ctx, backoff) {
				return
			}
			backoff = p.next(backoff)
			continue
		}
		p.log.Info("broker connected")
		backoff = p.minBackoff
		err = p.serve(ctx, c, lost)
		p.connected.Store(false)
		c.Close()
		if err == nil {
			p.log.Info("broker disconnected")
			return
		}
		p.log.Warn("broker connection lost", "err", err)
		if !sleep(ctx, backoff) {
			return
		}
	}
}

// serve publishes over one connection. It returns nil after an orderly stop.
func (p *Publisher) serve(ctx context.Context, c Conn, lost <-chan error) error {
	var sent [2]detect.State
	send := func() error {
		for i, s := range p.snapshot() {
			if s == sent[i] {
				continue
			}
			if err := c.Publish(p.stateMessage(i, s)); err != nil {
				return err
			}
			sent[i] = s
		}
		return nil
	}
	if err := send(); err != nil {
		return err
	}
	if err := c.Publish(p.availability(online)); err != nil {
		return err
	}
	p.connected.Store(true)
	for {
		select {
		case <-ctx.Done():
			for i := range p.names {
				if err := c.Publish(p.stateMessage(i, detect.Unknown)); err != nil {
					p.log.Warn("publish on shutdown failed", "err", err)
					return nil
				}
			}
			if err := c.Publish(p.availability(offline)); err != nil {
				p.log.Warn("publish on shutdown failed", "err", err)
			}
			return nil
		case err := <-lost:
			return err
		case <-p.dirty:
			if err := send(); err != nil {
				return err
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
