package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/pages"

	"github.com/tsic404/kos-console/app"
)

// failingTargets answers both inventories with one failure.
type failingTargets struct{ failure *controlplane.Error }

func (f failingTargets) NodeTargets(context.Context, identity.Session) ([]app.NodeTarget, *controlplane.Error) {
	return nil, f.failure
}

func (f failingTargets) PodTargets(context.Context, identity.Session) ([]app.PodTarget, *controlplane.Error) {
	return nil, f.failure
}

// failingSessions answers the session list with one failure.
type failingSessions struct{ failure *controlplane.Error }

func (f failingSessions) List(context.Context, identity.Session) ([]app.SessionView, *controlplane.Error) {
	return nil, f.failure
}

// failingAudits answers the audit read with one failure.
type failingAudits struct{ failure *controlplane.Error }

func (f failingAudits) Events(context.Context, identity.Session, string) ([]app.AuditEvent, *controlplane.Error) {
	return nil, f.failure
}

// readItem resolves one page item for the member session and returns its
// failure.
func readItem(t *testing.T, readings *app.Readings, item string) (pages.Reading, *controlplane.Error) {
	t.Helper()
	return readings.Read(context.Background(), memberSession, extension.PageItem{ID: item, Source: extension.PageSourceRead})
}

// readItemAs resolves one page item for the given session.
func readItemAs(t *testing.T, readings *app.Readings, session identity.Session, item string) (pages.Reading, *controlplane.Error) {
	t.Helper()
	return readings.Read(context.Background(), session, extension.PageItem{ID: item, Source: extension.PageSourceRead})
}

// TestNodeTargetsRead__ReportsTheInventoriesFailure checks a node inventory
// failure is not turned into an empty list (CONSOLE-C-9).
func TestNodeTargetsRead__ReportsTheInventoriesFailure(t *testing.T) {
	failure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "nodes down", Stage: controlplane.StageRead}
	readings := &app.Readings{Targets: failingTargets{failure: failure}, Now: func() time.Time { return readClock }}

	_, got := readItemAs(t, readings, ownerSession, app.ItemNodeTargets)
	if got != failure {
		t.Fatalf("failure = %+v, want the inventory's own failure", got)
	}
}

// TestPodTargetsRead__ReportsTheInventoriesFailure checks a Pod inventory failure
// reaches the page unchanged (CONSOLE-C-8).
func TestPodTargetsRead__ReportsTheInventoriesFailure(t *testing.T) {
	failure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "pods down", Stage: controlplane.StageRead}
	readings := &app.Readings{Targets: failingTargets{failure: failure}, Now: func() time.Time { return readClock }}

	_, got := readItem(t, readings, app.ItemPodTargets)
	if got != failure {
		t.Fatalf("failure = %+v, want the inventory's own failure", got)
	}
}

// TestPodTargetsRead__WithoutASourceIsCapabilityMissing checks a deployment that
// wired no Pods reports the capability instead of an empty inventory
// (KOSD-C-53).
func TestPodTargetsRead__WithoutASourceIsCapabilityMissing(t *testing.T) {
	readings := &app.Readings{Now: func() time.Time { return readClock }}

	_, failure := readItem(t, readings, app.ItemPodTargets)
	if failure == nil || failure.Code != controlplane.CodeCapabilityMissing || failure.Stage != controlplane.StageCapability {
		t.Fatalf("failure = %+v, want a missing capability", failure)
	}
}

// TestSessionStateRead__WithoutASourceIsCapabilityMissing checks the session
// surface is required rather than invented (KOSD-C-90).
func TestSessionStateRead__WithoutASourceIsCapabilityMissing(t *testing.T) {
	readings := &app.Readings{Now: func() time.Time { return readClock }}

	_, failure := readItem(t, readings, app.ItemSessionState)
	if failure == nil || failure.Code != controlplane.CodeCapabilityMissing {
		t.Fatalf("failure = %+v, want a missing capability", failure)
	}
}

// TestSessionStateRead__ReportsTheSessionListsFailure checks a session list
// failure is passed through.
func TestSessionStateRead__ReportsTheSessionListsFailure(t *testing.T) {
	failure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "sessions down", Stage: controlplane.StageRead}
	readings := &app.Readings{Sessions: failingSessions{failure: failure}, Now: func() time.Time { return readClock }}

	_, got := readItem(t, readings, app.ItemSessionState)
	if got != failure {
		t.Fatalf("failure = %+v, want the session list's own failure", got)
	}
}

