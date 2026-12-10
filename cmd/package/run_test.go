package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tsic404/kos-console/app"
)

// assetRoot is a repository root holding one asset, which is all the packer
// needs from a checkout.
func assetRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeAsset(t, root)
	return root
}

// writeAsset writes the one asset the packer reads.
func writeAsset(t *testing.T, root string) {
	t.Helper()
	assets := filepath.Join(root, "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatalf("create asset directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assets, "index.html"), []byte("<main/>"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
}

// runPackage runs the command entry with the given arguments.
func runPackage(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	status := run(args, &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

// TestRun__WritesTheArchiveAndItsDigestNextToIt checks the build entry writes the
// installable archive and the digest sidecar, and names both on stdout
// (SDK-C-4).
func TestRun__WritesTheArchiveAndItsDigestNextToIt(t *testing.T) {
	root := assetRoot(t)
	out := filepath.Join(t.TempDir(), "dist")

	status, stdout, stderr := runPackage(t, "-root", root, "-output", out)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %s", status, stderr)
	}
	name := app.Identifier + "-" + app.Version + ".tar.gz"
	archivePath := filepath.Join(out, name)
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	if len(archive) == 0 {
		t.Fatal("the archive is empty")
	}
	digest, err := os.ReadFile(archivePath + ".digest")
	if err != nil {
		t.Fatalf("read digest: %v", err)
	}
	if !strings.HasSuffix(string(digest), "\n") {
		t.Fatalf("digest = %q, want the value and a newline", digest)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 || lines[0] != archivePath || lines[1] != strings.TrimSpace(string(digest)) {
		t.Fatalf("stdout = %q, want the archive path and its digest", stdout)
	}
}

// TestRun__ReportsAMissingAssetDirectory checks a checkout without assets fails
// the build instead of writing a package with no UI (SDK-C-4).
func TestRun__ReportsAMissingAssetDirectory(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(t.TempDir(), "dist")

	status, stdout, stderr := runPackage(t, "-root", root, "-output", out)
	if status != 1 {
		t.Fatalf("status = %d, want the build failure status", status)
	}
	if stderr == "" {
		t.Fatal("the failure must be reported")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want nothing on a failure", stdout)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("output directory exists after a failed build: %v", err)
	}
}

// TestRun__ReportsAnUnusableOutputDirectory checks an output path that cannot be
// a directory is reported, not ignored.
func TestRun__ReportsAnUnusableOutputDirectory(t *testing.T) {
	root := assetRoot(t)
	parent := t.TempDir()
	out := filepath.Join(parent, "blocked")
	if err := os.WriteFile(out, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write blocking file: %v", err)
	}

	status, _, stderr := runPackage(t, "-root", root, "-output", out)
	if status != 1 || stderr == "" {
		t.Fatalf("status = %d, stderr = %q, want the output failure reported", status, stderr)
	}
}

// TestRun__ReportsAFailedArchiveWrite checks a write the filesystem refuses is
// reported with the failure status.
func TestRun__ReportsAFailedArchiveWrite(t *testing.T) {
	root := assetRoot(t)
	out := t.TempDir()
	name := app.Identifier + "-" + app.Version + ".tar.gz"
	if err := os.MkdirAll(filepath.Join(out, name), 0o755); err != nil {
		t.Fatalf("create blocking directory: %v", err)
	}

	status, _, stderr := runPackage(t, "-root", root, "-output", out)
	if status != 1 || stderr == "" {
		t.Fatalf("status = %d, stderr = %q, want the write failure reported", status, stderr)
	}
}

// TestRun__AnswersHelpWithSuccessAndNoPackage checks a help request prints the
// usage and exits successfully without producing an artifact. Both options are
// given before the help flag so they are parsed, and the output location the
// command would write to is asserted untouched.
func TestRun__AnswersHelpWithSuccessAndNoPackage(t *testing.T) {
	root := assetRoot(t)
	for _, flagName := range []string{"-h", "-help"} {
		out := filepath.Join(t.TempDir(), "dist")
		status, stdout, stderr := runPackage(t, "-root", root, "-output", out, flagName)
		if status != 0 {
			t.Fatalf("%s status = %d, want the help request to succeed", flagName, status)
		}
		if !strings.Contains(stderr, "Usage of package") {
			t.Fatalf("%s stderr = %q, want the usage text", flagName, stderr)
		}
		if stdout != "" {
			t.Fatalf("%s stdout = %q, want nothing on a help request", flagName, stdout)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("%s wrote the output directory it was pointed at: %v", flagName, err)
		}
	}
}

// TestRun__RejectsAnUnknownFlag checks the entry point refuses an argument it
// does not understand instead of building with defaults.
func TestRun__RejectsAnUnknownFlag(t *testing.T) {
	status, _, stderr := runPackage(t, "-not-a-flag")
	if status != 2 {
		t.Fatalf("status = %d, want the argument failure status", status)
	}
	if stderr == "" {
		t.Fatal("the argument failure must be reported")
	}
}
