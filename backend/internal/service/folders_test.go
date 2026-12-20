package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

func TestFolderListing(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"skills", ".claude", "Workflows"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"AGENTS.md", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(root, file), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	folders := NewFolderService([]string{root})

	listing, err := folders.List("")
	if err != nil {
		t.Fatal(err)
	}
	if listing.Path != root || listing.Parent != "" || listing.MarkdownFiles != 1 {
		t.Fatalf("unexpected listing %+v", listing)
	}
	names := []string{}
	for _, folder := range listing.Folders {
		names = append(names, folder.Name)
	}
	if len(names) != 3 || names[0] != ".claude" || !listing.Folders[0].Hidden || names[1] != "skills" || names[2] != "Workflows" {
		t.Fatalf("unexpected folders %v", names)
	}

	child, err := folders.List(filepath.Join(root, "skills"))
	if err != nil {
		t.Fatal(err)
	}
	if child.Parent != root {
		t.Fatalf("parent = %q, want %q", child.Parent, root)
	}

	var validation *domain.ValidationError
	if _, err := folders.List(filepath.Dir(root)); !errors.As(err, &validation) {
		t.Fatalf("listing outside the allowed roots must fail, got %v", err)
	}
	if _, err := folders.List("relative/path"); !errors.As(err, &validation) {
		t.Fatalf("relative paths must fail, got %v", err)
	}
}
