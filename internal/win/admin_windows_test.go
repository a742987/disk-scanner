//go:build windows

package win

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

// ShellExecuteExW rejects the call if cbSize is not exactly this layout.
// We only ship 64-bit Windows targets, where the C struct is 112 bytes.
func TestShellExecuteInfoSize(t *testing.T) {
	if unsafe.Sizeof(shellExecuteInfo{}) != 112 {
		t.Fatalf("shellExecuteInfo size = %d, want 112 (64-bit SHELLEXECUTEINFOW)", unsafe.Sizeof(shellExecuteInfo{}))
	}
}

// TestElevateWaitChildExitCode exercises the real ShellExecuteExW + wait
// path only when the test process is already elevated, so it can never pop
// a UAC prompt on a developer machine.
func TestElevateWaitChildExitCode(t *testing.T) {
	if !IsAdmin() {
		t.Skip("elevation wait smoke test requires an already-elevated test process")
	}
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	if _, err := os.Stat(cmd); err != nil {
		t.Skipf("cmd.exe unavailable: %v", err)
	}
	code, err := ElevateWait(cmd, []string{"/c", "exit", "7"})
	if err != nil {
		t.Fatalf("ElevateWait: %v", err)
	}
	if code != 7 {
		t.Errorf("child exit = %d, want 7", code)
	}
}
