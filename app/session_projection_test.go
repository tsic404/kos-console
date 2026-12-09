package app_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tsic404/kos-console/app"
)

// TestSessionView__JSONCarriesNoTokenInputOrOutput checks the session view the
// page serves holds metadata only: no token, no raw input and no output ever
// becomes a browser-readable field (CONSOLE-C-14).
func TestSessionView__JSONCarriesNoTokenInputOrOutput(t *testing.T) {
	sequence := uint64(2)
	view := app.SessionView{
		SessionID:          "ts-1",
		TargetType:         "pod",
		TargetID:           "shop-0",
		TargetUID:          "uid-pod-0",
		Namespace:          "home",
		Container:          "web",
		ExecutionIdentity:  "container:home/shop-0/web",
		State:              "failed",
		Reason:             "terminal_target_ended",
		ExpiresAt:          time.Date(2026, 3, 1, 12, 5, 0, 0, time.UTC),
		IdleTimeoutMinutes: 10,
		Limits:             app.Limits{Account: 4, Target: 4},
		Usage:              app.Usage{Account: 1, Target: 1},
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("encode session view: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode session view: %v", err)
	}
	requireKeys(t, decoded,
		"sessionId", "targetType", "targetId", "targetUid", "namespace", "container",
		"executionIdentity", "state", "reason", "expiresAt", "idleTimeoutMinutes", "limits", "usage")
	if decoded["sessionId"] != "ts-1" || decoded["container"] != "web" {
		t.Fatalf("session view = %v, want the reported identity", decoded)
	}

	// The audit entry carries its sequence and receipt; neither field is raw
	// input or output.
	audit := app.AuditEvent{
		EventID:           7,
		Actor:             "lin",
		Extension:         app.Identifier,
		SessionID:         "ts-1",
		TargetType:        "pod",
		TargetID:          "shop-0",
		TargetUID:         "uid-pod-0",
		Namespace:         "home",
		Container:         "web",
		ExecutionIdentity: "container:home/shop-0/web",
		Event:             "input",
		Result:            "accepted",
		Receipt:           "accepted",
		Sequence:          &sequence,
		OccurredAt:        time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC),
	}
	encodedAudit, err := json.Marshal(audit)
	if err != nil {
		t.Fatalf("encode audit event: %v", err)
	}
	var decodedAudit map[string]any
	if err := json.Unmarshal(encodedAudit, &decodedAudit); err != nil {
		t.Fatalf("decode audit event: %v", err)
	}
	requireKeys(t, decodedAudit,
		"eventId", "actor", "extension", "sessionId", "targetType", "targetId", "targetUid",
		"namespace", "container", "executionIdentity", "event", "result", "receipt", "sequence", "occurredAt")
	if sequence, ok := decodedAudit["sequence"].(float64); !ok || sequence != 2 {
		t.Fatalf("audit sequence = %v, want the batch number", decodedAudit["sequence"])
	}
}
