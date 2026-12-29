package generichttp_test

import (
	"testing"

	"github.com/imgproxy/imgproxy/v4/fetcher/transport/generichttp"
	"github.com/stretchr/testify/require"
)

func TestVerifySourceNetwork(t *testing.T) {
	testCases := []struct {
		name           string
		addr           string
		allowLoopback  bool
		allowLinkLocal bool
		allowPrivate   bool
		expectErr      bool
	}{
		{
			name:           "Invalid IP address",
			addr:           "not-an-ip",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "Loopback local not allowed",
			addr:           "127.0.0.1",
			allowLoopback:  false,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "Loopback local allowed",
			addr:           "127.0.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      false,
		},
		{
			name:           "Unspecified (0.0.0.0) not allowed",
			addr:           "0.0.0.0",
			allowLoopback:  false,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "Link local unicast not allowed",
			addr:           "169.254.0.1",
			allowLoopback:  true,
			allowLinkLocal: false,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "Link local unicast allowed",
			addr:           "169.254.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      false,
		},
		{
			name:           "Private address not allowed",
			addr:           "192.168.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "Private address allowed",
			addr:           "192.168.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      false,
		},
		{
			name:           "Global unicast should be allowed",
			addr:           "8.8.8.8",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
		{
			name:           "Port in address with global IP",
			addr:           "8.8.8.8:8080",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
		// RFC 6598 CGNAT shared address space
		{
			name:           "CGNAT 100.64.0.1 not allowed",
			addr:           "100.64.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "CGNAT 100.64.0.1 allowed",
			addr:           "100.64.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      false,
		},
		// IPv6 embedding schemes with private IPv4 addresses
		{
			name:           "IPv4-compatible 10.0.0.1 not allowed",
			addr:           "::10.0.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "6to4 embedding 192.168.1.1 not allowed",
			addr:           "2002:c0a8:0101::",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 well-known 172.16.0.1 not allowed",
			addr:           "64:ff9b::172.16.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 well-known CGNAT 100.64.0.1 not allowed",
			addr:           "64:ff9b::100.64.0.1",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		// RFC 8215 NAT64 local-use prefix (64:ff9b:1::/48)
		{
			name:           "NAT64 local-use /96 10.77.0.10 not allowed",
			addr:           "[64:ff9b:1::a4d:a]:80",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /96 CGNAT 100.64.0.10 not allowed",
			addr:           "64:ff9b:1::6440:a",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /48 10.77.0.10 not allowed",
			addr:           "64:ff9b:1:a4d:0:a00::",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /96 link-local 169.254.169.254 not allowed",
			addr:           "64:ff9b:1::a9fe:a9fe",
			allowLoopback:  true,
			allowLinkLocal: false,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /96 loopback 127.0.0.1 not allowed",
			addr:           "64:ff9b:1::7f00:1",
			allowLoopback:  false,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /96 TEST-NET-3 203.0.113.10 not allowed",
			addr:           "64:ff9b:1::cb00:710a",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "NAT64 local-use /96 public 8.8.8.8 allowed",
			addr:           "64:ff9b:1::808:808",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
		// RFC 2765 IPv4-translated prefix (::ffff:0:0:0/96), default flags
		{
			name:           "IPv4-translated loopback 127.0.0.1 not allowed",
			addr:           "[::ffff:0:7f00:1]:80",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "IPv4-translated link-local 169.254.169.254 not allowed",
			addr:           "[::ffff:0:a9fe:a9fe]:80",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   true,
			expectErr:      true,
		},
		{
			name:           "IPv4-translated 10.0.0.1 not allowed",
			addr:           "[::ffff:0:a00:1]:80",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		// IANA special-use ranges
		{
			name:           "Benchmarking 198.18.0.2 not allowed",
			addr:           "198.18.0.2:80",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      true,
		},
		{
			name:           "Benchmarking 198.18.0.2 allowed",
			addr:           "198.18.0.2:80",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   true,
			expectErr:      false,
		},
		{
			name:           "IPv6 loopback allowed when only private is denied",
			addr:           "[::1]:80",
			allowLoopback:  true,
			allowLinkLocal: true,
			allowPrivate:   false,
			expectErr:      false,
		},
		// IPv6 embedding schemes with public IPv4 addresses should be allowed
		{
			name:           "IPv4-translated 8.8.8.8 allowed",
			addr:           "::ffff:0:808:808",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
		{
			name:           "IPv4-compatible 8.8.8.8 allowed",
			addr:           "::8.8.8.8",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
		{
			name:           "NAT64 well-known 8.8.8.8 allowed",
			addr:           "64:ff9b::8.8.8.8",
			allowLoopback:  false,
			allowLinkLocal: false,
			allowPrivate:   false,
			expectErr:      false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := generichttp.NewDefaultConfig()

			// Override config for the test
			config.AllowLoopbackSourceAddresses = tc.allowLoopback
			config.AllowLinkLocalSourceAddresses = tc.allowLinkLocal
			config.AllowPrivateSourceAddresses = tc.allowPrivate

			err := generichttp.VerifySourceNetwork(tc.addr, &config)

			if tc.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
