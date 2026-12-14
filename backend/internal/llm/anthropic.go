package llm

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/config"
)

// anthropicProvider uses the Messages API with output_config.format (structured outputs).
type anthropicProvider struct {
	client *http.Client
	cfg    config.LLM
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicRequest struct {
	Model        string                `json:"model"`
	MaxTokens    int                   `json:"max_tokens"`
	System       string                `json:"system,omitempty"`
	Messages     []anthropicMessage    `json:"messages"`
	OutputConfig anthropicOutputConfig `json:"output_config"`
}

type anthropicOutputConfig struct {
	Format anthropicFormat `json:"format"`
}

type anthropicFormat struct {
	Type   string         `json:"type"`
	Schema map[string]any `json:"schema"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
}

func (p *anthropicProvider) Name() string {
	return config.ProviderAnthropic + ":" + p.cfg.Model
}

func (p *anthropicProvider) GenerateJSON(ctx context.Context, request Request) ([]byte, error) {
	payload := anthropicRequest{
		Model:        p.cfg.Model,
		MaxTokens:    p.cfg.MaxTokens,
		System:       request.System,
		Messages:     []anthropicMessage{{Role: "user", Content: request.User}},
		OutputConfig: anthropicOutputConfig{Format: anthropicFormat{Type: "json_schema", Schema: request.Schema}},
	}
	headers := map[string]string{"x-api-key": p.cfg.APIKey, "anthropic-version": p.cfg.AnthropicVersion}
	var response anthropicResponse
	url := strings.TrimRight(p.cfg.BaseURL, "/") + "/messages"
	if err := postJSON(ctx, p.client, url, headers, payload, &response); err != nil {
		return nil, fmt.Errorf("anthropic: %w", err)
	}
	switch response.StopReason {
	case "max_tokens":
		return nil, fmt.Errorf("anthropic: output truncated at %d tokens; raise PARADOX_LLM_MAX_TOKENS", p.cfg.MaxTokens)
	case "refusal":
		return nil, fmt.Errorf("anthropic: model refused the request")
	}
	for _, block := range response.Content {
		if block.Type == "text" {
			return []byte(block.Text), nil
		}
	}
	return nil, fmt.Errorf("anthropic: response contained no text block (stop_reason %q)", response.StopReason)
}
