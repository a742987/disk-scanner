// Command disk-scanner finds the largest folders on one or more roots.
// It is read-only: it never deletes, moves or touches scanned files.
package main

import (
	"os"

	"github.com/a742987/disk-scanner/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