// TestSessionAuditRead__WithoutAuditsIsCapabilityMissing checks the audit read
// requires both the session list and the audit source (KOSD-C-96).
func TestSessionAuditRead__WithoutAuditsIsCapabilityMissing(t *testing.T) {
	readings := &app.Readings{Sessions: fakeSessions{}, Now: func() time.Time { return readClock }}

	_, failure := readItem(t, readings, app.ItemSessionAudit)
	if failure == nil || failure.Code != controlplane.CodeCapabilityMissing {
		t.Fatalf("failure = %+v, want a missing capability", failure)
	}
}

// TestSessionAuditRead__ReportsTheSessionListsFailure checks the audit read stops
// at a failing session list.
func TestSessionAuditRead__ReportsTheSessionListsFailure(t *testing.T) {
	failure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "sessions down", Stage: controlplane.StageRead}
	readings := &app.Readings{
		Sessions: failingSessions{failure: failure},
		Audits:   fakeAudits{},
		Now:      func() time.Time { return readClock },
	}

	_, got := readItem(t, readings, app.ItemSessionAudit)
	if got != failure {
		t.Fatalf("failure = %+v, want the session list's own failure", got)
	}
}

// TestSessionAuditRead__ReportsTheAuditFailure checks a per-session audit failure
// stops the whole item instead of returning a partial trail.
func TestSessionAuditRead__ReportsTheAuditFailure(t *testing.T) {
	failure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "audit down", Stage: controlplane.StageRead}
	readings := &app.Readings{
		Sessions: fakeSessions{sessions: []app.SessionView{{SessionID: "ts-1"}}},
		Audits:   failingAudits{failure: failure},
		Now:      func() time.Time { return readClock },
	}

	_, got := readItem(t, readings, app.ItemSessionAudit)
	if got != failure {
		t.Fatalf("failure = %+v, want the audit's own failure", got)
	}
}

// sessionSurfaceFails is a Sessions seam that fails the case if a target read
// touches it.
type sessionSurfaceFails struct{ t *testing.T }

func (s sessionSurfaceFails) List(context.Context, identity.Session) ([]app.SessionView, *controlplane.Error) {
	s.t.Fatal("a target read must not list or create sessions")
	return nil, nil
}

// TestTargetListReads__DoNotTouchTheSessionSurface checks the page's target lists
// are resolved without listing or creating a session (CONSOLE-C-17).
func TestTargetListReads__DoNotTouchTheSessionSurface(t *testing.T) {
	readings := &app.Readings{
		Targets: fakeTargets{
			nodes: []app.NodeTarget{{TargetType: "node", TargetID: "node-a", TargetUID: "uid-a"}},
			pods:  []app.PodTarget{{Namespace: "home", Application: "shop", Pod: "shop-0", TargetUID: "uid-0", Containers: []string{"web"}}},
		},
		Sessions: sessionSurfaceFails{t: t},
		Now:      func() time.Time { return readClock },
	}

	if _, failure := readItemAs(t, readings, ownerSession, app.ItemNodeTargets); failure != nil {
		t.Fatalf("node targets: %v", failure)
	}
	if _, failure := readItem(t, readings, app.ItemPodTargets); failure != nil {
		t.Fatalf("pod targets: %v", failure)
	}
}

// TestEmptyTargetReads__StateThereIsNothingToConnect checks an empty inventory
// carries the page's own empty statement instead of a blank prompt
// (CONSOLE-C-17).
func TestEmptyTargetReads__StateThereIsNothingToConnect(t *testing.T) {
	readings := &app.Readings{Targets: fakeTargets{}, Now: func() time.Time { return readClock }}

	for _, item := range []string{app.ItemNodeTargets, app.ItemPodTargets} {
		session := memberSession
		if item == app.ItemNodeTargets {
			session = ownerSession
		}
		value, failure := readItemAs(t, readings, session, item)
		if failure != nil {
			t.Fatalf("%s: %v", item, failure)
		}
		view, _ := value.Value.(map[string]any)
		if view["empty"] != app.EmptyTargetsReason {
			t.Fatalf("%s empty statement = %v, want the page's own statement", item, view["empty"])
		}
	}
}

// TestRead__StampsTheObservationTime checks every read carries the moment it
// observed its value, which the page's stale marker compares against
// (KOSD-C-13).
func TestRead__StampsTheObservationTime(t *testing.T) {
	readings := &app.Readings{Now: func() time.Time { return readClock }}

	reading, failure := readItem(t, readings, app.ItemTargetTypes)
	if failure != nil {
		t.Fatalf("target types: %v", failure)
	}
	if !reading.ObservedAt.Equal(readClock) {
		t.Fatalf("observed at = %v, want the read clock", reading.ObservedAt)
	}
}
