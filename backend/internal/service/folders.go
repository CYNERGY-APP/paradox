package service

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
)

// maxFolderEntries keeps a listing of a huge directory small enough to render.
const maxFolderEntries = 2000

// FolderService lists directories on the backend machine so the UI can offer a folder picker.
// Browsers cannot reveal absolute paths, so the picker has to ask the server.
type FolderService struct {
	allowedRoots []string
}

func NewFolderService(allowedRoots []string) *FolderService {
	return &FolderService{allowedRoots: allowedRoots}
}

// List returns the sub-folders of rawPath, or of the first shortcut when rawPath is empty.
func (s *FolderService) List(rawPath string) (domain.FolderListing, error) {
	shortcuts := s.shortcuts()
	if strings.TrimSpace(rawPath) == "" {
		rawPath = shortcuts[0]
	}
	dir, err := resolveDirectory(rawPath, "path")
	if err != nil {
		return domain.FolderListing{}, err
	}
	if !withinAny(s.allowedRoots, dir) {
		return domain.FolderListing{}, domain.NewValidationError("path is outside PARADOX_ALLOWED_ROOTS")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return domain.FolderListing{}, domain.NewValidationError(fmt.Sprintf("cannot read %s: %v", dir, err))
	}
	listing := domain.FolderListing{Path: dir, Parent: s.parent(dir), Folders: []domain.FolderEntry{}, Shortcuts: shortcuts}
	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		if isDirectory(entry, fullPath) {
			if len(listing.Folders) == maxFolderEntries {
				listing.Truncated = true
				continue
			}
			listing.Folders = append(listing.Folders, domain.FolderEntry{
				Name: entry.Name(), Path: fullPath, Hidden: strings.HasPrefix(entry.Name(), "."),
			})
		} else if entry.Type().IsRegular() && ingest.IsMarkdown(entry.Name()) {
			listing.MarkdownFiles++
		}
	}
	slices.SortFunc(listing.Folders, func(a, b domain.FolderEntry) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return listing, nil
}

// shortcuts are the allowed roots when they are configured, otherwise the home folder and the filesystem root.
func (s *FolderService) shortcuts() []string {
	if len(s.allowedRoots) > 0 {
		roots := make([]string, 0, len(s.allowedRoots))
		for _, root := range s.allowedRoots {
			roots = append(roots, resolveRoot(root))
		}
		return roots
	}
	shortcuts := []string{}
	if home, err := os.UserHomeDir(); err == nil {
		shortcuts = append(shortcuts, resolveRoot(home))
	}
	return append(shortcuts, string(filepath.Separator))
}

// parent is empty at the filesystem root and when going up would leave the allowed roots.
func (s *FolderService) parent(dir string) string {
	parent := filepath.Dir(dir)
	if parent == dir || !withinAny(s.allowedRoots, parent) {
		return ""
	}
	return parent
}

// isDirectory follows symlinks, so a linked folder can be opened like a real one.
func isDirectory(entry os.DirEntry, fullPath string) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&os.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(fullPath)
	return err == nil && info.IsDir()
}
