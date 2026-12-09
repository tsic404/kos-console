package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tsic404/kosd/pkg/controlplane"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"

	"github.com/tsic404/kos-console/app"
)

// failingSource answers every list with one error, so a case can prove the
// inventory reports a source failure instead of an empty list.
type failingSource struct{ err error }

func (f failingSource) List(context.Context, controlplane.ObjectType, string) ([]controlplane.ObservedObject, error) {
	return nil, f.err
}

func (f failingSource) Get(context.Context, controlplane.ObjectType, string, string) (controlplane.ObservedObject, error) {
	return controlplane.ObservedObject{}, f.err
}

// recordingPods records the namespace and application it is asked for.
type recordingPods struct {
	namespace string
	name      string
	pods      map[string][]app.PodCandidate
	failure   *controlplane.Error
}

func (r *recordingPods) Pods(_ context.Context, namespace, name string) ([]app.PodCandidate, *controlplane.Error) {
	r.namespace, r.name = namespace, name
	if r.failure != nil {
		return nil, r.failure
	}
	return r.pods[name], nil
}

// nodeObject is one stored node with its immutable identity.
func nodeObject(name, uid string, observedAt time.Time) controlplane.ObservedObject {
	return controlplane.ObservedObject{
		Object:     map[string]any{"metadata": map[string]any{"name": name, "uid": uid}},
		ObservedAt: observedAt,
	}
}

// TestNodeTargets__OwnerSeesEachNodeAsRootAtNode checks the node inventory keeps
// the node's identity, carries empty namespace and container strings, names the
// root execution identity and marks only a stale observation stale
// (CONSOLE-C-7, KOSD-C-93, KOSD-C-95).
func TestNodeTargets__OwnerSeesEachNodeAsRootAtNode(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Node": {
			nodeObject("node-a", "uid-a", readClock),
			nodeObject("node-b", "uid-b", readClock.Add(-2*time.Hour)),
		},
	}}
	targets := &app.ObjectTargets{Source: source, Now: func() time.Time { return readClock }}

	nodes, failure := targets.NodeTargets(context.Background(), ownerSession)
	if failure != nil {
		t.Fatalf("node targets: %v", failure)
	}
	if len(nodes) != 2 {
		t.Fatalf("nodes = %+v, want both nodes", nodes)
	}
	first, second := nodes[0], nodes[1]
	if first.TargetType != "node" || first.TargetID != "node-a" || first.TargetUID != "uid-a" {
		t.Fatalf("node target = %+v, want the node's own identity", first)
	}
	if first.Namespace != "" || first.Container != "" {
		t.Fatalf("node target = %+v, want empty namespace and container", first)
	}
	if len(first.ExecutionIdentities) != 1 || first.ExecutionIdentities[0] != "root@node" {
		t.Fatalf("execution identities = %v, want root@node", first.ExecutionIdentities)
	}
	if first.Stale {
		t.Fatal("a node observed at the read clock must not be stale")
	}
	if !second.Stale {
		t.Fatal("a node observed two hours ago must be stale")
	}
}

// TestNodeTargets__NonOwnerIsAnsweredWithoutReadingTheSource checks a role that
// may not connect to a node gets an empty list even from a failing source
// (CONSOLE-C-10).
func TestNodeTargets__NonOwnerIsAnsweredWithoutReadingTheSource(t *testing.T) {
	targets := &app.ObjectTargets{Source: failingSource{err: errors.New("down")}}
	for _, session := range []identity.Session{memberSession, {Username: "guest", Role: write.RoleGuest}} {
		nodes, failure := targets.NodeTargets(context.Background(), session)
		if failure != nil {
			t.Fatalf("node targets for %q: %v", session.Username, failure)
		}
		if len(nodes) != 0 {
			t.Fatalf("node targets for %q = %+v, want none", session.Username, nodes)
		}
	}
}

// TestNodeTargets__SourceFailureNamesTheRead checks a source failure reaches the
// page as a retryable read failure instead of an empty inventory.
func TestNodeTargets__SourceFailureNamesTheRead(t *testing.T) {
	targets := &app.ObjectTargets{Source: failingSource{err: errors.New("source down")}}
	_, failure := targets.NodeTargets(context.Background(), ownerSession)
	if failure == nil {
		t.Fatal("a source failure must be reported")
	}
	if failure.Code != controlplane.CodeClusterUnavailable || failure.Stage != controlplane.StageRead || !failure.Retryable {
		t.Fatalf("failure = %+v, want a retryable cluster read failure", failure)
	}
}

