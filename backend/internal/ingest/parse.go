package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const (
	preambleHeading      = "Preamble"
	frontMatterDelimiter = "---"
	frontMatterEnd       = "..."
)

var markdownParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

type parsedFile struct {
	doc      domain.ParsedDocument
	rawLinks []rawLink
	// sourceLines includes front matter, where agents often list the skills they use.
	sourceLines []string
}

type rawLink struct {
	destination string
	line        int
}

type heading struct {
	level int
	text  string
	line  int
}

func parseFile(relPath string, source []byte) parsedFile {
	normalized := bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
	metadata, body := splitFrontMatter(normalized)
	lines := splitLines(body)
	index := newLineIndex(body)
	root := markdownParser.Parse(text.NewReader(body))
	headings := collectHeadings(root, body, index)
	document := domain.Document{
		Path:        relPath,
		Kind:        classify(relPath),
		Title:       documentTitle(relPath, metadata, headings),
		ContentHash: contentHash(source),
		LineCount:   len(lines),
		Metadata:    metadata,
		Content:     string(normalized),
	}
	return parsedFile{
		doc:         domain.ParsedDocument{Document: document, Sections: buildSections(lines, headings)},
		rawLinks:    collectLinks(root, index),
		sourceLines: strings.Split(string(normalized), "\n"),
	}
}

// splitFrontMatter extracts YAML front matter and blanks its lines so that
// line numbers in the remaining body still match the original file.
func splitFrontMatter(source []byte) (map[string]string, []byte) {
	metadata := map[string]string{}
	lines := strings.Split(string(source), "\n")
	if strings.TrimSpace(lines[0]) != frontMatterDelimiter {
		return metadata, source
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == frontMatterDelimiter || trimmed == frontMatterEnd {
			end = i
			break
		}
	}
	if end < 0 {
		return metadata, source
	}
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &raw); err != nil {
		metadata["frontmatter_error"] = err.Error()
	}
	for key, value := range raw {
		metadata[key] = metadataValue(value)
	}
	for i := 0; i <= end; i++ {
		lines[i] = ""
	}
	return metadata, []byte(strings.Join(lines, "\n"))
}

func metadataValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	case bool, int, int64, float64:
		return fmt.Sprint(typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(encoded)
	}
}

func splitLines(body []byte) []string {
	lines := strings.Split(string(body), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type lineIndex []int

func newLineIndex(body []byte) lineIndex {
	starts := lineIndex{0}
	for offset, char := range body {
		if char == '\n' {
			starts = append(starts, offset+1)
		}
	}
	return starts
}

// lineAt returns the 1-based line containing offset, or 0 when offset is unknown.
func (index lineIndex) lineAt(offset int) int {
	if offset < 0 {
		return 0
	}
	return sort.Search(len(index), func(i int) bool { return index[i] > offset })
}

func collectHeadings(root ast.Node, body []byte, index lineIndex) []heading {
	var headings []heading
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		headingNode, ok := node.(*ast.Heading)
		if !ok {
			continue
		}
		line := index.lineAt(nodeOffset(headingNode))
		if line == 0 {
			continue
		}
		headings = append(headings, heading{
			level: headingNode.Level,
			text:  strings.TrimSpace(inlineText(headingNode, body)),
			line:  line,
		})
	}
	return headings
}

func collectLinks(root ast.Node, index lineIndex) []rawLink {
	var links []rawLink
	visit(root, func(node ast.Node) {
		if link, ok := node.(*ast.Link); ok {
			links = append(links, rawLink{destination: string(link.Destination), line: index.lineAt(offsetWithFallback(link))})
		}
	})
	return links
}

func inlineText(node ast.Node, source []byte) string {
	var builder strings.Builder
	visit(node, func(child ast.Node) {
		switch typed := child.(type) {
		case *ast.Text:
			builder.Write(typed.Segment.Value(source))
			if typed.SoftLineBreak() {
				builder.WriteByte(' ')
			}
		case *ast.String:
			builder.Write(typed.Value)
		}
	})
	return builder.String()
}

// visit calls fn for every node in pre-order. ast.Walk only returns errors produced by
// the callback, and this callback never fails, so its error result carries no information.
func visit(root ast.Node, fn func(ast.Node)) {
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			fn(node)
		}
		return ast.WalkContinue, nil
	})
}

func nodeOffset(node ast.Node) int {
	if position := node.Pos(); position >= 0 {
		return position
	}
	if node.Type() == ast.TypeBlock && node.Lines().Len() > 0 {
		return node.Lines().At(0).Start
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		if offset := nodeOffset(child); offset >= 0 {
			return offset
		}
	}
	return -1
}

func offsetWithFallback(node ast.Node) int {
	for current := node; current != nil; current = current.Parent() {
		if offset := nodeOffset(current); offset >= 0 {
			return offset
		}
	}
	return -1
}

func documentTitle(relPath string, metadata map[string]string, headings []heading) string {
	for _, key := range []string{"name", "title"} {
		if value := strings.TrimSpace(metadata[key]); value != "" {
			return value
		}
	}
	for _, h := range headings {
		if h.level == 1 && h.text != "" {
			return h.text
		}
	}
	return strings.TrimSuffix(path.Base(relPath), path.Ext(relPath))
}

// buildSections splits a document at every top-level heading. Each section owns the
// lines up to the next heading, and nests under the closest preceding shallower heading.
func buildSections(lines []string, headings []heading) []domain.ParsedSection {
	total := len(lines)
	firstHeadingLine := total + 1
	if len(headings) > 0 {
		firstHeadingLine = headings[0].line
	}
	var sections []domain.ParsedSection
	if hasText(lines, 1, firstHeadingLine-1) {
		sections = append(sections, newSection(preambleHeading, 0, 1, firstHeadingLine-1, lines, -1))
	}
	type openHeading struct{ level, index int }
	var stack []openHeading
	for i, h := range headings {
		end := total
		if i+1 < len(headings) {
			end = headings[i+1].line - 1
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= h.level {
			stack = stack[:len(stack)-1]
		}
		parent := -1
		if len(stack) > 0 {
			parent = stack[len(stack)-1].index
		}
		sections = append(sections, newSection(h.text, h.level, h.line, end, lines, parent))
		stack = append(stack, openHeading{level: h.level, index: len(sections) - 1})
	}
	return sections
}

func newSection(headingText string, level, from, to int, lines []string, parent int) domain.ParsedSection {
	if to < from {
		to = from
	}
	return domain.ParsedSection{
		Section: domain.Section{
			Heading:   headingText,
			Level:     level,
			LineStart: from,
			LineEnd:   to,
			Content:   strings.Join(lineRange(lines, from, to), "\n"),
		},
		ParentIndex: parent,
	}
}

// lineRange returns lines from..to (1-based, inclusive), clamped to the slice bounds.
func lineRange(lines []string, from, to int) []string {
	if from < 1 {
		from = 1
	}
	if to > len(lines) {
		to = len(lines)
	}
	if from > to {
		return nil
	}
	return lines[from-1 : to]
}

func hasText(lines []string, from, to int) bool {
	for _, line := range lineRange(lines, from, to) {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}
