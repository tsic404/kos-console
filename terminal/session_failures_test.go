package terminal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsic404/kos-console/terminal"
	"github.com/tsic404/kos-console/tests/fixtures"
)

// TestSession__ForbiddenInputEndsTheSession checks a refused input closes the
// session with the control plane's own reason and no later batch reaches it
// (CONSOLE-C-12).
func TestSession__ForbiddenInputEndsTheSession(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetFailure("input", http.StatusForbidden, "terminal_forbidden", "权限已撤销", "authorize")

	_, err := session.Send(context.Background(), []byte("id"))
	apiError, ok := err.(*terminal.APIError)
	if !ok || apiError.Code != "terminal_forbidden" {
		t.Fatalf("send error = %v, want terminal_forbidden", err)
	}
	if session.State() != terminal.StateClosed || session.View().Reason != "terminal_forbidden" {
		t.Fatalf("view = %+v, want the closed state with its reason", session.View())
	}
	if session.CanInput() {
		t.Fatal("a closed session must not accept input")
	}

	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("second send error = %v, want %s", err, terminal.CodeEnded)
	}
	if got := surface.InputCalls(); got != 1 {
		t.Fatalf("input calls = %d, want 1, the refused batch must not be retried", got)
	}
}

// TestSession__IdleTimeoutClosesTheSession checks the idle bound ending a session
// shows as closed with the bound's own reason (CONSOLE-C-11).
func TestSession__IdleTimeoutClosesTheSession(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetFailure("input", http.StatusConflict, "terminal_idle_timeout", "空闲超时", "connect")

	_, err := session.Send(context.Background(), []byte("id"))
	if _, ok := err.(*terminal.APIError); !ok {
		t.Fatalf("send error = %v, want an APIError", err)
	}
	if session.State() != terminal.StateClosed || session.View().Reason != "terminal_idle_timeout" {
		t.Fatalf("view = %+v, want the closed idle state", session.View())
	}
}

// TestSession__AuditUnavailableClosesAndRefusesInput checks an audit outage ends
// the session instead of executing the input (CONSOLE-C-13).
func TestSession__AuditUnavailableClosesAndRefusesInput(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetFailure("input", http.StatusServiceUnavailable, "terminal_audit_unavailable", "终端审计不可用", "connect")

	_, err := session.Send(context.Background(), []byte("id"))
	if _, ok := err.(*terminal.APIError); !ok {
		t.Fatalf("send error = %v, want an APIError", err)
	}
	if session.State() != terminal.StateClosed || session.CanInput() {
		t.Fatalf("state = %q, want closed with no further input", session.State())
	}
}

