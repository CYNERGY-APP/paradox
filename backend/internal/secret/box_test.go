package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "secret.key")
	box, err := LoadOrCreateBox(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("ghp_example")
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "ghp_example" || sealed == "" {
		t.Fatalf("value was not encrypted: %q", sealed)
	}

	// A second load must reuse the key on disk, not create a new one.
	reloaded, err := LoadOrCreateBox(path)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := reloaded.Open(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if opened != "ghp_example" {
		t.Fatalf("got %q", opened)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != keyFileMode {
		t.Fatalf("key file mode is %v", info.Mode().Perm())
	}
}

func TestEmptyStaysEmpty(t *testing.T) {
	box, err := NewBox(make([]byte, keyBytes))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("")
	if err != nil || sealed != "" {
		t.Fatalf("Seal(\"\") = %q, %v", sealed, err)
	}
	opened, err := box.Open("")
	if err != nil || opened != "" {
		t.Fatalf("Open(\"\") = %q, %v", opened, err)
	}
}

func TestOpenRejectsOtherKey(t *testing.T) {
	first, _ := NewBox(make([]byte, keyBytes))
	otherKey := make([]byte, keyBytes)
	otherKey[0] = 1
	second, _ := NewBox(otherKey)
	sealed, err := first.Seal("token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Open(sealed); err == nil {
		t.Fatal("expected an error when opening with another key")
	}
}
