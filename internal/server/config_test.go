package server

import (
	"os"
	"testing"
	"time"
)

func TestPublicURL(t *testing.T) {
	cfg := Config{
		PublicURLScheme:    "https",
		PublicTunnelDomain: "ophl.link",
	}
	if got := cfg.PublicURL("blue-fox"); got != "https://blue-fox.ophl.link" {
		t.Fatalf("got %q", got)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	os.Unsetenv("PUBLIC_TUNNEL_DOMAIN")
	os.Unsetenv("TRUST_PROXY_HEADERS")
	os.Unsetenv("BLOCKED_IPS")

	cfg := LoadConfig()
	if cfg.PublicTunnelDomain != "ophl.link" {
		t.Fatalf("domain: %q", cfg.PublicTunnelDomain)
	}
	if cfg.TrustProxyHeaders {
		t.Fatal("TRUST_PROXY_HEADERS should default to false")
	}
	if cfg.MaxBodyBytes != 10*1024*1024 {
		t.Fatalf("max body: %d", cfg.MaxBodyBytes)
	}
}

func TestParseBlockedIPs(t *testing.T) {
	m := parseBlockedIPs(" 1.2.3.4 , 5.6.7.8, ")
	if len(m) != 2 {
		t.Fatalf("expected 2 IPs, got %d", len(m))
	}
	if _, ok := m["1.2.3.4"]; !ok {
		t.Fatal("missing 1.2.3.4")
	}
}

func TestLoadConfigRequestTimeout(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int
	}{
		{"default", "", 30},
		{"valid minimum", "1", 1},
		{"default explicit", "30", 30},
		{"extended timeout", "120", 120},
		{"long timeout", "300", 300},
		{"zero", "0", 30},
		{"negative", "-10", 30},
		{"invalid string", "abc", 30},
		{"duration overflow", "9223372037", 30},
		{"integer overflow", "999999999999999999999", 30},
		{"write deadline overflow", "9223372036", 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("REQUEST_TIMEOUT_SECONDS", tt.value)

			cfg := LoadConfig()

			if cfg.RequestTimeoutSeconds != tt.want {
				t.Fatalf(
					"RequestTimeoutSeconds = %d, want %d",
					cfg.RequestTimeoutSeconds,
					tt.want,
				)
			}
		})
	}
}

func TestHTTPWriteTimeout(t *testing.T) {
	cfg := Config{
		RequestTimeoutSeconds: 120,
	}

	want := 190 * time.Second

	if got := cfg.HTTPWriteTimeout(); got != want {
		t.Fatalf("HTTPWriteTimeout() = %v, want %v", got, want)
	}
}