// TestSession__AttachRefusalEndsTheSession checks a single refused attach does
// not retry and leaves the session out of the live set (KOSD-C-91).
func TestSession__AttachRefusalEndsTheSession(t *testing.T) {
	surface := fixtures.NewTerminal(fixtures.Options{Active: true, ConsoleToken: consoleToken, Extension: extension})
	served := surface.Handler()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/attach") {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"terminal_unauthenticated","message":"令牌失效","stage":"authorize"}}`))
			return
		}
		served.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	session, err := client.Open(context.Background(), nodeTarget())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	err = session.Attach(context.Background())
	apiError, ok := err.(*terminal.APIError)
	if !ok || apiError.Code != "terminal_unauthenticated" {
		t.Fatalf("attach error = %v, want terminal_unauthenticated", err)
	}
	if session.State() != terminal.StateClosed || session.CanInput() {
		t.Fatalf("state = %q, want closed after a refused attach", session.State())
	}
	if err := session.Attach(context.Background()); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("second attach error = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__RenewRefusalEndsTheSession checks a refused renewal ends the
// session with the refusal's own code (CONSOLE-C-14).
func TestSession__RenewRefusalEndsTheSession(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetFailure("renew", http.StatusConflict, "terminal_target_ended", "会话已结束", "connect")

	err := session.Renew(context.Background())
	apiError, ok := err.(*terminal.APIError)
	if !ok || apiError.Code != "terminal_target_ended" {
		t.Fatalf("renew error = %v, want terminal_target_ended", err)
	}
	if session.State() != terminal.StateFailed || session.CanInput() {
		t.Fatalf("state = %q, want failed with no further input", session.State())
	}
}

// TestSession__StatusKeepsALiveSession checks a status read keeps a connected
// session usable (CONSOLE-C-11).
func TestSession__StatusKeepsALiveSession(t *testing.T) {
	client, _ := start(t, fixtures.Options{Active: true})
	session := open(t, client)

	view, err := session.Status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.State != terminal.StateConnected || !session.CanInput() {
		t.Fatalf("view = %+v, want the connected session still usable", view)
	}
}

// TestSession__StatusSeesTheEndAndRefusesInput checks a status read that reports
// the session left the live set ends it locally (CONSOLE-C-14).
func TestSession__StatusSeesTheEndAndRefusesInput(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetActive(false)

	view, err := session.Status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.State != terminal.StateClosed {
		t.Fatalf("view = %+v, want the closed session", view)
	}
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("send error = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__StatusFailureIsReported checks a failed status read is reported
// and leaves the last known view in place.
func TestSession__StatusFailureIsReported(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	surface.SetFailure("status", http.StatusServiceUnavailable, "terminal_executor_unavailable", "执行服务不可用", "connect")

	_, err := session.Status(context.Background())
	if _, ok := err.(*terminal.APIError); !ok {
		t.Fatalf("status error = %v, want an APIError", err)
	}
	if session.State() != terminal.StateFailed {
		t.Fatalf("state = %q, want failed after the reported outage", session.State())
	}
}

// TestSession__EndFailureStillEndsLocally checks an end that cannot reach the
// control plane is reported and the session still refuses later input
// (CONSOLE-C-11).
func TestSession__EndFailureStillEndsLocally(t *testing.T) {
	surface := fixtures.NewTerminal(fixtures.Options{Active: true, ConsoleToken: consoleToken, Extension: extension})
	server := httptest.NewServer(surface.Handler())
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	session := open(t, client)
	server.Close()

	if err := session.End(context.Background()); err == nil {
		t.Fatal("an unreachable end must be reported")
	}
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("send error = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__AttachWithATokenConnectsAnUnclaimedSession checks a repeated
// creation, which delivers no second token, connects with the token its original
// creation delivered (KOSD-C-91).
func TestSession__AttachWithATokenConnectsAnUnclaimedSession(t *testing.T) {
	surface := fixtures.NewTerminal(fixtures.Options{Active: true, ConsoleToken: consoleToken, Extension: extension})
	server := httptest.NewServer(surface.Handler())
	t.Cleanup(server.Close)

	first, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build first client: %v", err)
	}
	created, err := first.Create(context.Background(), nodeTarget())
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	second, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build second client: %v", err)
	}
	session, err := second.Open(context.Background(), nodeTarget())
	if err != nil {
		t.Fatalf("open repeated session: %v", err)
	}
	if session.HasToken() {
		t.Fatal("a repeated creation must not deliver a second token")
	}
	if err := session.AttachWith(context.Background(), created.Token); err != nil {
		t.Fatalf("attach with the original token: %v", err)
	}
	if session.State() != terminal.StateConnected || !session.HasToken() {
		t.Fatalf("session = %+v, want connected holding the token", session.View())
	}
}

// TestSession__AttachWithEmptyTokenIsRefused checks the supplied token is
// required, not defaulted from another credential (KOSD-C-91).
func TestSession__AttachWithEmptyTokenIsRefused(t *testing.T) {
	client, _ := start(t, fixtures.Options{Active: true})
	session, err := client.Open(context.Background(), nodeTarget())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := session.AttachWith(context.Background(), ""); !isSessionError(err, terminal.CodeNoToken) {
		t.Fatalf("attach error = %v, want %s", err, terminal.CodeNoToken)
	}
}

// TestSession__AttachWithAfterEndIsRefused checks an ended session cannot be
// revived by supplying a token (CONSOLE-C-14).
func TestSession__AttachWithAfterEndIsRefused(t *testing.T) {
	client, _ := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	if err := session.End(context.Background()); err != nil {
		t.Fatalf("end: %v", err)
	}
	if err := session.AttachWith(context.Background(), "some-token"); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("attach error = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__WithoutASessionRefusesInputAndStatus checks a zero session never
// calls the control plane and answers with the machine's own codes.
func TestSession__WithoutASessionRefusesInputAndStatus(t *testing.T) {
	var session terminal.Session
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeNoSession) {
		t.Fatalf("send error = %v, want %s", err, terminal.CodeNoSession)
	}
	if _, err := session.SendSequence(context.Background(), 1, []byte("id")); !isSessionError(err, terminal.CodeNoSession) {
		t.Fatalf("send sequence error = %v, want %s", err, terminal.CodeNoSession)
	}
	if _, err := session.Status(context.Background()); !isSessionError(err, terminal.CodeNoSession) {
		t.Fatalf("status error = %v, want %s", err, terminal.CodeNoSession)
	}
	if err := session.End(context.Background()); err != nil {
		t.Fatalf("end on a session without an identifier: %v", err)
	}
	if err := session.Attach(context.Background()); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("attach error = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__ReceiptCarriesTheExecutorsOutput checks the batch answer carries
// the executor's output rather than a page-side claim that a command ran
// (CONSOLE-C-7).
func TestSession__ReceiptCarriesTheExecutorsOutput(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	surface.SetOutput("uid=1000")
	session := open(t, client)

	receipt, err := session.Send(context.Background(), []byte("id"))
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if receipt.Output != "uid=1000" || receipt.Result != "accepted" {
		t.Fatalf("receipt = %+v, want the executor's output and receipt", receipt)
	}
}

// TestSession__ConnectRefusalYieldsNoSession checks a refused creation answers no
// session to hold a token for (CONSOLE-C-12).
func TestSession__ConnectRefusalKeepsItsOwnCodeAndYieldsNoSession(t *testing.T) {
	for _, code := range []string{
		"terminal_node_unreachable",
		"terminal_executor_unavailable",
		"terminal_credential_boundary_unavailable",
	} {
		client, surface := start(t, fixtures.Options{Active: true})
		surface.SetFailure("create", http.StatusServiceUnavailable, code, "不能建立会话", "connect")

		session, err := client.Open(context.Background(), nodeTarget())
		if err == nil {
			t.Fatalf("%s: a refused creation must fail", code)
		}
		if session != nil {
			t.Fatalf("%s: session = %+v, want none", code, session)
		}
		apiError, ok := err.(*terminal.APIError)
		if !ok {
			t.Fatalf("%s: error = %v, want an APIError", code, err)
		}
		if apiError.Code != code {
			t.Fatalf("%s: code = %q, want the refusal's own code", code, apiError.Code)
		}
	}
}

// TestSession__FailureEndsOnlyItsOwnSession checks one session's terminal failure
// leaves another connected session usable (CONSOLE-C-12).
func TestSession__FailureEndsOnlyItsOwnSession(t *testing.T) {
	surface := fixtures.NewTerminal(fixtures.Options{Active: true, ConsoleToken: consoleToken, Extension: extension})
	served := surface.Handler()
	failedID := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failedID != "" && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/input") && strings.Contains(r.URL.Path, failedID) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"terminal_executor_unavailable","message":"执行服务不可用","stage":"connect"}}`))
			return
		}
		served.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	first := openTarget(t, client, terminal.Target{Type: terminal.TargetNode, ID: "node-a", UID: "uid-a"})
	failedID = first.View().SessionID
	second := openTarget(t, client, terminal.Target{Type: terminal.TargetNode, ID: "node-b", UID: "uid-b"})

	if _, err := first.Send(context.Background(), []byte("id")); err == nil {
		t.Fatal("the failed session's input must be refused")
	}
	view := first.View()
	if first.State() != terminal.StateFailed || view.Reason != "terminal_executor_unavailable" {
		t.Fatalf("first view = %+v, want failed with the executor's own reason", view)
	}
	if second.State() != terminal.StateConnected || !second.CanInput() {
		t.Fatalf("second state = %q, want it still connected", second.State())
	}
	if _, err := second.Send(context.Background(), []byte("id")); err != nil {
		t.Fatalf("the surviving session's input: %v", err)
	}
}

// TestSession__FailureKeepsItsReasonAndRecoveryNeedsANewSession checks a
// connected session that fails holds the control plane's own reason, refuses
// further input without another request, and only a new session works again
// (CONSOLE-C-10, CONSOLE-C-12, CONSOLE-C-14).
func TestSession__FailureKeepsItsReasonAndRecoveryNeedsANewSession(t *testing.T) {
	client, surface := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	oldID := session.View().SessionID
	surface.SetFailure("input", http.StatusServiceUnavailable, "terminal_executor_unavailable", "执行服务不可用", "connect")

	_, err := session.Send(context.Background(), []byte("id"))
	apiError, ok := err.(*terminal.APIError)
	if !ok || apiError.Code != "terminal_executor_unavailable" {
		t.Fatalf("send error = %v, want terminal_executor_unavailable", err)
	}
	view := session.View()
	if session.State() != terminal.StateFailed || view.Reason != "terminal_executor_unavailable" {
		t.Fatalf("view = %+v, want failed keeping the executor's reason", view)
	}
	calls := surface.InputCalls()
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("old session send error = %v, want %s", err, terminal.CodeEnded)
	}
	if got := surface.InputCalls(); got != calls {
		t.Fatalf("input calls = %d, want %d: the failed input must not be replayed", got, calls)
	}

	surface.ClearFailure()
	recovered, err := client.Open(context.Background(), nodeTarget())
	if err != nil {
		t.Fatalf("recovery open: %v", err)
	}
	if recovered.View().SessionID == oldID {
		t.Fatalf("recovered session = %q, want a new session", recovered.View().SessionID)
	}
	if err := recovered.Attach(context.Background()); err != nil {
		t.Fatalf("recovery attach: %v", err)
	}
	if _, err := recovered.Send(context.Background(), []byte("id")); err != nil {
		t.Fatalf("recovered session input: %v", err)
	}
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("old session after recovery = %v, want %s", err, terminal.CodeEnded)
	}
}

// TestSession__EndedPodInputKeepsItsTargetAndReason checks an input refusal
// from a connected Pod session keeps the control plane's own code, marks the
// session's target and reason, stops its input and leaves another real session
// working (CONSOLE-C-10, CONSOLE-TC-13).
func TestSession__EndedPodInputKeepsItsTargetAndReason(t *testing.T) {
	surface := fixtures.NewTerminal(fixtures.Options{Active: true, ConsoleToken: consoleToken, Extension: extension})
	served := surface.Handler()
	failedID := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failedID != "" && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/input") && strings.Contains(r.URL.Path, failedID) {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"terminal_target_ended","message":"容器已退出","stage":"connect"}}`))
			return
		}
		served.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := terminal.New(server.URL, extension, consoleToken)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}
	pod := terminal.Target{Type: terminal.TargetPod, ID: "shop-0", UID: "uid-0", Namespace: "home", Container: "web"}
	podSession := openTarget(t, client, pod)
	failedID = podSession.View().SessionID
	other := openTarget(t, client, nodeTarget())

	_, err = podSession.Send(context.Background(), []byte("id"))
	apiError, ok := err.(*terminal.APIError)
	if !ok || apiError.Code != "terminal_target_ended" {
		t.Fatalf("send error = %v, want terminal_target_ended", err)
	}
	view := podSession.View()
	if podSession.State() != terminal.StateFailed || view.Reason != "terminal_target_ended" {
		t.Fatalf("view = %+v, want failed with the terminated target's own reason", view)
	}
	if view.TargetID != "shop-0" || view.Container != "web" {
		t.Fatalf("view = %+v, want the session's own Pod target", view)
	}
	if podSession.CanInput() {
		t.Fatal("a terminated session must not accept input")
	}
	if _, err := podSession.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("second send error = %v, want %s", err, terminal.CodeEnded)
	}
	if _, err := other.Send(context.Background(), []byte("id")); err != nil {
		t.Fatalf("another session's input after the Pod ended: %v", err)
	}
}

// TestSession__SendThenEndRefusesFurtherInput checks the explicit end leaves no
// input path behind (CONSOLE-C-11).
func TestSession__SendThenEndRefusesFurtherInput(t *testing.T) {
	client, _ := start(t, fixtures.Options{Active: true})
	session := open(t, client)
	if _, err := session.Send(context.Background(), []byte("id")); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := session.End(context.Background()); err != nil {
		t.Fatalf("end: %v", err)
	}
	if _, err := session.Send(context.Background(), []byte("id")); !isSessionError(err, terminal.CodeEnded) {
		t.Fatalf("send after end error = %v, want %s", err, terminal.CodeEnded)
	}
}

// openTarget creates and attaches one session for the given target.
func openTarget(t *testing.T, client *terminal.Client, target terminal.Target) *terminal.Session {
	t.Helper()
	session, err := client.Open(context.Background(), target)
	if err != nil {
		t.Fatalf("open %s: %v", target.ID, err)
	}
	if err := session.Attach(context.Background()); err != nil {
		t.Fatalf("attach %s: %v", target.ID, err)
	}
	return session
}
