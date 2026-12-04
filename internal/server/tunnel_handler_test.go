package server

import (
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bablilayoub/openhole/internal/protocol"
	"github.com/bablilayoub/openhole/internal/shared"
	"github.com/gorilla/websocket"
)

func TestForwardRequestTimeoutReleasesSemaphore(t *testing.T) {
	cfg := Config{
		RequestTimeoutSeconds: 1,
	}

	s := New(cfg, slog.New(
		slog.NewTextHandler(io.Discard, nil),
	))

	upgrader := websocket.Upgrader{}
	received := make(chan protocol.RequestMessage, 1)
	release := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()

			_ = conn.SetReadDeadline(
				time.Now().Add(5 * time.Second),
			)

			_, raw, err := protocol.ReadMessage(conn)
			if err != nil {
				return
			}

			req, err := protocol.ParseRequest(raw)
			if err != nil {
				return
			}

			received <- req

			// Deliberately withhold the response.
			<-release
		},
	))
	defer srv.Close()
	defer close(release)

	conn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(srv.URL, "http"),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	tunnel := &Tunnel{
		ID:        "timeout-test",
		Subdomain: "blue-fox",
		Conn:      conn,
		Pending:   make(map[string]chan tunnelResponse),
		sem:       make(chan struct{}, 1),
	}

	req := protocol.RequestMessage{
		Type:      protocol.TypeRequest,
		RequestID: "req-timeout",
		Method:    http.MethodGet,
		Path:      "/delay",
	}

	_, err = s.forwardRequest(tunnel, req)

	if !errors.Is(err, shared.ErrRequestTimeout) {
		t.Fatalf("expected request timeout, got %v", err)
	}

	select {
	case <-received:
	default:
		t.Fatal("request was not forwarded")
	}

	tunnel.mu.Lock()
	pending := len(tunnel.Pending)
	tunnel.mu.Unlock()

	if pending != 0 {
		t.Fatalf("expected no pending requests, got %d", pending)
	}

	if len(tunnel.sem) != 0 {
		t.Fatalf("expected semaphore to be released, got %d", len(tunnel.sem))
	}
}

func TestLateResponseDoesNotReleaseActiveSemaphore(t *testing.T) {
	s := New(
		Config{RequestTimeoutSeconds: 1},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	upgrader := websocket.Upgrader{}
	peerCh := make(chan *websocket.Conn, 1)

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			peerCh <- conn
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

	var peer *websocket.Conn

	select {
	case peer = <-peerCh:
	case <-time.After(5 * time.Second):
		t.Fatal("WebSocket peer not connected")
	}
	defer peer.Close()

	tunnel := &Tunnel{
		ID:        "late-response-test",
		Subdomain: "blue-fox",
		Conn:      conn,
		Pending:   make(map[string]chan tunnelResponse),
		sem:       make(chan struct{}, 1),
	}

	// Request A has already timed out and been removed.
	// Request B is currently occupying the only slot.
	tunnel.sem <- struct{}{}

	activeResponse := make(chan tunnelResponse, 1)
	tunnel.Pending["req-active"] = activeResponse

	if err := s.registry.Register(tunnel); err != nil {
		t.Fatal(err)
	}

	loopDone := make(chan struct{})

	go func() {
		s.tunnelReadLoop(tunnel)
		close(loopDone)
	}()

	defer func() {
		conn.Close()

		select {
		case <-loopDone:
		case <-time.After(5 * time.Second):
			t.Error("tunnel read loop did not stop")
		}
	}()

	// Send a late response for the expired request.
	err = protocol.WriteMessage(peer, protocol.ResponseMessage{
		Type:       protocol.TypeResponse,
		RequestID:  "req-expired",
		StatusCode: http.StatusOK,
		BodyBase64: base64.StdEncoding.EncodeToString(
			[]byte("late response"),
		),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Send a second message for the active request.
	err = protocol.WriteMessage(peer, protocol.ResponseMessage{
		Type:       protocol.TypeResponse,
		RequestID:  "req-active",
		StatusCode: http.StatusOK,
		BodyBase64: base64.StdEncoding.EncodeToString(
			[]byte("active response"),
		),
	})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case resp := <-activeResponse:
		if resp.Err != nil {
			t.Fatal(resp.Err)
		}

		if resp.Msg.RequestID != "req-active" {
			t.Fatalf("unexpected response: %s", resp.Msg.RequestID)
		}

	case <-time.After(5 * time.Second):
		t.Fatal("active request did not receive its response")
	}

	peer.Close()

	select {
	case <-loopDone:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel read loop did not finish")
	}

	tunnel.mu.Lock()
	pending := len(tunnel.Pending)
	tunnel.mu.Unlock()

	if pending != 0 {
		t.Fatalf("expected no pending requests, got %d", pending)
	}

	if len(tunnel.sem) != 0 {
		t.Fatalf("expected no occupied slots, got %d", len(tunnel.sem))
	}
}
