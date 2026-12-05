package client

import (
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/bablilayoub/openhole/internal/protocol"
)

func TestForwardToLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/test" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Forwarded-For") != "" {
			t.Fatal("forwarded header should be stripped before local request")
		}
		w.Header().Set("X-Powered-By", "test")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	host, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	req := protocol.RequestMessage{
		Type:      protocol.TypeRequest,
		RequestID: "req-1",
		Method:    "POST",
		Path:      "/api/test",
		Headers: map[string][]string{
			"X-Forwarded-For": {"1.2.3.4"},
			"Content-Type":    {"application/json"},
		},
		BodyBase64: base64.StdEncoding.EncodeToString([]byte(`{}`)),
	}

	resp, _, err := ForwardToLocal(req, host, port)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status: %d", resp.StatusCode)
	}
	body, _ := base64.StdEncoding.DecodeString(resp.BodyBase64)
	if string(body) != `{"ok":true}` {
		t.Fatalf("body: %s", body)
	}
}

func TestForwardToLocalRejectsEncodedTraversal(t *testing.T) {
	req := protocol.RequestMessage{
		Type:      protocol.TypeRequest,
		RequestID: "req-encoded",
		Method:    "GET",
		Path:      "/%2e%2e/secret.txt",
	}
	_, _, err := ForwardToLocal(req, "127.0.0.1", 8080)
	if err == nil {
		t.Fatal("expected error for encoded traversal path")
	}
}

func TestForwardToLocalPreservesEncodedSlash(t *testing.T) {
	var gotRequestURI string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRequestURI = r.RequestURI
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	host, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	req := protocol.RequestMessage{
		Type:      protocol.TypeRequest,
		RequestID: "req-slash",
		Method:    "GET",
		Path:      "/a%2fb",
	}

	if _, _, err := ForwardToLocal(req, host, port); err != nil {
		t.Fatal(err)
	}
	if gotRequestURI != "/a%2fb" {
		t.Fatalf("RequestURI = %q, want %q", gotRequestURI, "/a%2fb")
	}
}

func TestForwardToLocalRejectsAbsolutePath(t *testing.T) {
	req := protocol.RequestMessage{
		Type:      protocol.TypeRequest,
		RequestID: "req-abs",
		Method:    "GET",
		Path:      "http://169.254.169.254/",
	}
	_, _, err := ForwardToLocal(req, "127.0.0.1", 8080)
	if err == nil {
		t.Fatal("expected error for absolute path")
	}
}

func TestForwardToLocalWithTimeout(t *testing.T) {
	tests := []struct {
		name        string
		delay       time.Duration
		timeout     time.Duration
		wantTimeout bool
	}{
		{
			name:        "request within timeout",
			delay:       20 * time.Millisecond,
			timeout:     2 * time.Second,
			wantTimeout: false,
		},
		{
			name:        "request exceeds timeout",
			delay:       2 * time.Second,
			timeout:     100 * time.Millisecond,
			wantTimeout: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					select {
					case <-time.After(tt.delay):
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte("success"))
					case <-r.Context().Done():
						return
					}
				},
			))
			defer srv.Close()

			host, portStr, err := net.SplitHostPort(
				srv.Listener.Addr().String(),
			)
			if err != nil {
				t.Fatal(err)
			}

			port, err := strconv.Atoi(portStr)
			if err != nil {
				t.Fatal(err)
			}

			req := protocol.RequestMessage{
				Type:      protocol.TypeRequest,
				RequestID: "req-timeout",
				Method:    http.MethodGet,
				Path:      "/delay",
			}

			resp, _, err := forwardToLocalWithTimeout(
				req,
				host,
				port,
				tt.timeout,
			)

			if tt.wantTimeout {
				var netErr net.Error

				if !errors.As(err, &netErr) || !netErr.Timeout() {
					t.Fatalf("expected timeout error, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if resp.StatusCode != http.StatusOK {
				t.Fatalf(
					"status = %d, want %d",
					resp.StatusCode,
					http.StatusOK,
				)
			}
		})
	}
}
