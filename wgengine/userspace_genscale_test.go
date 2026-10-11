// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package wgengine

import (
	"net/netip"
	"testing"

	"github.com/tailscale/wireguard-go/device"
	"tailscale.com/types/key"
)

// genscale: OnNoPeer fires for an outbound packet no peer owns, and only then.
func TestPeerForPacketTellsOnNoPeerOnlyWithoutAPeer(t *testing.T) {
	var told []netip.Addr
	e := &userspaceEngine{onNoPeer: func(_, dst netip.Addr, _ []byte) { told = append(told, dst) }}
	known := key.NewNode().Public()

	src := netip.MustParseAddr("fd06:6e7:0:2::4")
	peer := netip.MustParseAddr("fd06:6e7:0:2::5")
	stranger := netip.MustParseAddr("fd06:6e7:0:2::9")

	// The lookup LocalBackend installs: the netmap's addresses and routes.
	lookup := func(dst netip.Addr) (key.NodePublic, bool) {
		if dst == peer {
			return known, true
		}
		return key.NodePublic{}, false
	}

	if pk, ok := e.peerForPacket(lookup, src, peer, nil); !ok || pk != device.NoisePublicKey(known.Raw32()) {
		t.Fatalf("the known peer was not found")
	}
	if len(told) != 0 {
		t.Fatalf("OnNoPeer told %v for a packet that had a peer", told)
	}
	if _, ok := e.peerForPacket(lookup, src, stranger, []byte{0x60}); ok {
		t.Fatalf("a stranger had a peer")
	}
	if len(told) != 1 || told[0] != stranger {
		t.Fatalf("OnNoPeer told %v; want [%v]", told, stranger)
	}

	// No hook, no panic.
	(&userspaceEngine{}).peerForPacket(lookup, src, stranger, nil)
}
