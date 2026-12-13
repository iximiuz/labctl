package portforward

import "testing"

func TestParseLocal(t *testing.T) {
	tests := []struct {
		in         string
		localHost  string
		localPort  string
		remoteHost string
		remotePort string
	}{
		{"8080:80", "127.0.0.1", "8080", "", "80"},
		{"web:80", "127.0.0.1", "", "web", "80"},
		{"10.0.0.5:80", "127.0.0.1", "", "10.0.0.5", "80"},
		{"172.17.0.2:8080", "127.0.0.1", "", "172.17.0.2", "8080"},
		{"8080:10.0.0.5:80", "127.0.0.1", "8080", "10.0.0.5", "80"},
		{"8080:web:80", "127.0.0.1", "8080", "web", "80"},
		{"0.0.0.0:8080:80", "0.0.0.0", "8080", "", "80"},
		{"0.0.0.0:8080:10.0.0.5:80", "0.0.0.0", "8080", "10.0.0.5", "80"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseLocal(tt.in)
			if err != nil {
				t.Fatalf("ParseLocal(%q) error: %v", tt.in, err)
			}
			if got.Kind != "local" || got.LocalHost != tt.localHost || got.RemoteHost != tt.remoteHost || got.RemotePort != tt.remotePort {
				t.Fatalf("ParseLocal(%q) = %+v, want local %s:%s -> %s:%s", tt.in, got, tt.localHost, tt.localPort, tt.remoteHost, tt.remotePort)
			}
			if tt.localPort != "" && got.LocalPort != tt.localPort {
				t.Fatalf("ParseLocal(%q) local port = %q, want %q", tt.in, got.LocalPort, tt.localPort)
			}
			if tt.localPort == "" && got.LocalPort == "" {
				t.Fatalf("ParseLocal(%q) should pick a random local port", tt.in)
			}
		})
	}
}
