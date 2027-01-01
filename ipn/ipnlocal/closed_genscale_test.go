// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package ipnlocal

import (
	"testing"
	"time"

	"tailscale.com/control/controlclient"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnauth"
)

// A netmap is taken on in two parts, with b.mu released between them. One that was
// begun before the backend was closed, or before its control client was replaced or
// shut down, is not taken on, and nor is one that comes after that.
func TestNetmapOfAnOldControlClientIsNotTakenOn(t *testing.T) {
	ends := map[string]func(t *testing.T, lb *LocalBackend){
		"closed": func(_ *testing.T, lb *LocalBackend) { lb.Shutdown() },
		"closed, ephemeral": func(_ *testing.T, lb *LocalBackend) {
			lb.mu.Lock()
			lb.loginFlags |= controlclient.LoginEphemeral
			lb.mu.Unlock()
			lb.Shutdown()
		},
		"client replaced": func(t *testing.T, lb *LocalBackend) {
			if err := lb.Logout(t.Context(), ipnauth.Self); err != nil {
				t.Errorf("Logout: %v", err)
			}
		},
		"client shut down": func(_ *testing.T, lb *LocalBackend) { lb.DisconnectControl() },
	}
	for end, ended := range ends {
		for name, first := range map[string]bool{"first netmap": true, "later netmap": false} {
			for when, begun := range map[string]bool{"begun before": true, "come after": false} {
				t.Run(end+"/"+name+"/"+when, func(t *testing.T) {
					lb, _, cc := newLocalBackendWithMockEngineAndControl(t, false)
					mustDo(t)(lb.Start(ipn.Options{}))
					mustDo2(t)(lb.EditPrefs(&ipn.MaskedPrefs{Prefs: ipn.Prefs{WantRunning: true}, WantRunningSet: true}))
					client := cc()
					client.populateKeys()
					if first {
						client.send(sendOpt{loginFinished: true}) // and no netmap yet
					} else {
						client.authenticated(buildNetmapWithPeers(makePeer(1)))
					}
					if first != (lb.NetMap() == nil) {
						t.Fatalf("the backend has a netmap already: %v", first)
					}

					late := buildNetmapWithPeers(makePeer(1), makePeer(2))
					sent := make(chan struct{})
					send := func() {
						defer close(sent)
						client.authenticated(late)
					}
					if begun {
						// The first part is over once the status has been counted
						// and b.mu can be had. The second waits for tkaSyncLock.
						lb.tkaSyncLock.Lock()
						before := lb.numClientStatusCalls.Load()
						go send()
						for lb.numClientStatusCalls.Load() == before {
							time.Sleep(time.Millisecond)
						}
						lb.mu.Lock()
						//lint:ignore SA2001 only waits for the first part to end
						lb.mu.Unlock()
						ended(t, lb)
						lb.tkaSyncLock.Unlock()
					} else {
						ended(t, lb)
						go send()
					}
					<-sent

					if lb.NetMap() == late {
						t.Error("the netmap of a control client that is not the backend's any more was taken on")
					}
				})
			}
		}
	}
}
