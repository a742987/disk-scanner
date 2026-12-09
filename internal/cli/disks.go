package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/a742987/disk-scanner/internal/pathx"
	"github.com/a742987/disk-scanner/internal/sizex"
	"github.com/a742987/disk-scanner/internal/win"
)

// disks is the scan-free volume inventory (FR-02). Every volume is queried
// under its own timeout, so a dead USB stick or disconnected network drive
// becomes one inline error instead of stalling the whole command.
//
// Output contract (disks --json): fixed top-level key order
// {schema_version, tool, version, volumes}; per-volume key order
// {path, type, total_bytes, free_bytes, needs_elevation} + optional error.
// The schema_version here follows the independent subcommand axis: 1.

const disksSchemaVersion = 1

var volumeTimeout = 250 * time.Millisecond

type disksReport struct {
	SchemaVersion int         `json:"schema_version"`
	Tool          string      `json:"tool"`
	Version       string      `json:"version"`
	Volumes       []volumeRow `json:"volumes"`
}

type volumeRow struct {
	Path           string `json:"path"`
	Type           string `json:"type"`
	TotalBytes     *int64 `json:"total_bytes,omitempty"`
	FreeBytes      *int64 `json:"free_bytes,omitempty"`
	NeedsElevation bool   `json:"needs_elevation"`
	Error          string `json:"error,omitempty"`
}

type spaceResult struct {
	free, total int64
	err         error
}

func runDisks(o *Options, stdout, stderr io.Writer) int {
	vols, err := volumesFunc()
	if err != nil {
		fmt.Fprintf(stderr, "disk-scanner disks: %v\n", err)
		return ExitPartial
	}
	rows := make([]volumeRow, len(vols))
	results := make(chan struct{}, len(vols))
	for i, v := range vols {
		go func(i int, v win.VolumeInfo) {
			rows[i] = probeVolume(v)
			results <- struct{}{}
		}(i, v)
	}
	for range vols {
		<-results
	}
	if !o.DisksJSON {
		printDisksTable(stdout, rows)
		return ExitOK
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(disksReport{
		SchemaVersion: disksSchemaVersion, Tool: toolName, Version: Version(),
		Volumes: rows,
	}); err != nil {
		fmt.Fprintf(stderr, "disk-scanner disks: writing JSON: %v\n", err)
		return ExitPartial
	}
	return ExitOK
}

func probeVolume(v win.VolumeInfo) volumeRow {
	row := volumeRow{
		Path:           pathx.Display(pathx.Normalize(v.Path)),
		Type:           v.Type,
		NeedsElevation: v.Type == win.VolumeFixed && !isAdminFunc(),
	}
	ch := make(chan spaceResult, 1)
	go func() {
		free, total, err := diskSpaceFunc(v.Path)
		ch <- spaceResult{free: free, total: total, err: err}
	}()
	timer := time.NewTimer(volumeTimeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		if r.err != nil {
			row.Error = r.err.Error()
			return row
		}
		free, total := r.free, r.total
		row.FreeBytes, row.TotalBytes = &free, &total
	case <-timer.C:
		row.Error = fmt.Sprintf("volume query timed out after %s", volumeTimeout)
	}
	return row
}

func printDisksTable(w io.Writer, rows []volumeRow) {
	fmt.Fprintf(w, "%-6s  %-10s  %12s  %12s  %s\n", "Path", "Type", "Total", "Free", "Notes")
	for _, r := range rows {
		total, free := "-", "-"
		if r.TotalBytes != nil {
			total = sizex.Human(*r.TotalBytes)
		}
		if r.FreeBytes != nil {
			free = sizex.Human(*r.FreeBytes)
		}
		note := ""
		if r.NeedsElevation {
			note = "full scan needs elevation"
		}
		if r.Error != "" {
			note = "error: " + r.Error
		}
		fmt.Fprintf(w, "%-6s  %-10s  %12s  %12s  %s\n", r.Path, r.Type, total, free, note)
	}
}
