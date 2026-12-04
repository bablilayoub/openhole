package protocol

import (
	"encoding/json"
	"testing"
)

func TestRegisteredBasicAuthAckRoundTrip(t *testing.T) {
	data, err := json.Marshal(RegisteredMessage{Type: TypeRegistered, Subdomain: "demo", BasicAuth: true})
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["basic_auth"] != true {
		t.Fatalf("wire field basic_auth missing: %s", data)
	}

	// An older server never sets the field; the client must see false.
	old, err := ParseRegistered(json.RawMessage(`{"type":"registered","tunnel_id":"t","subdomain":"demo","public_url":"https://demo.ophl.link"}`))
	if err != nil {
		t.Fatal(err)
	}
	if old.BasicAuth {
		t.Fatal("absent basic_auth must parse as false")
	}
}
func TestRegisteredRequestTimeoutRoundTrip(t *testing.T) {
	data, err := json.Marshal(RegisteredMessage{
		Type:                  TypeRegistered,
		TunnelID:              "t",
		Subdomain:             "demo",
		PublicURL:             "https://demo.ophl.link",
		RequestTimeoutSeconds: 120,
	})
	if err != nil {
		t.Fatal(err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}

	if raw["request_timeout_seconds"] != float64(120) {
		t.Fatalf("unexpected wire value: %s", data)
	}

	reg, err := ParseRegistered(data)
	if err != nil {
		t.Fatal(err)
	}

	if reg.RequestTimeoutSeconds != 120 {
		t.Fatalf(
			"RequestTimeoutSeconds = %d, want 120",
			reg.RequestTimeoutSeconds,
		)
	}
}

func TestRegisteredRequestTimeoutBackwardCompatibility(t *testing.T) {
	data := json.RawMessage(`{
		"type": "registered",
		"tunnel_id": "t",
		"subdomain": "demo",
		"public_url": "https://demo.ophl.link"
	}`)

	reg, err := ParseRegistered(data)
	if err != nil {
		t.Fatal(err)
	}

	if reg.RequestTimeoutSeconds != 0 {
		t.Fatalf(
			"absent timeout = %d, want 0",
			reg.RequestTimeoutSeconds,
		)
	}
}

func TestErrorCodeRoundTrip(t *testing.T) {
	data, err := json.Marshal(ErrorMessage{
		Type:      TypeError,
		RequestID: "req-1",
		Message:   "request timed out",
		Code:      ErrorCodeRequestTimeout,
	})
	if err != nil {
		t.Fatal(err)
	}

	msg, err := ParseError(data)
	if err != nil {
		t.Fatal(err)
	}

	if msg.Code != ErrorCodeRequestTimeout {
		t.Fatalf("Code = %q, want %q",
			msg.Code, ErrorCodeRequestTimeout)
	}

	old, err := ParseError(json.RawMessage(`{
		"type": "error",
		"request_id": "req-1",
		"message": "local backend unavailable"
	}`))
	if err != nil {
		t.Fatal(err)
	}

	if old.Code != "" {
		t.Fatalf("absent error code = %q, want empty", old.Code)
	}
}
