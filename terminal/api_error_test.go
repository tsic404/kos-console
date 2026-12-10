package terminal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsic404/kosd/pkg/controlplane"

	"github.com/tsic404/kos-console/terminal"
)

// errorClient serves one scripted answer for every request and returns a client
// over it with the request path the client asked for.
func errorClient(t *testing.T, status int, body string) (*terminal.Client, *string) {
	t.Helper()
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.EscapedPath()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	return client, &asked
}

// TestAPIError__KeepsTheEnvelopeCodeTheControlPlaneSent checks the failure the
// caller sees is the envelope the control plane sent, field for field, including
// fields this type does not model (KOSD-C-12, KOSD-C-93).
func TestAPIError__KeepsTheEnvelopeCodeTheControlPlaneSent(t *testing.T) {
	envelope, err := json.Marshal(controlplane.Error{
		Code:               "terminal_target_ended",
		Message:            "容器已退出",
		Stage:              controlplane.StageConnect,
		Retryable:          false,
		RequiresUserAction: true,
		SideEffects:        controlplane.SideEffectsNone,
	})
	if err != nil {
		t.Fatalf("encode envelope: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(envelope, &fields); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	fields["fieldOnlyTheControlPlaneKnows"] = "kept"
	body, err := json.Marshal(map[string]any{"error": fields})
	if err != nil {
		t.Fatalf("encode body: %v", err)
	}
	client, _ := errorClient(t, http.StatusConflict, string(body))

	_, err = client.Status(context.Background(), "ts-1")
	failure, ok := err.(*terminal.APIError)
	if !ok {
		t.Fatalf("error = %v, want an APIError", err)
	}
	if failure.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", failure.StatusCode)
	}
	if failure.Code != "terminal_target_ended" || failure.Message != "容器已退出" {
		t.Fatalf("failure = %+v, want the control plane's code and message", failure)
	}
	if failure.Stage != string(controlplane.StageConnect) || !failure.RequiresUserAction {
		t.Fatalf("failure = %+v, want the stage and the user-action marker", failure)
	}
	if failure.SideEffects != string(controlplane.SideEffectsNone) {
		t.Fatalf("side effects = %q, want none", failure.SideEffects)
	}
	if _, present := failure.Fields["fieldOnlyTheControlPlaneKnows"]; !present {
		t.Fatalf("fields = %v, want the unmodeled field kept", failure.Fields)
	}
	if len(failure.Raw) == 0 {
		t.Fatal("the raw answer must be kept with the failure")
	}
}

// TestAPIError__NonEnvelopeBodyKeepsTheStatusAndBytes checks a failure that is
// not the envelope is still reported as the status and bytes received, not
// invented (KOSD-C-12).
func TestAPIError__NonEnvelopeBodyKeepsTheStatusAndBytes(t *testing.T) {
	client, _ := errorClient(t, http.StatusBadGateway, "gateway down")

	_, err := client.Create(context.Background(), nodeTarget())
	failure, ok := err.(*terminal.APIError)
	if !ok {
		t.Fatalf("error = %v, want an APIError", err)
	}
	if failure.StatusCode != http.StatusBadGateway || failure.Code != "" {
		t.Fatalf("failure = %+v, want the status with no invented code", failure)
	}
	if string(failure.Raw) != "gateway down" {
		t.Fatalf("raw = %q, want the answer bytes", failure.Raw)
	}
	if failure.Error() != "terminal: control plane answered 502" {
		t.Fatalf("error text = %q, want the status statement", failure.Error())
	}
}

// TestAPIError__FieldWithADriftedTypeIsIgnored checks a field whose type drifted
// leaves that modeled field empty while its bytes stay in Fields.
func TestAPIError__FieldWithADriftedTypeIsIgnored(t *testing.T) {
	client, _ := errorClient(t, http.StatusBadRequest, `{"error":{"code":42,"message":"bad"}}`)

	_, err := client.End(context.Background(), "ts-1")
	failure, ok := err.(*terminal.APIError)
	if !ok {
		t.Fatalf("error = %v, want an APIError", err)
	}
	if failure.Code != "" {
		t.Fatalf("code = %q, want the drifted field left empty", failure.Code)
	}
	if _, present := failure.Fields["code"]; !present {
		t.Fatalf("fields = %v, want the drifted bytes kept", failure.Fields)
	}
	if failure.Error() != "terminal: control plane answered 400" {
		t.Fatalf("error text = %q, want the status statement", failure.Error())
	}
}

// TestClient__RejectsABaseURLWithoutASchemeOrHost checks a base address that
// cannot reach a control plane is refused when the client is built.
func TestClient__RejectsABaseURLWithoutASchemeOrHost(t *testing.T) {
	if _, err := terminal.New("control.example", extension, consoleToken); err == nil {
		t.Fatal("a base URL without a scheme must be refused")
	}
	if _, err := terminal.New("://bad", extension, consoleToken); err == nil {
		t.Fatal("a base URL that does not parse must be refused")
	}
}

// TestClient__EmptyAnswerLeavesTheViewZero checks a 2xx answer with no body is
// not a decode failure.
func TestClient__EmptyAnswerLeavesTheViewZero(t *testing.T) {
	client, _ := errorClient(t, http.StatusOK, "")

	view, err := client.Status(context.Background(), "ts-1")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.SessionID != "" {
		t.Fatalf("view = %+v, want the zero view", view)
	}
}

// TestClient__InvalidAnswerIsADecodeFailure checks a 2xx answer that is not the
// documented body reaches the caller as a decode failure.
func TestClient__InvalidAnswerIsADecodeFailure(t *testing.T) {
	client, _ := errorClient(t, http.StatusOK, "{")

	if _, err := client.Status(context.Background(), "ts-1"); err == nil {
		t.Fatal("an invalid answer must fail to decode")
	}
}

// TestClient__SessionIDIsEscapedInThePath checks the session identifier is
// addressed as one path segment, so it cannot address another route.
func TestClient__SessionIDIsEscapedInThePath(t *testing.T) {
	client, asked := errorClient(t, http.StatusOK, "{}")

	if _, err := client.Status(context.Background(), "a b/c"); err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(*asked, "/api/v1/terminal/sessions/a%20b%2Fc") {
		t.Fatalf("path = %q, want the escaped session identifier", *asked)
	}
}

// TestClient__NilHTTPClientKeepsTheDefault checks the option ignores a nil
// replacement instead of leaving the client unable to call.
func TestClient__NilHTTPClientKeepsTheDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"ts-1"}`))
	}))
	t.Cleanup(server.Close)
	defaulted, err := terminal.New(server.URL, extension, consoleToken, terminal.WithHTTPClient(nil))
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	view, err := defaulted.Status(context.Background(), "ts-1")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.SessionID != "ts-1" {
		t.Fatalf("view = %+v, want the answered session", view)
	}
}
