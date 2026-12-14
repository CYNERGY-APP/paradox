package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/CYNERGY-APP/paradox/backend/internal/config"
)

// deepSeekProvider uses DeepSeek's OpenAI-format Chat Completions API. DeepSeek's JSON Output
// mode accepts only {"type": "json_object"}, not a strict json_schema, so the schema is sent in
// the system prompt and the output is validated downstream by extract.Normalize.
type deepSeekProvider struct {
	client *http.Client
	cfg    config.LLM
}

type deepSeekRequest struct {
	Model          string                 `json:"model"`
	Messages       []openAIMessage        `json:"messages"`
	MaxTokens      int                    `json:"max_tokens"`
	ResponseFormat deepSeekResponseFormat `json:"response_format"`
	Thinking       deepSeekThinking       `json:"thinking"`
}

type deepSeekThinking struct {
	Type string `json:"type"`
}

type deepSeekResponseFormat struct {
	Type string `json:"type"`
}

func (p *deepSeekProvider) Name() string {
	return config.ProviderDeepSeek + ":" + p.cfg.Model
}

func (p *deepSeekProvider) GenerateJSON(ctx context.Context, request Request) ([]byte, error) {
	system, err := systemWithSchema(request)
	if err != nil {
		return nil, fmt.Errorf("deepseek: %w", err)
	}
	payload := deepSeekRequest{
		Model: p.cfg.Model,
		Messages: []openAIMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: request.User},
		},
		MaxTokens:      p.cfg.MaxTokens,
		ResponseFormat: deepSeekResponseFormat{Type: "json_object"},
		Thinking:       deepSeekThinking{Type: thinkingMode(p.cfg.DeepSeekThinking)},
	}
	headers := map[string]string{"Authorization": "Bearer " + p.cfg.APIKey}
	output, err := chatCompletion(ctx, p.client, config.ProviderDeepSeek, p.cfg.BaseURL, headers, payload)
	if errors.Is(err, errOutputTruncated) {
		return nil, fmt.Errorf("%w at %d tokens; raise PARADOX_LLM_MAX_TOKENS or set PARADOX_DEEPSEEK_THINKING=false",
			err, p.cfg.MaxTokens)
	}
	return output, err
}

func thinkingMode(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

// systemWithSchema appends the JSON schema to the system prompt. JSON Output mode requires
// the prompt to mention JSON and describe the expected shape.
func systemWithSchema(request Request) (string, error) {
	schema, err := json.Marshal(request.Schema)
	if err != nil {
		return "", fmt.Errorf("encode schema %q: %w", request.SchemaName, err)
	}
	return fmt.Sprintf("%s\n\nRespond with a single JSON object that conforms to this JSON schema (%s):\n%s",
		request.System, request.SchemaName, schema), nil
}
