package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bablilayoub/openhole/internal/protocol"
)

func TestResolveRequestTimeout(t *testing.T) {
	tests := []struct {
		name    string
		seconds int
		want    time.Duration
	}{
		{
			name:    "older server without timeout",
			seconds: 0,
			want:    30 * time.Second,
		},
		{
			name:    "negative timeout",
			seconds: -10,
			want:    30 * time.Second,
		},
		{
			name:    "minimum valid timeout",
			seconds: 1,
			want:    time.Second,
		},
		{
			name:    "default timeout",
			seconds: 30,
			want:    30 * time.Second,
		},
		{
			name:    "extended timeout",
			seconds: 120,
			want:    120 * time.Second,
		},
		{
			name:    "long timeout",
			seconds: 300,
			want:    300 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveRequestTimeout(tt.seconds)

			if got != tt.want {
				t.Fatalf(
					"resolveRequestTimeout(%d) = %v, want %v",
					tt.seconds,
					got,
					tt.want,
				)
			}
		})
	}
}

func TestResolveRequestTimeoutOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)

	if int64(maxInt) <= int64((1<<63-1)/time.Second) {
		t.Skip("duration overflow is not possible with this int size")
	}

	got := resolveRequestTimeout(maxInt)

	if got != defaultRequestTimeout {
		t.Fatalf("got %v, want %v", got, defaultRequestTimeout)
	}
}

func TestClassifyProxyError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantMsg    string
		wantCode   string
		wantStatus int
	}{
		{
			name:       "request timeout",
			err:        context.DeadlineExceeded,
			wantMsg:    "request timed out",
			wantCode:   protocol.ErrorCodeRequestTimeout,
			wantStatus: http.StatusGatewayTimeout,
		},
		{
			name:       "wrapped timeout",
			err:        fmt.Errorf("HTTP request failed: %w", context.DeadlineExceeded),
			wantMsg:    "request timed out",
			wantCode:   protocol.ErrorCodeRequestTimeout,
			wantStatus: http.StatusGatewayTimeout,
		},
		{
			name:       "backend unavailable",
			err:        errors.New("connection refused"),
			wantMsg:    "local backend unavailable",
			wantCode:   "",
			wantStatus: http.StatusBadGateway,
		},
		{
			name:       "request cancelled",
			err:        context.Canceled,
			wantMsg:    "local backend unavailable",
			wantCode:   "",
			wantStatus: http.StatusBadGateway,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, code, status := classifyProxyError(tt.err)

			if msg != tt.wantMsg {
				t.Errorf("message = %q, want %q", msg, tt.wantMsg)
			}

			if code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}

			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
		})
	}
}
