// Package graph converts an analysis snapshot into Cytoscape.js elements. Build is pure:
// the same input always yields the same, deterministically ordered output.
package graph

import (
	"fmt"
	"sort"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

type View string

const (
	// ViewStructure shows documents, their heading sections and cross-document links.
	ViewStructure View = "structure"
	// ViewDirectives shows directives grouped by document, connected through shared terms.
	ViewDirectives View = "directives"
	// ViewFlow shows which file refers to which, labelled with the sentence that refers.
	ViewFlow View = "flow"
)

const (
	NodeDocument  = "document"
	NodeSection   = "section"
	NodeDirective = "directive"
	NodeAction    = "action"
	NodePredicate = "predicate"

	EdgeContains  = "contains"
	EdgePerforms  = "performs"
	EdgeCondition = "when"
	EdgeException = "unless"
)

// Element is one Cytoscape node or edge.
type Element struct {
	Data    map[string]any `json:"data"`
	Classes string         `json:"classes,omitempty"`
}

type Elements struct {
	Nodes []Element `json:"nodes"`
	Edges []Element `json:"edges"`
}

type Input struct {
	Structure  domain.Structure
	Directives []domain.Directive
}

// ParseView validates a view name, defaulting to the structure view.
func ParseView(raw string) (View, error) {
	switch View(raw) {
	case "", ViewStructure:
		return ViewStructure, nil
	case ViewDirectives:
		return ViewDirectives, nil
	case ViewFlow:
		return ViewFlow, nil
	default:
		return "", domain.NewValidationError(fmt.Sprintf("unknown graph view %q", raw))
	}
}

func Build(view View, input Input) Elements {
	switch view {
	case ViewDirectives:
		return buildDirectiveView(input)
	case ViewFlow:
		return buildFlowView(input.Structure)
	default:
		return buildStructureView(input.Structure)
	}
}

func buildStructureView(structure domain.Structure) Elements {
	elements := Elements{Nodes: []Element{}, Edges: []Element{}}
	for _, document := range structure.Documents {
		elements.Nodes = append(elements.Nodes, documentNode(document))
	}
	for _, section := range structure.Sections {
		elements.Nodes = append(elements.Nodes, Element{Data: map[string]any{
			"id":          sectionID(section.ID),
			"type":        NodeSection,
			"label":       section.Heading,
			"level":       section.Level,
			"document_id": section.DocumentID,
			"line_start":  section.LineStart,
			"line_end":    section.LineEnd,
			"error":       section.ExtractionError,
		}})
		parent := documentID(section.DocumentID)
		if section.ParentID != nil {
			parent = sectionID(*section.ParentID)
		}
		elements.Edges = append(elements.Edges, edge(parent, sectionID(section.ID), EdgeContains, nil))
	}
	for _, link := range structure.Links {
		elements.Edges = append(elements.Edges, edge(documentID(link.SourceDocumentID), documentID(link.TargetDocumentID),
			string(link.Kind), map[string]any{"line": link.Line}))
	}
	return elements
}

func buildDirectiveView(input Input) Elements {
	elements := Elements{Nodes: []Element{}, Edges: []Element{}}
	for _, document := range input.Structure.Documents {
		elements.Nodes = append(elements.Nodes, documentNode(document))
	}
	terms := newTermIndex()
	for _, directive := range input.Directives {
		id := directiveID(directive.ID)
		elements.Nodes = append(elements.Nodes, directiveNode(directive))
		elements.Edges = append(elements.Edges,
			edge(id, terms.node(NodeAction, directive.Action), EdgePerforms, map[string]any{"modality": directive.Modality}))
		for _, condition := range directive.Conditions {
			elements.Edges = append(elements.Edges,
				edge(id, terms.node(NodePredicate, condition.Predicate), EdgeCondition, map[string]any{"negated": condition.Negated}))
		}
		for _, exception := range directive.Exceptions {
			elements.Edges = append(elements.Edges,
				edge(id, terms.node(NodePredicate, exception.Predicate), EdgeException, map[string]any{"negated": exception.Negated}))
		}
		for _, constraint := range directive.Temporal {
			if constraint.Reference == "" {
				continue
			}
			elements.Edges = append(elements.Edges,
				edge(id, terms.node(NodeAction, constraint.Reference), string(constraint.Relation), nil))
		}
	}
	elements.Nodes = append(elements.Nodes, terms.elements()...)
	return elements
}

func documentNode(document domain.Document) Element {
	return Element{Data: map[string]any{
		"id":       documentID(document.ID),
		"type":     NodeDocument,
		"label":    document.Path,
		"kind":     document.Kind,
		"title":    document.Title,
		"metadata": document.Metadata,
	}, Classes: string(document.Kind)}
}

func directiveNode(directive domain.Directive) Element {
	return Element{Data: map[string]any{
		"id":             directiveID(directive.ID),
		"type":           NodeDirective,
		"parent":         documentID(directive.DocumentID),
		"label":          directive.Action,
		"directive_id":   directive.ID,
		"document_id":    directive.DocumentID,
		"document_path":  directive.DocumentPath,
		"modality":       directive.Modality,
		"actor":          directive.Actor,
		"action":         directive.Action,
		"quote":          directive.Quote,
		"quote_verified": directive.QuoteVerified,
		"line_start":     directive.LineStart,
		"line_end":       directive.LineEnd,
		"conditions":     directive.Conditions,
		"exceptions":     directive.Exceptions,
		"temporal":       directive.Temporal,
		"scope":          directive.Scope,
		"priority":       directive.Priority,
		"confidence":     directive.Confidence,
	}, Classes: strings.ToLower(string(directive.Modality))}
}

func edge(source, target, kind string, extra map[string]any) Element {
	data := map[string]any{
		"id":     fmt.Sprintf("%s|%s|%s", kind, source, target),
		"source": source,
		"target": target,
		"type":   kind,
	}
	for key, value := range extra {
		data[key] = value
	}
	return Element{Data: data, Classes: kind}
}

// termIndex deduplicates shared action and predicate nodes and counts their references.
type termIndex struct {
	counts map[string]int
	kinds  map[string]string
	names  map[string]string
}

func newTermIndex() *termIndex {
	return &termIndex{counts: map[string]int{}, kinds: map[string]string{}, names: map[string]string{}}
}

func (t *termIndex) node(kind, name string) string {
	id := fmt.Sprintf("term:%s:%s", kind, name)
	t.counts[id]++
	t.kinds[id] = kind
	t.names[id] = name
	return id
}

func (t *termIndex) elements() []Element {
	ids := make([]string, 0, len(t.counts))
	for id := range t.counts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	elements := make([]Element, 0, len(ids))
	for _, id := range ids {
		elements = append(elements, Element{Data: map[string]any{
			"id":         id,
			"type":       t.kinds[id],
			"label":      t.names[id],
			"references": t.counts[id],
		}, Classes: t.kinds[id]})
	}
	return elements
}

func documentID(id int64) string  { return fmt.Sprintf("doc:%d", id) }
func sectionID(id int64) string   { return fmt.Sprintf("sec:%d", id) }
func directiveID(id int64) string { return fmt.Sprintf("dir:%d", id) }
