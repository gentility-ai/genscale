// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package magicsock

import (
	"net"
	"testing"
	"time"

	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// Close looks at whether the first connection to a relay is over, and then waits
// to be told, holding c.mu until it waits. What tells it takes c.mu to do so, and
// so cannot tell it in between.
func TestTheEndOfTheFirstRelayConnectionIsToldToAWaitingClose(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0") // takes connections and says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()

	c := newTestConn(t)
	defer c.Close()
	if err := c.SetPrivateKey(key.NewNode()); err != nil {
		t.Fatal(err)
	}
	// An update of the endpoints tells its end as well. This one is over quickly,
	// as there is no relay to measure yet.
	idle := func() {
		for c.endpointsUpdateActive {
			c.muCond.Wait()
		}
	}
	c.ReSTUN("test")
	c.mu.Lock()
	idle()
	c.mu.Unlock()
	c.SetDERPMapWithoutReSTUN(&tailcfg.DERPMap{Regions: map[int]*tailcfg.DERPRegion{1: {RegionID: 1, Nodes: []*tailcfg.DERPNode{{
		Name: "1a", RegionID: 1, HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none",
		DERPPort: silent.Addr().(*net.TCPAddr).Port, STUNPort: -1, InsecureForTests: true,
	}}}}})
	if c.derpWriteChanForRegion(1, key.NodePublic{}) == nil {
		t.Fatal("no connection to the relay was begun")
	}

	ends, told := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(told)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.closed = true                     // as in Close, and no update begins after it
		defer func() { c.closed = false }() // for the Close above
		idle()
		select {
		case <-c.derpStarted:
			t.Error("the connection to the relay was over already")
			close(ends)
			return
		default:
		}
		close(ends)
		c.connCtxCancel()
		<-c.derpStarted
		time.Sleep(50 * time.Millisecond) // what tells it has had the time to
		c.muCond.Wait()
	}()
	<-ends
	select {
	case <-told:
	case <-time.After(5 * time.Second):
		t.Error("nobody was told that the connection is over")
		c.muCond.Broadcast()
		<-told
	}
}