// TestPodTargets__PausedApplicationContributesNoPod checks a paused application
// is not offered even when the account owns it (CONSOLE-C-8).
func TestPodTargets__PausedApplicationContributesNoPod(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Application": {{Object: applicationObject("home", "shop", "lin", true), ObservedAt: readClock}},
	}}
	pods := &recordingPods{pods: map[string][]app.PodCandidate{
		"shop": {{Namespace: "home", Name: "shop-0", UID: "uid-0", Containers: []string{"web"}, ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Pods: pods, Now: func() time.Time { return readClock }}

	offered, failure := targets.PodTargets(context.Background(), memberSession)
	if failure != nil {
		t.Fatalf("pod targets: %v", failure)
	}
	if len(offered) != 0 {
		t.Fatalf("pod targets = %+v, want none for a paused application", offered)
	}
	if pods.name != "" {
		t.Fatalf("the paused application asked for %q, want no projection", pods.name)
	}
}

// TestPodTargets__UndeclaredNamespaceFallsBackToTheMetadataNamespace checks the
// projection is asked for the namespace the application object lives in when its
// spec declares none (CONSOLE-C-8).
func TestPodTargets__UndeclaredNamespaceFallsBackToTheMetadataNamespace(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Application": {{Object: map[string]any{
			"metadata": map[string]any{"namespace": "home", "name": "shop", "uid": "uid-shop"},
			"spec":     map[string]any{"owner": "lin"},
		}, ObservedAt: readClock}},
	}}
	pods := &recordingPods{pods: map[string][]app.PodCandidate{
		"shop": {{Namespace: "home", Name: "shop-0", UID: "uid-0", Containers: []string{"web"}, ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Pods: pods, Now: func() time.Time { return readClock }}

	offered, failure := targets.PodTargets(context.Background(), memberSession)
	if failure != nil {
		t.Fatalf("pod targets: %v", failure)
	}
	if pods.namespace != "home" {
		t.Fatalf("projection asked for namespace %q, want the object's namespace", pods.namespace)
	}
	if len(offered) != 1 || offered[0].SelectedContainer != "web" {
		t.Fatalf("pod targets = %+v, want the single-container Pod with web preselected", offered)
	}
	if offered[0].Stale {
		t.Fatal("a Pod observed at the read clock must not be stale")
	}
}

// TestPodTargets__GuestSeesNoPod checks a Guest may write no application and so
// is offered no Pod (CONSOLE-C-10).
func TestPodTargets__GuestSeesNoPod(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Application": {{Object: applicationObject("home", "shop", "lin", false), ObservedAt: readClock}},
	}}
	pods := &recordingPods{pods: map[string][]app.PodCandidate{
		"shop": {{Namespace: "home", Name: "shop-0", UID: "uid-0", Containers: []string{"web"}, ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Pods: pods, Now: func() time.Time { return readClock }}

	offered, failure := targets.PodTargets(context.Background(), identity.Session{Username: "guest", Role: write.RoleGuest})
	if failure != nil {
		t.Fatalf("pod targets: %v", failure)
	}
	if len(offered) != 0 {
		t.Fatalf("pod targets = %+v, want none for a Guest", offered)
	}
	if pods.name != "" {
		t.Fatalf("the projection was asked for %q on behalf of a Guest", pods.name)
	}
}

// TestPodTargets__SourceFailureNamesTheRead checks a source failure is reported
// before any application is projected.
func TestPodTargets__SourceFailureNamesTheRead(t *testing.T) {
	targets := &app.ObjectTargets{Source: failingSource{err: errors.New("source down")}, Pods: &recordingPods{}}
	_, failure := targets.PodTargets(context.Background(), memberSession)
	if failure == nil || failure.Code != controlplane.CodeClusterUnavailable || failure.Stage != controlplane.StageRead {
		t.Fatalf("failure = %+v, want a cluster read failure", failure)
	}
}

// TestPodTargets__ProjectionFailureIsPassedThrough checks a Pod projection
// failure reaches the page unchanged rather than as a partial list.
func TestPodTargets__ProjectionFailureIsPassedThrough(t *testing.T) {
	projectionFailure := &controlplane.Error{Code: controlplane.CodeClusterUnavailable, Message: "projection down", Stage: controlplane.StageRead}
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Application": {{Object: applicationObject("home", "shop", "lin", false), ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Pods: &recordingPods{failure: projectionFailure}, Now: func() time.Time { return readClock }}

	_, failure := targets.PodTargets(context.Background(), memberSession)
	if failure != projectionFailure {
		t.Fatalf("failure = %+v, want the projection's own failure", failure)
	}
}

// TestPodTargets__UndecodableApplicationIsReported checks a stored object that
// is not an application is reported, not skipped silently.
func TestPodTargets__UndecodableApplicationIsReported(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Application": {{Object: map[string]any{"spec": "not-an-object"}, ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Pods: &recordingPods{}, Now: func() time.Time { return readClock }}

	_, failure := targets.PodTargets(context.Background(), memberSession)
	if failure == nil || failure.Code != controlplane.CodeClusterUnavailable || failure.Stage != controlplane.StageRead {
		t.Fatalf("failure = %+v, want an unreadable application failure", failure)
	}
}

// TestNodeTargets__MissingMetadataReadsAsEmptyIdentity checks an object without a
// metadata map yields empty identity strings instead of a panic.
func TestNodeTargets__MissingMetadataReadsAsEmptyIdentity(t *testing.T) {
	source := fakeSource{objects: map[string][]controlplane.ObservedObject{
		"Node": {{Object: map[string]any{"metadata": "not-a-map"}, ObservedAt: readClock}},
	}}
	targets := &app.ObjectTargets{Source: source, Now: func() time.Time { return readClock }}

	nodes, failure := targets.NodeTargets(context.Background(), ownerSession)
	if failure != nil {
		t.Fatalf("node targets: %v", failure)
	}
	if len(nodes) != 1 || nodes[0].TargetID != "" || nodes[0].TargetUID != "" {
		t.Fatalf("nodes = %+v, want one target with an empty identity", nodes)
	}
}

// applicationObject is one stored application object.
func applicationObject(namespace, name, owner string, paused bool) map[string]any {
	spec := map[string]any{"owner": owner, "namespace": namespace}
	if paused {
		spec["paused"] = true
	}
	return map[string]any{
		"apiVersion": "kos.tsic.top/v1beta1",
		"kind":       "Application",
		"metadata":   map[string]any{"namespace": namespace, "name": name, "uid": "uid-" + name},
		"spec":       spec,
	}
}
