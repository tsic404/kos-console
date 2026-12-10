// Command package builds the kos-console extension package. It is the
// repository's build entry: the only way an installable artifact is produced.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/tsic404/kos-console/app"
	"github.com/tsic404/kos-console/internal/artifact"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run builds the artifact under the given root and writes it, with its digest
// sidecar, into the output directory. It returns the process exit status and is
// separate from main so the entry point's arguments and failure paths are
// exercised by a test.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("package", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root holding the asset directory")
	out := flags.String("output", "dist", "directory the artifact is written to")
	if err := flags.Parse(args); err != nil {
		// A help request is answered by the flag set and is not a failure: the
		// command exits successfully without building anything. A real argument
		// error keeps the usage status.
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	pkg, archive, err := artifact.Build(artifact.Options{Root: *root})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	name := fmt.Sprintf("%s-%s.tar.gz", app.Identifier, app.Version)
	archivePath := filepath.Join(*out, name)
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	digestPath := archivePath + ".digest"
	if err := os.WriteFile(digestPath, []byte(pkg.Digest+"\n"), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	fmt.Fprintf(stdout, "%s\n%s\n", archivePath, pkg.Digest)
	return 0
}
