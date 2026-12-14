package conflict

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/domain"
	"github.com/CYNERGY-APP/paradox/backend/internal/llm"
)

// maxJudgeDirectives bounds how many directives of one document go into a single judge call.
// Larger documents are split, and every chunk is paired with every chunk of the other document,
// so no pair of directives is skipped.
const maxJudgeDirectives = 120

// LLMJudge sends every pair of documents to a model, with all of their directives, and asks it
// to list each pair of directives that contradict each other. It does not prefilter pairs.
type LLMJudge struct {
	provider llm.Provider
}

func NewLLMJudge(provider llm.Provider) *LLMJudge {
	return &LLMJudge{provider: provider}
}

func (j *LLMJudge) Name() string {
	return j.provider.Name()
}

// Plan returns one job per pair of documents (and per chunk pair for large documents).
// Directives that state precedence are attached to every job as context.
func (j *LLMJudge) Plan(input Input) []Job {
	documents := groupByDocument(input.Directives)
	var precedence []domain.Directive
	for _, directive := range input.Directives {
		if directive.Priority != "" {
			precedence = append(precedence, directive)
		}
	}
	var jobs []Job
	for i, first := range documents {
		for _, second := range documents[i+1:] {
			firstChunks, secondChunks := slices.Collect(slices.Chunk(first, maxJudgeDirectives)),
				slices.Collect(slices.Chunk(second, maxJudgeDirectives))
			for x, a := range firstChunks {
				for y, b := range secondChunks {
					label := fmt.Sprintf("%s vs %s", first[0].DocumentPath, second[0].DocumentPath)
					if len(firstChunks) > 1 || len(secondChunks) > 1 {
						label += fmt.Sprintf(" (part %d/%d)", x*len(secondChunks)+y+1, len(firstChunks)*len(secondChunks))
					}
					jobs = append(jobs, Job{
						Label: label, First: a, Second: b, HeadingPaths: input.HeadingPaths,
						Context: excluding(precedence, first[0].DocumentID, second[0].DocumentID),
					})
				}
			}
		}
	}
	return jobs
}

func (j *LLMJudge) Check(ctx context.Context, job Job) ([]Finding, error) {
	prompt, labels := buildJudgePrompt(job)
	raw, err := j.provider.GenerateJSON(ctx, llm.Request{
		System:     judgeSystemPrompt,
		User:       prompt,
		SchemaName: judgeSchemaName,
		Schema:     judgeSchema,
	})
	if err != nil {
		return nil, fmt.Errorf("judge %s: %w", job.Label, err)
	}
	var output struct {
		Conflicts []judgeConflict `json:"conflicts"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, fmt.Errorf("decode judge output for %s: %w", job.Label, err)
	}
	findings := make([]Finding, 0, len(output.Conflicts))
	for _, conflict := range output.Conflicts {
		firstID, okFirst := labels[strings.ToUpper(strings.TrimSpace(conflict.First))]
		secondID, okSecond := labels[strings.ToUpper(strings.TrimSpace(conflict.Second))]
		if !okFirst || !okSecond {
			continue // Normalize would drop it anyway; skipping keeps unknown labels out of the IDs
		}
		findings = append(findings, Finding{
			FirstID: firstID, SecondID: secondID,
			Kind:        domain.ConflictKind(strings.ToLower(strings.TrimSpace(conflict.Kind))),
			Verdict:     domain.ConflictVerdict(strings.ToLower(strings.TrimSpace(conflict.Verdict))),
			Explanation: conflict.Explanation,
			Resolution:  conflict.Resolution,
			Confidence:  conflict.Confidence,
		})
	}
	return findings, nil
}

type judgeConflict struct {
	First       string  `json:"first"`
	Second      string  `json:"second"`
	Kind        string  `json:"kind"`
	Verdict     string  `json:"verdict"`
	Explanation string  `json:"explanation"`
	Resolution  string  `json:"resolution"`
	Confidence  float64 `json:"confidence"`
}

// groupByDocument returns directives grouped per document, ordered by path then line.
func groupByDocument(directives []domain.Directive) [][]domain.Directive {
	sorted := slices.Clone(directives)
	slices.SortStableFunc(sorted, func(a, b domain.Directive) int {
		return cmp.Or(strings.Compare(a.DocumentPath, b.DocumentPath), cmp.Compare(a.LineStart, b.LineStart),
			cmp.Compare(a.ID, b.ID))
	})
	return groupBy(sorted, func(d domain.Directive) string { return strconv.FormatInt(d.DocumentID, 10) })
}

func excluding(directives []domain.Directive, documentIDs ...int64) []domain.Directive {
	var result []domain.Directive
	for _, directive := range directives {
		if !slices.Contains(documentIDs, directive.DocumentID) {
			result = append(result, directive)
		}
	}
	return result
}
