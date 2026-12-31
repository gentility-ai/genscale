// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package netstack

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// genscale: Close returns with more connections open than the link endpoint's
// queue holds packets. Close ends the queue's reader before it closes the
// stack, and the stack writes to the queue for each connection that is open.
func TestCloseWithMoreConnectionsOpenThanTheQueueHolds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	self := tcpip.AddrFrom16(netip.MustParseAddr("fd06:6e7:0:1::a").As16())
	ns := makeNetstack(t, func(ns *Impl) {
		ns.ProcessLocalIPs = true
		// A short queue, so that a few connections are more than it holds.
		ns.linkEP.q.c = make(chan *stack.PacketBuffer, 16)
	})
	if err := ns.ipstack.AddProtocolAddress(nicID, tcpip.ProtocolAddress{
		Protocol:          header.IPv6ProtocolNumber,
		AddressWithPrefix: self.WithPrefix(),
	}, stack.AddressProperties{}); err != nil {
		t.Fatalf("AddProtocolAddress: %v", err)
	}

	// Connections from the node to itself, open at both ends.
	at := tcpip.FullAddress{NIC: nicID, Addr: self, Port: 8081}
	ln, err := gonet.ListenTCP(ns.ipstack, at, header.IPv6ProtocolNumber)
	if err != nil {
		t.Fatalf("ListenTCP: %v", err)
	}
	defer ln.Close()
	for range cap(ns.linkEP.q.c) + 1 {
		dialed, err := gonet.DialContextTCP(ctx, ns.ipstack, at, header.IPv6ProtocolNumber)
		if err != nil {
			t.Fatalf("DialContextTCP: %v", err)
		}
		defer dialed.Close()
		accepted, err := ln.Accept()
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		defer accepted.Close()
	}

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		ns.Close()
	}()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		ns.linkEP.Close() // lets Close go, and with it the test's cleanup
		<-closed
		t.Fatal("Close did not return: it was waiting for room in the link endpoint's queue")
	}
}
