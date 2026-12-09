package artifact_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/packaging"

	"github.com/tsic404/kos-console/app"
	"github.com/tsic404/kos-console/internal/artifact"
)

// repositoryRoot is the checkout the artifact is built from.
func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

// TestBuild__PacksTheTerminalPageAndSettingAndVerifiesTheDigest checks the built
// package is the one an install path accepts and carries only this component's
// page and setting (KOSD-C-17, KOSD-C-18, SDK-C-4).
func TestBuild__PacksTheTerminalPageAndSettingAndVerifiesTheDigest(t *testing.T) {
	pkg, archive, err := artifact.Build(artifact.Options{Root: repositoryRoot(t)})
	if err != nil {
		t.Fatalf("build artifact: %v", err)
	}
	if pkg.Manifest.Identifier != app.Identifier || pkg.Manifest.Version != app.Version {
		t.Fatalf("manifest = %s@%s, want %s@%s", pkg.Manifest.Identifier, pkg.Manifest.Version, app.Identifier, app.Version)
	}
	if len(pkg.Assets) == 0 {
		t.Fatal("the artifact carries no UI assets")
	}
	for _, asset := range pkg.Assets {
		if !strings.HasPrefix(asset.Path, packaging.AssetPrefix) {
			t.Fatalf("asset %q is outside the package's asset namespace", asset.Path)
		}
	}

	verified, err := packaging.Verify(archive, pkg.Digest)
	if err != nil {
		t.Fatalf("verify the packed artifact: %v", err)
	}
	if verified.Digest != pkg.Digest {
		t.Fatalf("verified digest = %s, want the packed digest", verified.Digest)
	}
	if len(verified.Manifest.Contributions.Pages) != 1 || len(verified.Manifest.Contributions.Settings) != 1 {
		t.Fatalf("contributions = %+v, want exactly the page and the setting", verified.Manifest.Contributions)
	}
	if len(verified.Manifest.Permissions) != 0 {
		t.Fatalf("permissions = %+v, want none", verified.Manifest.Permissions)
	}
}

// TestBuildFiles__SameContentsInAnotherOrderKeepTheDigest checks the digest
// covers the content, not the order the caller listed it in (SDK-C-4).
func TestBuildFiles__SameContentsInAnotherOrderKeepTheDigest(t *testing.T) {
	first := []packaging.Asset{
		{Path: "assets/index.html", Content: []byte("<main>terminal</main>")},
		{Path: "assets/icon.svg", Content: []byte("<svg/>")},
	}
	second := []packaging.Asset{
		{Path: "assets/icon.svg", Content: []byte("<svg/>")},
		{Path: "assets/index.html", Content: []byte("<main>terminal</main>")},
	}
	original, _, err := artifact.BuildFiles(first)
	if err != nil {
		t.Fatalf("pack first set: %v", err)
	}
	reordered, _, err := artifact.BuildFiles(second)
	if err != nil {
		t.Fatalf("pack reordered set: %v", err)
	}
	if original.Digest != reordered.Digest {
		t.Fatalf("digests differ for the same contents: %s vs %s", original.Digest, reordered.Digest)
	}
}

// TestBuildFiles__ChangedAssetChangesTheDigest checks a changed asset changes the
// digest the install path compares (SDK-C-4).
func TestBuildFiles__ChangedAssetChangesTheDigest(t *testing.T) {
	original, archive, err := artifact.BuildFiles([]packaging.Asset{
		{Path: "assets/index.html", Content: []byte("<main>terminal</main>")},
		{Path: "assets/icon.svg", Content: []byte("<svg/>")},
	})
	if err != nil {
		t.Fatalf("pack original set: %v", err)
	}
	changed, _, err := artifact.BuildFiles([]packaging.Asset{
		{Path: "assets/index.html", Content: []byte("<main>terminal v2</main>")},
		{Path: "assets/icon.svg", Content: []byte("<svg/>")},
	})
	if err != nil {
		t.Fatalf("pack changed set: %v", err)
	}
	if changed.Digest == original.Digest {
		t.Fatal("a changed asset must change the digest")
	}
	if _, err := packaging.Verify(archive, changed.Digest); err == nil {
		t.Fatal("the changed digest must not verify the original archive")
	}
}

// TestBuildFiles__RejectsAnAssetOutsideTheNamespace checks the packer refuses an
// asset the install path would reject, so a caller never holds it (SDK-C-4).
func TestBuildFiles__RejectsAnAssetOutsideTheNamespace(t *testing.T) {
	if _, _, err := artifact.BuildFiles([]packaging.Asset{{Path: "index.html", Content: []byte("<main/>")}}); err == nil {
		t.Fatal("an asset outside the package's namespace must be refused")
	}
}

// TestAssetPaths__ListsEveryAssetSortedUnderTheChosenDirectory checks the names
// are exactly the archive entries, relative to the configured directory
// (SDK-C-4).
func TestAssetPaths__ListsEveryAssetSortedUnderTheChosenDirectory(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "ui", "index.html"), "<main/>")
	writeFile(t, filepath.Join(root, "ui", "app.js"), "export {};")
	writeFile(t, filepath.Join(root, "ui", "nested", "icon.svg"), "<svg/>")

	names, err := artifact.AssetPaths(artifact.Options{Root: root, AssetsDir: "ui"})
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	want := []string{"ui/app.js", "ui/index.html", "ui/nested/icon.svg"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for index := range want {
		if names[index] != want[index] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
}

// TestAssets__ReadsTheFilesThePathsName checks each listed path is read back as
// the same content, so the packer carries what the repository holds (SDK-C-4).
func TestAssets__ReadsTheFilesThePathsName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "assets", "index.html"), "<main/>")

	assets, err := artifact.Assets(artifact.Options{Root: root})
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	if len(assets) != 1 || assets[0].Path != "assets/index.html" || string(assets[0].Content) != "<main/>" {
		t.Fatalf("assets = %+v, want the repository's one asset", assets)
	}
}

// TestAssetPaths__ReportsAMissingDirectory checks a checkout without the asset
// directory fails the build instead of packing an empty package.
func TestAssetPaths__ReportsAMissingDirectory(t *testing.T) {
	_, err := artifact.AssetPaths(artifact.Options{Root: t.TempDir()})
	if err == nil {
		t.Fatal("a missing asset directory must be reported")
	}
}

// writeFile writes one file, creating its directory.
func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
