package ingest

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const skillFileName = "SKILL.md"

// directoryIndexFiles are tried when a link points at a folder instead of a file.
var directoryIndexFiles = []string{skillFileName}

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
	skills := skillPaths(files)
	documents := make([]domain.ParsedDocument, 0, len(files))
	for _, file := range files {
		links := markdownLinks(file, known)
		links = append(links, mentions(file, targets, linkedPaths(links))...)
		document := file.doc
		document.Links, document.External = withExternalReferences(file, known, skills, links)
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

// destinationPath turns a link destination into a project-relative path. In-page anchors are not
// paths, and a colon means a URL scheme (http:, mailto:) or a drive letter; neither is a project file.
func destinationPath(sourcePath, destination string) (string, bool) {
	dest := strings.TrimSpace(destination)
	if dest == "" || strings.HasPrefix(dest, "#") || strings.Contains(dest, ":") {
		return "", false
	}
	if cut := strings.IndexAny(dest, "#?"); cut >= 0 {
		dest = dest[:cut]
	}
	if unescaped, err := url.PathUnescape(dest); err == nil {
		dest = unescaped
	}
	if strings.HasPrefix(dest, "/") {
		return path.Clean(strings.TrimPrefix(dest, "/")), true
	}
	return path.Clean(path.Join(path.Dir(sourcePath), dest)), true
}

func resolveDestination(sourcePath, destination string, known map[string]bool) (string, bool) {
	candidate, ok := destinationPath(sourcePath, destination)
	if !ok {
		return "", false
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
// (e.g. "HEARTBEAT.md") and skill names. See skillPatterns for how a skill is recognised.
func mentionTargets(files []parsedFile) []mentionTarget {
	baseNameCounts := map[string]int{}
	for _, file := range files {
		baseNameCounts[path.Base(file.doc.Document.Path)]++
	}
	var targets []mentionTarget
	for _, file := range files {
		docPath := file.doc.Document.Path
		var alternatives []string
		// Every skill is a SKILL.md, so that name says nothing about which skill is meant.
		if baseName := path.Base(docPath); baseNameCounts[baseName] == 1 && !strings.EqualFold(baseName, skillFileName) {
			alternatives = append(alternatives, `(?:^|[^\w.-])`+regexp.QuoteMeta(baseName)+`\b`)
		}
		if file.doc.Document.Kind == domain.KindSkill {
			for _, name := range skillNames(file.doc.Document) {
				alternatives = append(alternatives, skillPatterns(name)...)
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

// skillNames are the names a skill goes by: its folder and the name in its front matter.
func skillNames(document domain.Document) []string {
	var names []string
	if folder := path.Base(path.Dir(document.Path)); folder != "." && !strings.EqualFold(folder, "skills") {
		names = append(names, folder)
	}
	if declared := strings.TrimSpace(document.Metadata["name"]); declared != "" && !slices.Contains(names, declared) {
		names = append(names, declared)
	}
	return names
}

// skillPatterns recognise a skill written as `name`, "name skill", "skill name" or "skills/name".
// A name with a hyphen or underscore, such as web-app-recon, is distinctive enough to count on its
// own; a single word such as "cleanup" also appears in ordinary prose, so it needs one of the cues.
func skillPatterns(name string) []string {
	quoted := regexp.QuoteMeta(name)
	patterns := []string{
		"`" + quoted + "`",
		`(?i:\b` + quoted + `\s+skill\b)`,
		`(?i:\bskills?:?\s+` + quoted + `\b)`,
		`(?i:\bskills/` + quoted + `\b)`,
	}
	if strings.ContainsAny(name, "-_") {
		patterns = append(patterns, `(?i:(?:^|[^\w-])`+quoted+`(?:$|[^\w-]))`)
	}
	return patterns
}

func mentions(file parsedFile, targets []mentionTarget, alreadyLinked map[string]bool) []domain.ParsedLink {
	var links []domain.ParsedLink
	for _, target := range targets {
		if target.path == file.doc.Document.Path || alreadyLinked[target.path] {
			continue
		}
		if line := firstMatchingLine(file.sourceLines, target.pattern); line > 0 {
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

// skillFilePattern finds a skill file path written anywhere in the text, including code spans and
// paths under a variable such as $WORKSPACE/phase-skills/vpn-connect/SKILL.md. Group 1 is the
// skill's folder name.
var skillFilePattern = regexp.MustCompile(`(?:[\w.$~{}@-]+/)*([\w.-]+)/SKILL\.md\b`)

const (
	externalSkillPrefix = "skill:"
	externalFilePrefix  = "file:"
	markdownExtension   = ".md"
)

// skillPaths maps every name a project skill goes by, in lower case, to its file.
func skillPaths(files []parsedFile) map[string]string {
	paths := map[string]string{}
	for _, file := range files {
		if file.doc.Document.Kind != domain.KindSkill {
			continue
		}
		for _, name := range skillNames(file.doc.Document) {
			paths[strings.ToLower(name)] = file.doc.Document.Path
		}
	}
	return paths
}

// withExternalReferences adds the references a file makes to skills and Markdown files that are
// not where it says. A skill path whose skill is in the project becomes a mention of that skill;
// anything else is kept as an external reference, once per missing file.
func withExternalReferences(file parsedFile, known map[string]bool, skills map[string]string,
	links []domain.ParsedLink) ([]domain.ParsedLink, []domain.ParsedExternalReference) {
	source := file.doc.Document.Path
	linked := linkedPaths(links)
	seen := map[string]bool{}
	var external []domain.ParsedExternalReference
	add := func(reference domain.ParsedExternalReference) {
		if !seen[reference.Key] {
			seen[reference.Key] = true
			external = append(external, reference)
		}
	}
	addSkill := func(name, written string, line int) {
		if target, ok := skills[strings.ToLower(name)]; ok {
			if target != source && !linked[target] {
				linked[target] = true
				links = append(links, domain.ParsedLink{TargetPath: target, Kind: domain.LinkMention, Line: line})
			}
			return
		}
		add(domain.ParsedExternalReference{Key: externalSkillPrefix + name, Name: name, Kind: domain.KindSkill, Path: written, Line: line})
	}
	for _, raw := range file.rawLinks {
		if _, ok := resolveDestination(source, raw.destination, known); ok {
			continue
		}
		target, ok := destinationPath(source, raw.destination)
		if !ok || !strings.EqualFold(path.Ext(target), markdownExtension) {
			continue
		}
		if strings.EqualFold(path.Base(target), skillFileName) && path.Dir(target) != "." {
			addSkill(path.Base(path.Dir(target)), raw.destination, raw.line)
			continue
		}
		add(domain.ParsedExternalReference{Key: externalFilePrefix + target, Name: path.Base(target), Kind: classify(target),
			Path: raw.destination, Line: raw.line})
	}
	for index, text := range file.sourceLines {
		for _, match := range skillFilePattern.FindAllStringSubmatch(text, -1) {
			if !known[path.Clean(match[0])] {
				addSkill(match[1], match[0], index+1)
			}
		}
	}
	return links, external
}
