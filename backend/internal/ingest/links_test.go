package ingest

import (
	"testing"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
)

func TestSkillMentions(t *testing.T) {
	skill := func(folder, frontMatterName string) parsedFile {
		source := "# Skill\nDoes things.\n"
		if frontMatterName != "" {
			source = "---\nname: " + frontMatterName + "\n---\n" + source
		}
		return parseFile("skills/"+folder+"/SKILL.md", []byte(source))
	}
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"backticks", "Run `cleanup` at the end.", true},
		{"name then skill", "Use the cleanup skill.", true},
		{"skill then name", "Load skill cleanup first.", true},
		{"skills path", "See skills/cleanup for details.", true},
		{"single word in prose", "Do a cleanup when done.", false},
		{"hyphenated name in prose", "Then run web-recon on the target.", true},
		{"hyphenated name inside a longer word", "Then run web-recon-v2 on the target.", false},
		{"front matter name", "Then run recon-pro on the target.", true},
		{"front matter list", "---\nskills: [web-recon]\n---\n# Agent\n", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agent := parseFile("AGENT.md", []byte(test.text+"\n"))
			files := []parsedFile{agent, skill("cleanup", ""), skill("web-recon", ""), skill("recon", "recon-pro")}
			documents := resolveLinks(files)
			got := len(documents[0].Links) > 0
			if got != test.want {
				t.Errorf("%q: mentioned=%v, want %v (links %+v)", test.text, got, test.want, documents[0].Links)
			}
		})
	}
}

func TestExternalReferences(t *testing.T) {
	agent := parseFile("WEB_APP_PT_TRINITY.md", []byte(
		"# Trinity\n"+
			"| `recon-subdomains` | `$WORKSPACE/phase-skills/recon-subdomains/SKILL.md` |\n"+
			"Follow `skills-external/phase-skills/recon-subdomains/SKILL.md` verbatim.\n"+
			"Health: `$WORKSPACE/skills/builtin-healthcheck/SKILL.md`.\n"+
			"See [the deploy notes](../ops/DEPLOY.md) and [the site](https://example.com/a.md).\n"))
	local := parseFile("skills/builtin-healthcheck/SKILL.md", []byte("# Healthcheck\n"))
	document := resolveLinks([]parsedFile{agent, local})[0]

	if len(document.External) != 2 {
		t.Fatalf("got %d external references, want 2: %+v", len(document.External), document.External)
	}
	byKey := map[string]domain.ParsedExternalReference{}
	for _, reference := range document.External {
		byKey[reference.Key] = reference
	}
	skill, file := byKey["skill:recon-subdomains"], byKey["file:../ops/DEPLOY.md"]
	if skill.Key != "skill:recon-subdomains" || skill.Kind != "skill" || skill.Line != 2 ||
		skill.Path != "$WORKSPACE/phase-skills/recon-subdomains/SKILL.md" {
		t.Errorf("skill reference: %+v", skill)
	}
	if file.Key != "file:../ops/DEPLOY.md" || file.Name != "DEPLOY.md" || file.Line != 5 {
		t.Errorf("file reference: %+v", file)
	}
	if len(document.Links) != 1 || document.Links[0].TargetPath != "skills/builtin-healthcheck/SKILL.md" ||
		document.Links[0].Line != 4 {
		t.Errorf("a skill path to a skill in the project should link to it: %+v", document.Links)
	}
}
