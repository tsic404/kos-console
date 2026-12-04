// Package consoletc30 checks CONSOLE-TC-30, the narrow-window confirmation
// journey: choosing a namespace, Pod and container must create no session
// before the user confirms; a confirmed connection the executor refuses keeps
// its target and failure reason and never becomes a connected session; an
// account with no permitted target is told so; a Guest has no entry; and the
// terminal window is the design's own surface, not a Kubernetes resource list
// (CONSOLE-AC-17, CONSOLE-C-8 to CONSOLE-C-12, CONSOLE-C-17, CONSOLE-C-18).
package consoletc30

import (
	"context"
	"testing"
	"time"

	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"

	"github.com/tsic404/kos-console/app"
	"github.com/tsic404/kos-console/terminal"
	"github.com/tsic404/kos-console/tests/acceptance/fixtures"
)

// podTargetReadings is a control-plane read seam over one writable application
// whose single Pod offers two containers, so a case must make an explicit
// container choice (CONSOLE-C-8).
func podTargetReadings(owner string) *app.Readings {
	observedAt := time.Now()
	return &app.Readings{
		Targets: &app.ObjectTargets{
			Source: fixtures.Objects{Items: map[string][]controlplane.ObservedObject{
				"Application": {{
					Object:     fixtures.ApplicationObject("home", "shop", "uid-shop", owner, false),
					ObservedAt: observedAt,
				}},
			}},
			Pods: fixtures.Pods{
				"shop": {{Namespace: "home", Name: "shop-0", UID: "uid-shop-0", Containers: []string{"web", "worker"}, ObservedAt: observedAt}},
			},
		},
	}
}

// readItem resolves one declared page item for the session, failing the case on
// a read error.
func readItem(t *testing.T, readings *app.Readings, session identity.Session, id string) any {
	t.Helper()
	declared := extension.PageItem{ID: id, Label: id, Reference: app.Identifier + "/" + id}
	reading, failure := readings.Read(context.Background(), session, declared)
	if failure != nil {
		t.Fatalf("read %s: %v", id, failure)
	}
	return reading.Value
}

// TestReadingTargetList_CreatesNoSession checks the read side this half covers:
// reading the page's target lists and resolving a namespace, Pod and container
// issues no session request. The cancel control itself is the browser half's
// case, where the click and the returned page are observable.
func TestReadingTargetList_CreatesNoSession(t *testing.T) {
	client, surface := fixtures.Start(t, fixtures.Options{
		Active: true,
		Nodes:  fixtures.NodeInventory(fixtures.Node("node-a", "uid-node-a")),
	})
	readings := podTargetReadings("lin")
	member := identity.Session{Username: "lin", Role: write.RoleMember}

	if surface.SessionCount() != 0 {
		t.Fatalf("sessions before a target is chosen = %d, want none", surface.SessionCount())
	}

	types := readItem(t, readings, member, app.ItemTargetTypes).(map[string]any)
	if pod, _ := types["pod"].(map[string]any); pod["available"] != true {
		t.Fatalf("Pod target type = %v, want available", pod)
	}

	pods := readItem(t, readings, member, app.ItemPodTargets).(map[string]any)
	items := pods["items"].([]app.PodTarget)
	if len(items) != 1 {
		t.Fatalf("Pod targets = %+v, want the one writable Pod", items)
	}
	if items[0].Namespace != "home" || items[0].Pod != "shop-0" || len(items[0].Containers) != 2 {
		t.Fatalf("Pod target = %+v, want namespace home, Pod shop-0 and two containers", items[0])
	}
	if items[0].SelectedContainer != "" {
		t.Fatalf("multi-container Pod preselected %q, want no default", items[0].SelectedContainer)
	}

	// Reading the lists is all this side does; only the browser's explicit
	// confirmation may create, so the scripted control plane holds no session.
	if _, err := client.Nodes(context.Background()); err != nil {
		t.Fatalf("read nodes: %v", err)
	}
	if surface.SessionCount() != 0 {
		t.Fatalf("sessions after target lists were read = %d, want none", surface.SessionCount())
	}
	if surface.EndCalls() != 0 {
		t.Fatalf("end requests = %d, want none before a session exists", surface.EndCalls())
	}
}

