package buildinfo

import "testing"

func TestGoVersionIsNotEmpty(t *testing.T) {
	if got := GoVersion(); got == "" {
		t.Fatal("GoVersion() returned empty string")
	}
}

func TestVersionIsOverridable(t *testing.T) {
	old := Version
	Version = "1.2.3"
	t.Cleanup(func() { Version = old })

	if Version != "1.2.3" {
		t.Fatalf("Version = %q; want %q", Version, "1.2.3")
	}
}
