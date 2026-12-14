package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/CYNERGY-APP/paradox/backend/internal/config"
)

// openAIProvider uses Chat Completions with a strict json_schema response format. It also
// works with OpenAI-compatible servers (Ollama, LM Studio, vLLM) through PARADOX_LLM_BASE_URL.
type openAIProvider struct {
	client *http.Client
	cfg    config.LLM
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIRequest struct {
	Model          string               `json:"model"`
	Messages       []openAIMessage      `json:"messages"`
	ResponseFormat openAIResponseFormat `json:"response_format"`
}

type openAIResponseFormat struct {
	Type       string           `json:"type"`
	JSONSchema openAIJSONSchema `json:"json_schema"`
}

type openAIJSONSchema struct {
	Name   string         `json:"name"`
	Strict bool           `json:"strict"`
	Schema map[string]any `json:"schema"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

func (p *openAIProvider) Name() string {
	return config.ProviderOpenAI + ":" + p.cfg.Model
}

func (p *openAIProvider) GenerateJSON(ctx context.Context, request Request) ([]byte, error) {
	payload := openAIRequest{
		Model: p.cfg.Model,
		Messages: []openAIMessage{
			{Role: "system", Content: request.System},
			{Role: "user", Content: request.User},
		},
		ResponseFormat: openAIResponseFormat{
			Type:       "json_schema",
			JSONSchema: openAIJSONSchema{Name: request.SchemaName, Strict: true, Schema: request.Schema},
		},
	}
	headers := map[string]string{}
	if p.cfg.APIKey != "" {
		headers["Authorization"] = "Bearer " + p.cfg.APIKey
	}
	return chatCompletion(ctx, p.client, config.ProviderOpenAI, p.cfg.BaseURL, headers, payload)
}

// errOutputTruncated marks a response cut off by the output token limit.
var errOutputTruncated = errors.New("output truncated by the token limit")

// chatCompletion posts a Chat Completions request and returns the first choice's content.
// label prefixes errors so failures name the provider that produced them.
func chatCompletion(ctx context.Context, client *http.Client, label, baseURL string, headers map[string]string, payload any) ([]byte, error) {
	var response openAIResponse
	url := strings.TrimRight(baseURL, "/") + "/chat/completions"
	if err := postJSON(ctx, client, url, headers, payload, &response); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if len(response.Choices) == 0 {
		return nil, fmt.Errorf("%s: response contained no choices", label)
	}
	choice := response.Choices[0]
	switch {
	case choice.Message.Refusal != "":
		return nil, fmt.Errorf("%s: model refused: %s", label, choice.Message.Refusal)
	case choice.FinishReason == "length":
		return nil, fmt.Errorf("%s: %w", label, errOutputTruncated)
	case choice.Message.Content == "":
		return nil, fmt.Errorf("%s: empty message content (finish_reason %q)", label, choice.FinishReason)
	}
	return []byte(choice.Message.Content), nil
}