// TestExecutorRefusal_KeepsTargetOutOfAConnectedSession checks that a creation
// the executor refuses answers with its own code, creates no session and never
// turns into a connected or input-accepting one.
func TestExecutorRefusal_KeepsTargetOutOfAConnectedSession(t *testing.T) {
	client, surface := fixtures.Start(t, fixtures.Options{Active: true})
	surface.SetFailure("create", 503, "terminal_executor_unavailable", "执行器不可用，不能建立会话", "connect")
	ctx := context.Background()
	target := terminal.Target{
		Type: terminal.TargetPod, ID: "shop-0", UID: "uid-shop-0",
		Namespace: "home", Container: "worker",
	}

	_, err := client.Create(ctx, target)
	apiError, ok := err.(*terminal.APIError)
	if !ok {
		t.Fatalf("create error = %v, want the control plane's failure envelope", err)
	}
	if apiError.Code != "terminal_executor_unavailable" {
		t.Fatalf("failure code = %q, want terminal_executor_unavailable", apiError.Code)
	}
	if apiError.Message != "执行器不可用，不能建立会话" || apiError.Stage != "connect" {
		t.Fatalf("failure = %+v, want the executor's own message and connect stage", apiError)
	}
	if surface.SessionCount() != 0 {
		t.Fatalf("sessions after the executor refused = %d, want none", surface.SessionCount())
	}

	// The page does not retry on its own: a second attempt is the user's, and it
	// still leaves no session or input behind.
	if _, err := client.Create(ctx, target); err == nil {
		t.Fatal("the refused creation must keep failing until the user retries")
	}
	if surface.SessionCount() != 0 || surface.InputCalls() != 0 || surface.EndCalls() != 0 {
		t.Fatalf(
			"sessions/input/end = %d/%d/%d after refusal, want 0/0/0",
			surface.SessionCount(), surface.InputCalls(), surface.EndCalls(),
		)
	}
}

// TestEmptyInventory_StatesNoTarget checks an account with no permitted target
// gets the page's own statement instead of an empty prompt or a session.
func TestEmptyInventory_StatesNoTarget(t *testing.T) {
	readings := &app.Readings{Targets: &app.ObjectTargets{Source: fixtures.Objects{}, Pods: fixtures.Pods{}}}
	member := identity.Session{Username: "lin", Role: write.RoleMember}

	nodes := readItem(t, readings, member, app.ItemNodeTargets).(map[string]any)
	if items := nodes["items"].([]app.NodeTarget); len(items) != 0 {
		t.Fatalf("node targets = %+v, want none", items)
	}
	if nodes["empty"] != app.EmptyTargetsReason || nodes["reason"] == "" {
		t.Fatalf("node empty state = %v, want %q with a reason", nodes, app.EmptyTargetsReason)
	}

	pods := readItem(t, readings, member, app.ItemPodTargets).(map[string]any)
	if items := pods["items"].([]app.PodTarget); len(items) != 0 {
		t.Fatalf("Pod targets = %+v, want none", items)
	}
	if pods["empty"] != app.EmptyTargetsReason || pods["reason"] == "" {
		t.Fatalf("Pod empty state = %v, want %q with a reason", pods, app.EmptyTargetsReason)
	}
}

// TestGuest_HasNoEntry checks the terminal page admits no Guest, so the desktop
// entry is not rendered for that identity (CONSOLE-C-10).
func TestGuest_HasNoEntry(t *testing.T) {
	page := app.TerminalPage()
	if page.Allows(write.RoleGuest) {
		t.Fatal("a Guest must not see the terminal entry")
	}
	if !page.Allows(write.RoleMember) || !page.Allows(write.RoleOwner) {
		t.Fatal("a Member and the Owner must see the terminal entry")
	}
}

// TestPageDeclaresNoLegacyResourceList checks the terminal window declares only
// the design's target, session and audit items, never the replaced Kubernetes
// resource read-only list (CONSOLE-C-18).
func TestPageDeclaresNoLegacyResourceList(t *testing.T) {
	page := app.TerminalPage()
	want := []string{
		app.ItemTargetTypes,
		app.ItemNodeTargets,
		app.ItemPodTargets,
		app.ItemSessionState,
		app.ItemSessionAudit,
	}
	if len(page.Items) != len(want) {
		t.Fatalf("page items = %+v, want exactly the design's %d items", page.Items, len(want))
	}
	for index, id := range want {
		if page.Items[index].ID != id {
			t.Fatalf("page item %d = %q, want %q", index, page.Items[index].ID, id)
		}
	}
	if len(page.Actions) != 2 || page.Actions[0].ID != app.ActionTerminalCreate || page.Actions[1].ID != app.ActionTerminalEnd {
		t.Fatalf("page actions = %+v, want the create and end entries only", page.Actions)
	}
}
