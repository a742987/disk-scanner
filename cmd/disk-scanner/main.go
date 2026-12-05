// Command disk-scanner finds the largest folders on one or more roots.
// It is read-only: it never deletes, moves or touches scanned files.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/a742987/disk-scanner/internal/cli"
)

func main() {
	// Ctrl+C / SIGTERM stop the scan cooperatively: machine artifacts
	// (--report, batch scan_report.json) still receive the finalized
	// partial results marked complete=false.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.RunWithContext(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
