package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bablilayoub/openhole/internal/protocol"
	"github.com/gorilla/websocket"
)

func TestRequestPathUsesEscapedPath(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "encoded dot segments",
			url:  "/%2e%2e/secret.txt",
			want: "/%2e%2e/secret.txt",
		},
		{
			name: "encoded slash in segment",
			url:  "/a%2fb",
			want: "/a%2fb",
		},
		{
			name: "normal path",
			url:  "/api/users",
			want: "/api/users",
		},
		{
			name: "root",
			url:  "/",
			want: "/",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tc.url, nil)
			if got := requestPath(r); got != tc.want {
				t.Fatalf("requestPath() = %q, want %q (URL.Path=%q)", got, tc.want, r.URL.Path)
			}
		})
	}
}

func TestRequestPathDoesNotDecodeTraversal(t *testing.T) {
	r := httptest.NewRequest("GET", "/%2e%2e/%2e%2e/etc/passwd", nil)

	got := requestPath(r)
	want := "/%2e%2e/%2e%2e/etc/passwd"
	if got != want {
		t.Fatalf("requestPath() = %q, want %q", got, want)
	}
	if got == r.URL.Path {
		t.Fatalf("requestPath() must not equal decoded URL.Path %q", r.URL.Path)
	}
}

func TestPublicProxyClientErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		code       string
		wantStatus int
	}{
		{
			name:       "structured timeout",
			code:       protocol.ErrorCodeRequestTimeout,
			wantStatus: http.StatusGatewayTimeout,
		},
		{
			name:       "legacy error",
			code:       "",
			wantStatus: http.StatusBadGateway,
		},
		{
			name:       "unknown error code",
			code:       "unknown_error",
			wantStatus: http.StatusBadGateway,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{
				PublicTunnelDomain:              "ophl.test",
				TunnelEndpointHost:              "tunnel.ophl.test",
				MaxBodyBytes:                    1 << 20,
				RequestTimeoutSeconds:           10,
				MaxPublicRequestsPerIPPerMinute: 1000,
			}

			s := New(cfg, slog.New(
				slog.NewTextHandler(io.Discard, nil),
			))

			upgrader := websocket.Upgrader{}
			clientDone := make(chan error, 1)

			srv := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					conn, err := upgrader.Upgrade(w, r, nil)
					if err != nil {
						clientDone <- err
						return
					}
					defer conn.Close()

					_ = conn.SetReadDeadline(
						time.Now().Add(5 * time.Second),
					)

					_, raw, err := protocol.ReadMessage(conn)
					if err != nil {
						clientDone <- err
						return
					}

					req, err := protocol.ParseRequest(raw)
					if err != nil {
						clientDone <- err
						return
					}

					clientDone <- protocol.WriteMessage(
						conn,
						protocol.ErrorMessage{
							Type:      protocol.TypeError,
							RequestID: req.RequestID,
							Message:   "simulated backend error",
							Code:      tt.code,
						},
					)
				},
			))
			defer srv.Close()

			conn, _, err := websocket.DefaultDialer.Dial(
				"ws"+strings.TrimPrefix(srv.URL, "http"),
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()

			tunnel := &Tunnel{
				ID:        "test-tunnel",
				Subdomain: "blue-fox",
				Conn:      conn,
				ClientIP:  "203.0.113.5",
				Pending:   make(map[string]chan tunnelResponse),
				sem:       make(chan struct{}, 4),
			}

			if err := s.registry.Register(tunnel); err != nil {
				t.Fatal(err)
			}

			go s.tunnelReadLoop(tunnel)

			req := httptest.NewRequest(
				http.MethodGet,
				"http://blue-fox.ophl.test/delay",
				nil,
			)

			rec := httptest.NewRecorder()

			s.Handler().ServeHTTP(rec, req)

			select {
			case err := <-clientDone:
				if err != nil {
					t.Fatalf("fake client: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("fake client did not finish")
			}

			if rec.Code != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d; body = %q",
					rec.Code,
					tt.wantStatus,
					rec.Body.String(),
				)
			}
		})
	}
}
