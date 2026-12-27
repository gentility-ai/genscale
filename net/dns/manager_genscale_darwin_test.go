// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package dns

import (
	"strings"
	"testing"
)

// genscale: the global resolver's dynamic-store key is 6net's own, so setting
// or removing it never touches the key an installed tailscaled writes.
func TestGlobalDNSKeyIsNotTailscales(t *testing.T) {
	const tailscales = "FF457792-79C0-4A25-8392-D875BBEACCA6"
	if strings.Contains(macOSGlobalDNSKey, tailscales) {
		t.Fatalf("macOSGlobalDNSKey = %q is Tailscale's", macOSGlobalDNSKey)
	}
	if !strings.HasPrefix(macOSGlobalDNSKey, "State:/Network/Service/") || !strings.HasSuffix(macOSGlobalDNSKey, "/DNS") {
		t.Fatalf("macOSGlobalDNSKey = %q is not a service's DNS key", macOSGlobalDNSKey)
	}
}
