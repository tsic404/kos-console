package terminal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/tsic404/kos-console/terminal"
)

// TestClient__ExposesOnlyTheTerminalSessionSurface checks the exported calls are
// the session operations and nothing that could proxy another native object
// (CONSOLE-C-16, KOSD-F-20).
func TestClient__ExposesOnlyTheTerminalSessionSurface(t *testing.T) {
	allowed := map[string]bool{
		"Attach": true, "Audit": true, "Create": true, "End": true,
		"Input": true, "Nodes": true, "Open": true, "Renew": true, "Status": true,
	}
	kind := reflect.TypeOf(&terminal.Client{})
	for index := range kind.NumMethod() {
		name := kind.Method(index).Name
		if !allowed[name] {
			t.Fatalf("client exposes %q, which is outside the terminal session surface", name)
		}
	}
	for _, forbidden := range []string{"Proxy", "Forward", "Exec", "Apply", "DeleteObject", "Patch"} {
		if _, present := kind.MethodByName(forbidden); present {
			t.Fatalf("client exposes %q, a generic native write", forbidden)
		}
	}
}

// recordingPlane answers one create and records the request body.
func recordingPlane(t *testing.T, body *map[string]any) *terminal.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(body); err != nil {
			t.Errorf("decode create body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"sessionId":"ts-1","state":"connecting"}`))
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	return client
}

// TestCreate__SendsTheComponentAndFlatTargetFields checks the creation carries
// the component and the flat target fields the control plane accepts, with a
// node's namespace and container empty (CONSOLE-C-7, KOSD-C-90, KOSD-C-95).
func TestCreate__SendsTheComponentAndFlatTargetFields(t *testing.T) {
	var body map[string]any
	client := recordingPlane(t, &body)

	if _, err := client.Create(context.Background(), nodeTarget()); err != nil {
		t.Fatalf("create: %v", err)
	}
	want := map[string]any{
		"extension":  extension,
		"targetType": "node",
		"targetId":   "node-a",
		"targetUid":  "uid-node-a",
		"namespace":  "",
		"container":  "",
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("create body = %v, want %v", body, want)
	}
}

// TestCreate__SendsTheChosenContainer checks a Pod creation names the namespace
// and the chosen container, not the Pod's first container (CONSOLE-C-8).
func TestCreate__SendsTheChosenContainer(t *testing.T) {
	var body map[string]any
	client := recordingPlane(t, &body)

	target := terminal.Target{Type: terminal.TargetPod, ID: "shop-0", UID: "uid-shop-0", Namespace: "home", Container: "worker"}
	if _, err := client.Create(context.Background(), target); err != nil {
		t.Fatalf("create: %v", err)
	}
	if body["targetType"] != "pod" || body["namespace"] != "home" || body["container"] != "worker" {
		t.Fatalf("create body = %v, want the chosen Pod container", body)
	}
}

// TestAudit__ContinuesFromTheCursorItIsGiven checks the audit read passes the
// cursor it is given, so a later page continues instead of restarting
// (KOSD-C-96).
func TestAudit__ContinuesFromTheCursorItIsGiven(t *testing.T) {
	var cursor string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor = r.URL.Query().Get("cursor")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}

	if _, err := client.Audit(context.Background(), "ts-1", "12"); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if cursor != "12" {
		t.Fatalf("cursor = %q, want the given cursor", cursor)
	}
}
