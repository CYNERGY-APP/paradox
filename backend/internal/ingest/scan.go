// Package ingest reads an agent configuration folder and parses its Markdown files
// into documents, heading sections and cross-document links.
package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

type Limits struct {
	MaxFileBytes int64
	MaxFiles     int
}

var markdownExtensions = map[string]bool{".md": true, ".markdown": true}

var skippedDirectories = map[string]bool{"node_modules": true, "vendor": true}

// READMEs document the agent for humans; the agent does not follow them as instructions.
var skippedFileNames = map[string]bool{"readme.md": true, "readme.markdown": true}

// IsMarkdown reports whether a file name has a Markdown extension.
func IsMarkdown(name string) bool {
	return markdownExtensions[strings.ToLower(filepath.Ext(name))]
}

// Scan parses every Markdown file under root and resolves links between them.
func Scan(root string, limits Limits) ([]domain.ParsedDocument, error) {
	relPaths, err := collectMarkdownFiles(root, limits)
	if err != nil {
		return nil, err
	}
	parsed := make([]parsedFile, 0, len(relPaths))
	for _, relPath := range relPaths {
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", relPath, err)
		}
		parsed = append(parsed, parseFile(relPath, source))
	}
	return resolveLinks(parsed), nil
}

func collectMarkdownFiles(root string, limits Limits) ([]string, error) {
	var relPaths []string
	walkErr := filepath.WalkDir(root, func(fullPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if fullPath != root && (strings.HasPrefix(entry.Name(), ".") || skippedDirectories[entry.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		// Only regular files: skipping symlinks keeps reads inside the project root.
		name := strings.ToLower(entry.Name())
		if !entry.Type().IsRegular() || !markdownExtensions[filepath.Ext(name)] || skippedFileNames[name] {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, fullPath)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if info.Size() > limits.MaxFileBytes {
			return fmt.Errorf("%s is %d bytes, above the %d byte limit", rel, info.Size(), limits.MaxFileBytes)
		}
		relPaths = append(relPaths, rel)
		if len(relPaths) > limits.MaxFiles {
			return fmt.Errorf("more than %d Markdown files under %s", limits.MaxFiles, root)
		}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("scan %s: %w", root, walkErr)
	}
	if len(relPaths) == 0 {
		return nil, fmt.Errorf("no Markdown files found under %s", root)
	}
	sort.Strings(relPaths)
	return relPaths, nil
}

func classify(relPath string) domain.DocumentKind {
	segments := strings.Split(relPath, "/")
	switch {
	case strings.EqualFold(path.Base(relPath), "SKILL.md") || containsSegment(segments, "skills"):
		return domain.KindSkill
	case containsSegment(segments, "workflows"):
		return domain.KindWorkflow
	case len(segments) == 1:
		return domain.KindCore
	default:
		return domain.KindOther
	}
}

func containsSegment(segments []string, name string) bool {
	for _, segment := range segments[:len(segments)-1] {
		if strings.EqualFold(segment, name) {
			return true
		}
	}
	return false
}

func contentHash(source []byte) string {
	sum := sha256.Sum256(source)
	return hex.EncodeToString(sum[:])
}
