package main

import "testing"

func TestWouldSelfLoop(t *testing.T) {
	tests := []struct {
		name   string
		listen string
		remote string
		want   bool
	}{
		{name: "localhost same port", listen: "0.0.0.0:13333", remote: "localhost:13333", want: true},
		{name: "127 loopback same port", listen: "0.0.0.0:13333", remote: "127.0.0.1:13333", want: true},
		{name: "127 subnet same port", listen: "0.0.0.0:13333", remote: "127.1.1.110:13333", want: true},
		{name: "ipv6 loopback same port", listen: "0.0.0.0:13333", remote: "[::1]:13333", want: true},
		{name: "different port", listen: "0.0.0.0:13333", remote: "127.0.0.1:31333", want: false},
		{name: "different host", listen: "0.0.0.0:13333", remote: "gnet.sush1.xyz:13333", want: false},
		{name: "bad remote", listen: "0.0.0.0:13333", remote: "invalid", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := wouldSelfLoop(tc.listen, tc.remote); got != tc.want {
				t.Fatalf("wouldSelfLoop(%q, %q) = %v, want %v", tc.listen, tc.remote, got, tc.want)
			}
		})
	}
}
