package graph

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

const (
	// maxReferenceRunes bounds the sentence stored on a flow edge.
	maxReferenceRunes = 240
	// NodeExternal is a file that is referred to but not in the project.
	NodeExternal     = "external"
	EdgeExternal     = "external"
	externalIDPrefix = "ext:"
)

var (
	// A list item starts a new paragraph; the number of an ordered item is the step.
	listItemPattern      = regexp.MustCompile(`^\s*(?:[-*+]|(\d+)[.)])\s+`)
	headingLinePattern   = regexp.MustCompile(`^\s{0,3}#{1,6}(?:\s|$)`)
	headingMarkerPattern = regexp.MustCompile(`^#{1,6}\s*`)
	markdownLinkPattern  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	sentenceEndPattern   = regexp.MustCompile(`[.!?]["')\]]*\s+`)
	emphasisPattern      = regexp.MustCompile("\\*\\*|__|`")
	whitespacePattern    = regexp.MustCompile(`\s+`)
)

// reference is the text around one link: the sentence that contains it and, when it sits in an
// ordered list item, that item's number.
type reference struct {
	text string
	step int
}

// buildFlowView draws one node per file and one directed edge per reference, from the file that
// refers to the file it refers to. Edges carry the sentence that makes the reference. A file
// that nothing refers to but that refers to others is an entry point; one with no references
// either way is isolated. A file referred to but missing from the project, such as a skill
// copied in at deploy time, is one external node however many files refer to it.
func buildFlowView(structure domain.Structure) Elements {
	elements := Elements{Nodes: []Element{}, Edges: []Element{}}
	incoming := map[int64]int{}
	outgoing := map[int64]int{}
	for _, link := range structure.Links {
		outgoing[link.SourceDocumentID]++
		incoming[link.TargetDocumentID]++
	}
	for _, reference := range structure.External {
		outgoing[reference.SourceDocumentID]++
	}
	documents := make(map[int64]domain.Document, len(structure.Documents))
	for _, document := range structure.Documents {
		documents[document.ID] = document
		entry := incoming[document.ID] == 0 && outgoing[document.ID] > 0
		isolated := incoming[document.ID] == 0 && outgoing[document.ID] == 0
		node := documentNode(document)
		node.Data["entry"] = entry
		node.Data["isolated"] = isolated
		node.Data["references_out"] = outgoing[document.ID]
		node.Data["references_in"] = incoming[document.ID]
		if entry {
			node.Classes += " entry"
		}
		if isolated {
			node.Classes += " isolated"
		}
		elements.Nodes = append(elements.Nodes, node)
	}
	lines := documentLines(structure.Sections)
	for _, link := range structure.Links {
		found := findReference(lines[link.SourceDocumentID], link.Line, referenceNames(documents[link.TargetDocumentID]))
		extra := map[string]any{"line": link.Line, "text": found.text}
		if found.step > 0 {
			extra["step"] = found.step
		}
		elements.Edges = append(elements.Edges, edge(documentID(link.SourceDocumentID), documentID(link.TargetDocumentID),
			string(link.Kind), extra))
	}
	elements.Nodes = append(elements.Nodes, externalNodes(structure.External)...)
	for _, reference := range structure.External {
		found := findReference(lines[reference.SourceDocumentID], reference.Line, []string{reference.Name})
		elements.Edges = append(elements.Edges, edge(documentID(reference.SourceDocumentID), externalID(reference.Key),
			EdgeExternal, map[string]any{"line": reference.Line, "text": found.text, "path": reference.Path}))
	}
	return elements
}

// externalNodes returns one node per missing file, in the order first referred to, with every
// path it was written as.
func externalNodes(references []domain.ExternalReference) []Element {
	var nodes []Element
	paths := map[string][]string{}
	for _, reference := range references {
		if _, seen := paths[reference.Key]; !seen {
			nodes = append(nodes, Element{Data: map[string]any{
				"id":    externalID(reference.Key),
				"type":  NodeExternal,
				"label": reference.Name,
				"kind":  reference.Kind,
			}, Classes: "external " + string(reference.Kind)})
		}
		if !slices.Contains(paths[reference.Key], reference.Path) {
			paths[reference.Key] = append(paths[reference.Key], reference.Path)
		}
	}
	for _, node := range nodes {
		key := strings.TrimPrefix(node.Data["id"].(string), externalIDPrefix)
		node.Data["paths"] = paths[key]
	}
	return nodes
}

