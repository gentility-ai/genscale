// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package derp

import (
	"bufio"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"tailscale.com/tstest"
	"tailscale.com/types/key"
)

// stalledConn is a relay connection whose peer has stopped taking bytes: a
// Write blocks until the connection is closed, as a TCP write does once the
// send buffer is full and nothing is acknowledged.
type stalledConn struct {
	net.Conn
	writing   chan struct{} // closed when the first Write is blocked
	closed    chan struct{}
	writeOnce sync.Once
	closeOnce sync.Once
}

func newStalledConn() *stalledConn {
	return &stalledConn{writing: make(chan struct{}), closed: make(chan struct{})}
}

func (c *stalledConn) Write(p []byte) (int, error) {
	c.writeOnce.Do(func() { close(c.writing) })
	<-c.closed
	return 0, errors.New("use of closed network connection")
}

func (c *stalledConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

// genscale: a send to a relay that has stopped taking bytes ends with an
// error and a closed connection, so the caller redials. Upstream blocks in
// the write for as long as the connection lives.
func TestGenscaleSendToAStalledRelayClosesTheConnection(t *testing.T) {
	sends := map[string]func(c *Client) error{
		"packet": func(c *Client) error { return c.send(key.NodePublic{}, make([]byte, 1000)) },
		"ping":   func(c *Client) error { return c.SendPing([8]byte{}) },
		"pong":   func(c *Client) error { return c.SendPong([8]byte{}) },
	}
	for name, send := range sends {
		t.Run(name, func(t *testing.T) {
			conn := newStalledConn()
			clock := tstest.NewClock(tstest.ClockOpts{})
			c := &Client{nc: conn, bw: bufio.NewWriter(conn), clock: clock}

			done := make(chan error, 1)
			go func() { done <- send(c) }()

			select {
			case <-conn.writing:
			case <-time.After(5 * time.Second):
				t.Fatal("the send never reached the connection")
			}
			select {
			case err := <-done:
				t.Fatalf("the send returned before its deadline: %v", err)
			case <-time.After(50 * time.Millisecond):
			}

			clock.Advance(sendTimeout)

			select {
			case err := <-done:
				if err == nil {
					t.Fatal("a send that never left reported no error")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the send is still blocked past its deadline")
			}
			select {
			case <-conn.closed:
			default:
				t.Fatal("the stalled connection was left open")
			}
		})
	}
}

// genscale: a send that goes through leaves the connection alone when the
// deadline's moment comes afterwards.
func TestGenscaleSendThatCompletesLeavesTheConnectionOpen(t *testing.T) {
	conn := newStalledConn()
	clock := tstest.NewClock(tstest.ClockOpts{})
	c := &Client{nc: conn, bw: bufio.NewWriter(new(countWriter)), clock: clock}

	if err := c.send(key.NodePublic{}, make([]byte, 1000)); err != nil {
		t.Fatal(err)
	}
	clock.Advance(2 * sendTimeout)

	select {
	case <-conn.closed:
		t.Fatal("a completed send closed the connection")
	default:
	}
}
