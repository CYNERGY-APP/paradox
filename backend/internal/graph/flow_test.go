package graph

import (
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/ingest"
)

// exampleStructure scans examples/simple-agent and numbers it the way the store would.
func exampleStructure(t *testing.T) domain.Structure {
	t.Helper()
	parsed, err := ingest.Scan("../../../examples/simple-agent", ingest.Limits{MaxFileBytes: 1 << 20, MaxFiles: 100})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	var structure domain.Structure
	ids := map[string]int64{}
	for i, document := range parsed {
		document.Document.ID = int64(i + 1)
		ids[document.Document.Path] = document.Document.ID
		structure.Documents = append(structure.Documents, document.Document)
		for _, section := range document.Sections {
			section.Section.ID = int64(len(structure.Sections) + 1)
			section.Section.DocumentID = document.Document.ID
			structure.Sections = append(structure.Sections, section.Section)
		}
	}
	for _, document := range parsed {
		for _, link := range document.Links {
			structure.Links = append(structure.Links, domain.DocumentLink{
				SourceDocumentID: ids[document.Document.Path], TargetDocumentID: ids[link.TargetPath],
				Kind: link.Kind, Line: link.Line,
			})
		}
	}
	return structure
}

func flowByLabel(elements Elements) (map[string]map[string]any, map[string]map[string]any) {
	nodes := map[string]map[string]any{}
	labels := map[string]string{}
	for _, node := range elements.Nodes {
		nodes[node.Data["label"].(string)] = node.Data
		labels[node.Data["id"].(string)] = node.Data["label"].(string)
	}
	edges := map[string]map[string]any{}
	for _, edge := range elements.Edges {
		edges[labels[edge.Data["source"].(string)]+" -> "+labels[edge.Data["target"].(string)]] = edge.Data
	}
	return nodes, edges
}

func TestFlowViewOnExample(t *testing.T) {
	nodes, edges := flowByLabel(Build(ViewFlow, Input{Structure: exampleStructure(t)}))

	wantEdges := map[string]struct{ kind, text string }{
		"SOUL.md -> AGENTS.md": {"link", "Your roles and responsibilities are defined in AGENTS.md."},
		"AGENTS.md -> ORCHESTRATION.md": {"mention",
			"The orchestrator coordinates engagements as described in ORCHESTRATION.md."},
		"AGENTS.md -> skills/vpn-connect/SKILL.md": {"mention",
			"The scanner runs the vpn-connect skill before scanning private targets."},
		"ORCHESTRATION.md -> workflows/execution.md":  {"link", "Run phases as defined in the execution workflow."},
		"ORCHESTRATION.md -> skills/cleanup/SKILL.md": {"link", "Cleanup is handled by the cleanup skill."},
	}
	if len(edges) != len(wantEdges) {
		t.Errorf("got %d edges, want %d: %v", len(edges), len(wantEdges), edges)
	}
	for key, want := range wantEdges {
		got, ok := edges[key]
		if !ok {
			t.Errorf("missing edge %s", key)
			continue
		}
		if got["type"] != want.kind || got["text"] != want.text {
			t.Errorf("%s: got (%v, %q), want (%s, %q)", key, got["type"], got["text"], want.kind, want.text)
		}
	}

	for label, want := range map[string]struct{ entry, isolated bool }{
		"SOUL.md":                {entry: true},
		"HEARTBEAT.md":           {isolated: true},
		"AGENTS.md":              {},
		"workflows/execution.md": {},
	} {
		node := nodes[label]
		if node["entry"] != want.entry || node["isolated"] != want.isolated {
			t.Errorf("%s: entry=%v isolated=%v, want entry=%v isolated=%v",
				label, node["entry"], node["isolated"], want.entry, want.isolated)
		}
	}
}

func TestFindReference(t *testing.T) {
	lines := func(text ...string) map[int]string {
		indexed := map[int]string{}
		for i, line := range text {
			indexed[i+1] = line
		}
		return indexed
	}
	tests := []struct {
		name  string
		lines map[int]string
		line  int
		want  reference
	}{
		{"ordered list item gives the step",
			lines("# Steps", "1. Prepare.", "2. Run the **scan** with [scanner](skills/scan/SKILL.md)", "   on every host."),
			3, reference{text: "Run the scan with scanner on every host.", step: 2}},
		{"picks the sentence that names the target",
			lines("First do this. Then call [B](B.md). Finally stop."),
			1, reference{text: "Then call B."}},
		{"heading stays on its own",
			lines("Intro text.", "## See [B](B.md)", "Body."),
			2, reference{text: "See B"}},
		{"bullet list items are separate paragraphs",
			lines("- Retry until done.", "- Clean up with `cleanup`."),
			2, reference{text: "Clean up with cleanup."}},
		{"unknown line", lines("Text."), 5, reference{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := findReference(test.lines, test.line, []string{"B.md", "SKILL.md", "scan", "cleanup"})
			if got != test.want {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestFlowViewExternalReferences(t *testing.T) {
	structure := domain.Structure{
		Documents: []domain.Document{{ID: 1, Path: "SOUL.md", Kind: domain.KindCore}, {ID: 2, Path: "TRINITY.md", Kind: domain.KindCore}},
		Sections: []domain.Section{
			{ID: 1, DocumentID: 1, LineStart: 1, Content: "# Soul\nFollow `skills-external/phase-skills/vpn-connect/SKILL.md` verbatim."},
			{ID: 2, DocumentID: 2, LineStart: 1, Content: "# Trinity\n| `vpn-connect` | `$WORKSPACE/phase-skills/vpn-connect/SKILL.md` |"},
		},
		External: []domain.ExternalReference{
			{SourceDocumentID: 1, Key: "skill:vpn-connect", Name: "vpn-connect", Kind: domain.KindSkill,
				Path: "skills-external/phase-skills/vpn-connect/SKILL.md", Line: 2},
			{SourceDocumentID: 2, Key: "skill:vpn-connect", Name: "vpn-connect", Kind: domain.KindSkill,
				Path: "$WORKSPACE/phase-skills/vpn-connect/SKILL.md", Line: 2},
		},
	}
	elements := Build(ViewFlow, Input{Structure: structure})

	var external []Element
	for _, node := range elements.Nodes {
		if node.Data["type"] == NodeExternal {
			external = append(external, node)
		} else if node.Data["isolated"] == true {
			t.Errorf("%v refers to a skill, so it is not isolated", node.Data["label"])
		}
	}
	if len(external) != 1 || external[0].Data["id"] != "ext:skill:vpn-connect" || len(external[0].Data["paths"].([]string)) != 2 {
		t.Fatalf("want one vpn-connect node with both paths, got %+v", external)
	}
	if len(elements.Edges) != 2 {
		t.Fatalf("want an edge from each file, got %+v", elements.Edges)
	}
	if text := elements.Edges[0].Data["text"]; text != "Follow skills-external/phase-skills/vpn-connect/SKILL.md verbatim." {
		t.Errorf("edge sentence: %q", text)
	}
}