func externalID(key string) string { return externalIDPrefix + key }

// documentLines indexes every document's text by absolute line number. Sections never overlap.
func documentLines(sections []domain.Section) map[int64]map[int]string {
	byDocument := map[int64]map[int]string{}
	for _, section := range sections {
		lines := byDocument[section.DocumentID]
		if lines == nil {
			lines = map[int]string{}
			byDocument[section.DocumentID] = lines
		}
		for offset, text := range strings.Split(section.Content, "\n") {
			lines[section.LineStart+offset] = text
		}
	}
	return byDocument
}

// referenceNames are the strings that point at a file in prose: its base name and, for a skill,
// its folder name.
func referenceNames(document domain.Document) []string {
	names := []string{path.Base(document.Path)}
	if document.Kind == domain.KindSkill {
		if folder := path.Base(path.Dir(document.Path)); folder != "." {
			names = append(names, folder)
		}
	}
	return names
}

// findReference returns the sentence of the paragraph around line that names the target.
func findReference(lines map[int]string, line int, names []string) reference {
	if _, ok := lines[line]; !ok {
		return reference{}
	}
	first, last := paragraphBounds(lines, line)
	var raw strings.Builder
	position := 0
	for current := first; current <= last; current++ {
		text := strings.TrimSpace(lines[current])
		if current == first {
			text = headingMarkerPattern.ReplaceAllString(listItemPattern.ReplaceAllString(text, ""), "")
		}
		if raw.Len() > 0 {
			raw.WriteByte(' ')
		}
		if current == line {
			position = raw.Len() + nameOffset(text, names)
		}
		raw.WriteString(text)
	}
	return reference{text: cleanSentence(sentenceAt(raw.String(), position)), step: stepNumber(lines[first])}
}

// paragraphBounds widens line to its paragraph: neighbouring non-blank lines, stopping at
// headings, blank lines and the start of the next list item.
func paragraphBounds(lines map[int]string, line int) (int, int) {
	if headingLinePattern.MatchString(lines[line]) {
		return line, line
	}
	first := line
	for !listItemPattern.MatchString(lines[first]) && continues(lines, first-1) {
		first--
	}
	last := line
	for continues(lines, last+1) && !listItemPattern.MatchString(lines[last+1]) {
		last++
	}
	return first, last
}

func continues(lines map[int]string, line int) bool {
	text, ok := lines[line]
	return ok && strings.TrimSpace(text) != "" && !headingLinePattern.MatchString(text)
}

// nameOffset is where the first of names appears in text, or 0 when none does.
func nameOffset(text string, names []string) int {
	lower := strings.ToLower(text)
	best := -1
	for _, name := range names {
		if index := strings.Index(lower, strings.ToLower(name)); index >= 0 && (best < 0 || index < best) {
			best = index
		}
	}
	return max(best, 0)
}

func sentenceAt(text string, position int) string {
	start := 0
	for _, bounds := range sentenceEndPattern.FindAllStringIndex(text, -1) {
		if bounds[1] > position {
			return text[start : bounds[0]+1]
		}
		start = bounds[1]
	}
	return text[start:]
}

// cleanSentence keeps link text, drops emphasis markers and shortens long sentences.
func cleanSentence(sentence string) string {
	text := markdownLinkPattern.ReplaceAllString(sentence, "$1")
	text = emphasisPattern.ReplaceAllString(text, "")
	text = strings.TrimSpace(whitespacePattern.ReplaceAllString(text, " "))
	if utf8.RuneCountInString(text) <= maxReferenceRunes {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:maxReferenceRunes-1])) + "…"
}

func stepNumber(line string) int {
	match := listItemPattern.FindStringSubmatch(line)
	if match == nil || match[1] == "" {
		return 0
	}
	step, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return step
}
