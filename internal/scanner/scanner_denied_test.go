//go:build !windows

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A directory that cannot be opened counts as one inaccessible entry and
// still surfaces as a (zero-size) result row, matching legacy behavior.
func TestDeniedDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: chmod cannot deny access")
	}
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	if err := os.Mkdir(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "hidden.bin"), make([]byte, 7), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o755) })

	o, err := Run(context.Background(), root, Options{Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if o.Stats.Inaccessible != 1 || len(o.AccessErrors) != 1 {
		t.Fatalf("inaccessible = %d, accessErrors = %v, want 1/1", o.Stats.Inaccessible, o.AccessErrors)
	}
	if !strings.Contains(o.AccessErrors[0].Err, "Errno") {
		t.Errorf("access error text = %q, want errno form", o.AccessErrors[0].Err)
	}
	if !containsResult(o, secret) {
		t.Fatalf("secret folder missing from results: %v", o.Results)
	}
	for _, r := range o.Results {
		if r.Path == secret && r.Denied != 1 {
			t.Errorf("secret denied = %d, want 1", r.Denied)
		}
	}
}
