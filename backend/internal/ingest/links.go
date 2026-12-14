package ingest

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

// directoryIndexFiles are tried when a link points at a folder instead of a file.
var directoryIndexFiles = []string{"SKILL.md"}

type mentionTarget struct {
	path    string
	pattern *regexp.Regexp
}

func resolveLinks(files []parsedFile) []domain.ParsedDocument {
	known := make(map[string]bool, len(files))
	for _, file := range files {
		known[file.doc.Document.Path] = true
	}
	targets := mentionTargets(files)
	documents := make([]domain.ParsedDocument, 0, len(files))
	for _, file := range files {
		links := markdownLinks(file, known)
		links = append(links, mentions(file, targets, linkedPaths(links))...)
		document := file.doc
		document.Links = links
		documents = append(documents, document)
	}
	return documents
}

func markdownLinks(file parsedFile, known map[string]bool) []domain.ParsedLink {
	source := file.doc.Document.Path
	seen := map[string]bool{}
	var links []domain.ParsedLink
	for _, raw := range file.rawLinks {
		target, ok := resolveDestination(source, raw.destination, known)
		if !ok || target == source || seen[target] {
			continue
		}
		seen[target] = true
		links = append(links, domain.ParsedLink{TargetPath: target, Kind: domain.LinkMarkdown, Line: raw.line})
	}
	return links
}

func resolveDestination(sourcePath, destination string, known map[string]bool) (string, bool) {
	dest := strings.TrimSpace(destination)
	// A colon means a URL scheme (http:, mailto:) or a drive letter; neither is a project file.
	if dest == "" || strings.HasPrefix(dest, "#") || strings.Contains(dest, ":") {
		return "", false
	}
	if cut := strings.IndexAny(dest, "#?"); cut >= 0 {
		dest = dest[:cut]
	}
	if unescaped, err := url.PathUnescape(dest); err == nil {
		dest = unescaped
	}
	candidate := path.Clean(path.Join(path.Dir(sourcePath), dest))
	if strings.HasPrefix(dest, "/") {
		candidate = path.Clean(strings.TrimPrefix(dest, "/"))
	}
	options := []string{candidate}
	for _, index := range directoryIndexFiles {
		options = append(options, path.Join(candidate, index))
	}
	for _, option := range options {
		if known[option] {
			return option, true
		}
	}
	return "", false
}

// mentionTargets builds patterns for plain-text references: unique file names
// (e.g. "HEARTBEAT.md") and skill folder names written as `name` or "name skill".
func mentionTargets(files []parsedFile) []mentionTarget {
	baseNameCounts := map[string]int{}
	for _, file := range files {
		baseNameCounts[path.Base(file.doc.Document.Path)]++
	}
	var targets []mentionTarget
	for _, file := range files {
		docPath := file.doc.Document.Path
		var alternatives []string
		if baseName := path.Base(docPath); baseNameCounts[baseName] == 1 {
			alternatives = append(alternatives, `(?:^|[^\w.-])`+regexp.QuoteMeta(baseName)+`\b`)
		}
		if file.doc.Document.Kind == domain.KindSkill {
			if skillName := path.Base(path.Dir(docPath)); skillName != "." && !strings.EqualFold(skillName, "skills") {
				quoted := regexp.QuoteMeta(skillName)
				alternatives = append(alternatives, "`"+quoted+"`", `(?i:\b`+quoted+`\s+skill\b)`)
			}
		}
		if len(alternatives) == 0 {
			continue
		}
		targets = append(targets, mentionTarget{
			path:    docPath,
			pattern: regexp.MustCompile(strings.Join(alternatives, "|")),
		})
	}
	return targets
}

func mentions(file parsedFile, targets []mentionTarget, alreadyLinked map[string]bool) []domain.ParsedLink {
	var links []domain.ParsedLink
	for _, target := range targets {
		if target.path == file.doc.Document.Path || alreadyLinked[target.path] {
			continue
		}
		if line := firstMatchingLine(file.lines, target.pattern); line > 0 {
			links = append(links, domain.ParsedLink{TargetPath: target.path, Kind: domain.LinkMention, Line: line})
		}
	}
	return links
}

func firstMatchingLine(lines []string, pattern *regexp.Regexp) int {
	for i, line := range lines {
		if pattern.MatchString(line) {
			return i + 1
		}
	}
	return 0
}

func linkedPaths(links []domain.ParsedLink) map[string]bool {
	paths := make(map[string]bool, len(links))
	for _, link := range links {
		paths[link.TargetPath] = true
	}
	return paths
}
