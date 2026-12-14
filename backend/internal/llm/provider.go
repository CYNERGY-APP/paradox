// Package llm defines the provider interface used for structured extraction and its
// HTTP implementations. Add a provider by implementing Provider and registering it in New.
package llm

import (
	"context"
	"fmt"
	"net/http"

	"github.com/CYNERGY-APP/paradox/backend/internal/config"
)

// Request asks a model for a JSON document that matches Schema.
type Request struct {
	System     string
	User       string
	SchemaName string
	Schema     map[string]any
}

// Provider returns raw JSON constrained by the request schema.
type Provider interface {
	Name() string
	GenerateJSON(ctx context.Context, request Request) ([]byte, error)
}

// New builds the provider selected in configuration.
func New(cfg config.LLM) (Provider, error) {
	client := &http.Client{Timeout: cfg.Timeout}
	switch cfg.Provider {
	case config.ProviderAnthropic:
		return &anthropicProvider{client: client, cfg: cfg}, nil
	case config.ProviderOpenAI:
		return &openAIProvider{client: client, cfg: cfg}, nil
	case config.ProviderDeepSeek:
		return &deepSeekProvider{client: client, cfg: cfg}, nil
	default:
		return nil, fmt.Errorf("unsupported LLM provider %q", cfg.Provider)
	}
}
