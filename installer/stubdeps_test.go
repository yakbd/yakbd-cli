package installer

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestStubStaysOffline: the layout installers' program never gets a network stack or the update check
// (docs/updates.md: a layout installer never uses the network). go list -deps of installer/stub for windows/386.
func TestStubStaysOffline(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./installer/stub")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=386", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 10 {
		t.Fatalf("go list gave %d packages", len(deps))
	}
	for _, d := range deps {
		switch {
		case d == "net" || strings.HasPrefix(d, "net/") || d == "crypto/tls" || strings.HasPrefix(d, "crypto/tls/") ||
			d == "github.com/yakbd/yakbd-cli/internal/update":
			t.Errorf("installer/stub depends on %s", d)
		}
	}
}
