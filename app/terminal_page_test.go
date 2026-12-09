package app_test

import (
	"testing"

	"github.com/tsic404/kosd/pkg/extension"

	"github.com/tsic404/kos-console/app"
)

// TestTerminalPage__OrdersTheFiveItemsWithTheirOwnSource checks the page
// declares the five display items in the order the design's diagram fixes and
// that each item carries the reference and reason the page reads
// (CONSOLE-C-8, DASH-C-52).
func TestTerminalPage__OrdersTheFiveItemsWithTheirOwnSource(t *testing.T) {
	page := app.TerminalPage()
	want := []struct {
		id     string
		source string
		reason string
	}{
		{app.ItemTargetTypes, extension.PageSourceComputed, app.TargetTypesReason},
		{app.ItemNodeTargets, extension.PageSourceObject, app.NodeTargetsReason},
		{app.ItemPodTargets, extension.PageSourceObject, app.PodTargetsReason},
		{app.ItemSessionState, extension.PageSourceRead, app.SessionStateReason},
		{app.ItemSessionAudit, extension.PageSourceDatabase, app.SessionAuditReason},
	}
	if page.ID != app.PageTerminal || page.Title == "" || page.Location != "desktop" {
		t.Fatalf("page identity = %+v, want the desktop terminal page", page)
	}
	if len(page.Items) != len(want) {
		t.Fatalf("items = %d, want %d", len(page.Items), len(want))
	}
	for index, expected := range want {
		item := page.Items[index]
		if item.ID != expected.id {
			t.Fatalf("item %d = %q, want %q", index, item.ID, expected.id)
		}
		if item.Label == "" {
			t.Fatalf("item %q carries no label", item.ID)
		}
		if item.Source != expected.source {
			t.Fatalf("item %q source = %q, want %q", item.ID, item.Source, expected.source)
		}
		if item.Reference != app.Identifier+"/"+expected.id {
			t.Fatalf("item %q reference = %q, want the product's own item", item.ID, item.Reference)
		}
		if item.Reason != expected.reason {
			t.Fatalf("item %q reason = %q, want the page's own statement", item.ID, item.Reason)
		}
	}
}

// TestDeclaration__WithdrawsOnlyItsOwnPageAndSetting checks uninstall keeps
// neither contribution and the package declares no other retention
// (CONSOLE-C-16, KOSD-C-17).
func TestDeclaration__WithdrawsOnlyItsOwnPageAndSetting(t *testing.T) {
	declaration := app.Declaration()
	retained := map[string]bool{}
	for _, retention := range declaration.Retention {
		retained[retention.Resource] = retention.Keep
	}
	if len(retained) != 2 {
		t.Fatalf("retention = %+v, want exactly the page and the setting", retained)
	}
	if keep, present := retained["pages"]; !present || keep {
		t.Fatalf("retention = %+v, want the page withdrawn", retained)
	}
	if keep, present := retained["settings"]; !present || keep {
		t.Fatalf("retention = %+v, want the setting withdrawn", retained)
	}
	if len(declaration.Permissions) != 0 {
		t.Fatalf("permissions = %+v, want none: the browser holds no native credential", declaration.Permissions)
	}
	if len(declaration.Dependencies.Components) != 0 || len(declaration.Dependencies.Capabilities) != 0 {
		t.Fatalf("dependencies = %+v, want none", declaration.Dependencies)
	}
	if len(declaration.Contributions.Apps) != 0 || len(declaration.Contributions.Controllers) != 0 {
		t.Fatal("the package declares no window application or controller")
	}
}

// TestTerminalPage__DeclaresExactlyOneCreateAndOneEnd checks both session
// actions are present, each exactly once, with the method and path it submits;
// a duplicate create or a missing end fails the case (CONSOLE-C-16, KOSD-F-20).
func TestTerminalPage__DeclaresExactlyOneCreateAndOneEnd(t *testing.T) {
	page := app.TerminalPage()
	if len(page.Actions) != 2 {
		t.Fatalf("actions = %+v, want exactly the create and end actions", page.Actions)
	}
	counts := map[string]int{}
	want := map[string]string{
		app.ActionTerminalCreate: "POST " + app.PathTerminalSessions,
		app.ActionTerminalEnd:    "DELETE " + app.PathTerminalSession,
	}
	for _, action := range page.Actions {
		expected, known := want[action.ID]
		if !known {
			t.Fatalf("unexpected action %q", action.ID)
		}
		counts[action.ID]++
		if action.Method+" "+action.Path != expected {
			t.Fatalf("action %q = %s %s, want %s", action.ID, action.Method, action.Path, expected)
		}
	}
	if counts[app.ActionTerminalCreate] != 1 || counts[app.ActionTerminalEnd] != 1 {
		t.Fatalf("action counts = %v, want one create and one end", counts)
	}
}
