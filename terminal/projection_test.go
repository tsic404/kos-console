package terminal_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tsic404/kos-console/terminal"
)

// TestSessionView__JSONCarriesNoTokenInputOrOutput checks the author-side session
// view marshals only metadata: no token, raw input or output field exists to leak
// (CONSOLE-C-14).
func TestSessionView__JSONCarriesNoTokenInputOrOutput(t *testing.T) {
	encoded, err := json.Marshal(terminal.SessionView{
		SessionID:          "ts-1",
		TargetType:         terminal.TargetPod,
		TargetID:           "shop-0",
		TargetUID:          "uid-pod-0",
		Namespace:          "home",
		Container:          "web",
		ExecutionIdentity:  "container:home/shop-0/web",
		State:              terminal.StateConnected,
		ExpiresAt:          time.Date(2026, 3, 1, 12, 5, 0, 0, time.UTC),
		IdleTimeoutMinutes: 10,
		Limits:             terminal.Limits{Account: 4, Target: 4},
		Usage:              terminal.Usage{Account: 1, Target: 1},
	})
	if err != nil {
		t.Fatalf("encode session view: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode session view: %v", err)
	}
	for _, forbidden := range []string{"token", "input", "output", "data"} {
		if _, present := decoded[forbidden]; present {
			t.Fatalf("session view carries %q: %v", forbidden, decoded)
		}
	}
	if decoded["sessionId"] != "ts-1" || decoded["state"] != terminal.StateConnected {
		t.Fatalf("session view = %v, want the reported metadata", decoded)
	}
}

// TestAuditEvent__JSONCarriesMetadataOnly checks one audit record marshals the
// metadata the audit read returns and no raw stream, token or payload
// (CONSOLE-C-14).
func TestAuditEvent__JSONCarriesMetadataOnly(t *testing.T) {
	sequence := uint64(3)
	encoded, err := json.Marshal(terminal.AuditEvent{
		EventID:           7,
		Actor:             "lin",
		Extension:         "kos-console",
		SessionID:         "ts-1",
		TargetType:        terminal.TargetPod,
		TargetID:          "shop-0",
		TargetUID:         "uid-pod-0",
		Namespace:         "home",
		Container:         "web",
		ExecutionIdentity: "container:home/shop-0/web",
		Event:             "input",
		Result:            "accepted",
		Sequence:          &sequence,
		Receipt:           "accepted",
		OccurredAt:        time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("encode audit event: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode audit event: %v", err)
	}
	for _, forbidden := range []string{"token", "input", "output", "data", "content"} {
		if _, present := decoded[forbidden]; present {
			t.Fatalf("audit event carries %q: %v", forbidden, decoded)
		}
	}
	if decoded["event"] != "input" || decoded["sequence"].(float64) != 3 {
		t.Fatalf("audit event = %v, want the input metadata", decoded)
	}
}
