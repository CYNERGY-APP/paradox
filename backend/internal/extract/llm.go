package extract

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/CYNERGY-APP/paradox/backend/internal/llm"
)

// LLMExtractor delegates extraction to any llm.Provider using a strict JSON schema.
type LLMExtractor struct {
	provider llm.Provider
}

func NewLLMExtractor(provider llm.Provider) *LLMExtractor {
	return &LLMExtractor{provider: provider}
}

func (e *LLMExtractor) Name() string {
	return e.provider.Name()
}

func (e *LLMExtractor) Extract(ctx context.Context, input Input) ([]Candidate, error) {
	raw, err := e.provider.GenerateJSON(ctx, llm.Request{
		System:     systemPrompt,
		User:       buildUserPrompt(input),
		SchemaName: directiveSchemaName,
		Schema:     directiveSchema,
	})
	if err != nil {
		return nil, err
	}
	var output struct {
		Directives []Candidate `json:"directives"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, fmt.Errorf("decode extraction output: %w", err)
	}
	return output.Directives, nil
}
