// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

//go:build !ts_omit_netstack

package ipnlocal

import (
	"bufio"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"testing"
	"time"

	"tailscale.com/feature/buildfeatures"
)

// genscale: a build that has no web client does not say that it runs one, and
// the service address answers on port 80 without it. A build that has one asks
// the netmap. It is to be run with and without `-tags ts_omit_webclient`: each
// build is one half.
func TestABuildWithoutTheWebClientDoesNotRunIt(t *testing.T) {
	b := newTestLocalBackend(t)
	b.webClientAtomicBool.Store(true) // as with a netmap that does not turn it off
	b.exposeRemoteWebClientAtomicBool.Store(true)
	built := buildfeatures.HasWebClient && runtime.GOOS != "ios" && runtime.GOOS != "android"
	if got := b.ShouldRunWebClient(); got != built {
		t.Errorf("ShouldRunWebClient = %v, want %v", got, built)
	}
	if got := b.ShouldExposeRemoteWebClient(); got != built {
		t.Errorf("ShouldExposeRemoteWebClient = %v, want %v", got, built)
	}
	if built {
		b.webClientAtomicBool.Store(false) // as with a netmap that turns it off
		if b.ShouldRunWebClient() || b.ShouldExposeRemoteWebClient() {
			t.Error("the web client runs where the netmap turns it off")
		}
		return
	}

	handler, _ := b.TCPHandlerForDst(
		netip.MustParseAddrPort("[fd06:6e7:0:1::a]:40000"), netip.AddrPortFrom(magicDNSIPv6, 80))
	if handler == nil {
		t.Fatal("nothing answers on port 80 of the service address")
	}
	caller, served := net.Pipe()
	defer caller.Close()
	defer served.Close()
	caller.SetDeadline(time.Now().Add(10 * time.Second))
	go handler(served)
	req, err := http.NewRequest("GET", "http://["+magicDNSIPv6.String()+"]/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := req.Write(caller); err != nil {
		t.Fatalf("sending a request to port 80 of the service address: %v", err)
	}
	res, err := http.ReadResponse(bufio.NewReader(caller), req)
	if err != nil {
		t.Fatalf("port 80 of the service address gave no answer: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("port 80 of the service address answered %s, want 200", res.Status)
	}
}
