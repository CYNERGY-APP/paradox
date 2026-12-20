// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ProviderHeuristic = "heuristic"
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
	ProviderDeepSeek  = "deepseek"

	defaultAddr         = "127.0.0.1:8080"
	defaultDBPath       = "data/paradox.db"
	defaultReposDir     = "data/repos"
	defaultSecretKey    = "data/secret.key"
	defaultGitTimeout   = 5 * time.Minute
	defaultLogLevel     = "info"
	defaultMaxFileBytes = 1 << 20
	defaultMaxFiles     = 2000
	// defaultConflictWorkers is how many conflict checks (LLM judge calls) run at the same time.
	defaultConflictWorkers = 4
	defaultLLMMaxTokens    = 8192
	defaultLLMTimeout      = 180 * time.Second
	// DeepSeek thinking mode spends output tokens on reasoning before the JSON answer, so it
	// needs a larger budget and more time per request. Unused tokens are not billed.
	defaultDeepSeekMaxTokens = 32768
	defaultDeepSeekTimeout   = 600 * time.Second
	defaultAnthropicBaseURL  = "https://api.anthropic.com/v1"
	defaultAnthropicVersion  = "2026-10-21"
	defaultOpenAIBaseURL     = "https://api.openai.com/v1"
	defaultDeepSeekBaseURL   = "https://api.deepseek.com"
)

type Config struct {
	Addr         string
	DBPath       string
	LogLevel     string
	MaxFileBytes int64
	MaxFiles     int
	// AllowedRoots restricts which directories can be registered as projects. Empty means any.
	AllowedRoots    []string
	ConflictWorkers int
	// ReposDir holds the clones of Git projects. SecretKeyFile holds the key that encrypts their tokens.
	ReposDir      string
	SecretKeyFile string
	GitTimeout    time.Duration
	LLM           LLM
}

type LLM struct {
	Provider         string
	Model            string
	APIKey           string
	BaseURL          string
	MaxTokens        int
	Timeout          time.Duration
	AnthropicVersion string
	// DeepSeekThinking toggles DeepSeek's chain-of-thought mode, which the API enables by default.
	DeepSeekThinking bool
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	maxFileBytes, err := intEnv("PARADOX_MAX_FILE_BYTES", defaultMaxFileBytes)
	if err != nil {
		return Config{}, err
	}
	maxFiles, err := intEnv("PARADOX_MAX_FILES", defaultMaxFiles)
	if err != nil {
		return Config{}, err
	}
	conflictWorkers, err := intEnv("PARADOX_CONFLICT_WORKERS", defaultConflictWorkers)
	if err != nil {
		return Config{}, err
	}
	llm, err := loadLLM()
	if err != nil {
		return Config{}, err
	}
	roots, err := allowedRoots(os.Getenv("PARADOX_ALLOWED_ROOTS"))
	if err != nil {
		return Config{}, err
	}
	gitTimeout, err := durationEnv("PARADOX_GIT_TIMEOUT", defaultGitTimeout)
	if err != nil {
		return Config{}, err
	}
	reposDir, err := filepath.Abs(stringEnv("PARADOX_REPOS_DIR", defaultReposDir))
	if err != nil {
		return Config{}, fmt.Errorf("PARADOX_REPOS_DIR: %w", err)
	}
	return Config{
		Addr:            stringEnv("PARADOX_ADDR", defaultAddr),
		DBPath:          stringEnv("PARADOX_DB_PATH", defaultDBPath),
		LogLevel:        stringEnv("PARADOX_LOG_LEVEL", defaultLogLevel),
		MaxFileBytes:    int64(maxFileBytes),
		MaxFiles:        maxFiles,
		AllowedRoots:    roots,
		ConflictWorkers: conflictWorkers,
		ReposDir:        reposDir,
		SecretKeyFile:   stringEnv("PARADOX_SECRET_KEY_FILE", defaultSecretKey),
		GitTimeout:      gitTimeout,
		LLM:             llm,
	}, nil
}

func loadLLM() (LLM, error) {
	provider := strings.ToLower(stringEnv("PARADOX_LLM_PROVIDER", ProviderHeuristic))
	tokensFallback, timeoutFallback := defaultLLMMaxTokens, defaultLLMTimeout
	if provider == ProviderDeepSeek {
		tokensFallback, timeoutFallback = defaultDeepSeekMaxTokens, defaultDeepSeekTimeout
	}
	maxTokens, err := intEnv("PARADOX_LLM_MAX_TOKENS", tokensFallback)
	if err != nil {
		return LLM{}, err
	}
	timeout, err := durationEnv("PARADOX_LLM_TIMEOUT", timeoutFallback)
	if err != nil {
		return LLM{}, err
	}
	deepSeekThinking, err := boolEnv("PARADOX_DEEPSEEK_THINKING", true)
	if err != nil {
		return LLM{}, err
	}
	cfg := LLM{
		Provider:         provider,
		Model:            os.Getenv("PARADOX_LLM_MODEL"),
		APIKey:           strings.TrimSpace(os.Getenv("AI_PROVIDER_API_KEY")),
		MaxTokens:        maxTokens,
		Timeout:          timeout,
		AnthropicVersion: stringEnv("PARADOX_ANTHROPIC_VERSION", defaultAnthropicVersion),
		DeepSeekThinking: deepSeekThinking,
	}
	switch provider {
	case ProviderHeuristic:
		return cfg, nil
	case ProviderAnthropic:
		cfg.BaseURL = stringEnv("PARADOX_LLM_BASE_URL", defaultAnthropicBaseURL)
	case ProviderOpenAI:
		cfg.BaseURL = stringEnv("PARADOX_LLM_BASE_URL", defaultOpenAIBaseURL)
	case ProviderDeepSeek:
		cfg.BaseURL = stringEnv("PARADOX_LLM_BASE_URL", defaultDeepSeekBaseURL)
	default:
		return LLM{}, fmt.Errorf("PARADOX_LLM_PROVIDER %q is not one of %s, %s, %s, %s",
			provider, ProviderHeuristic, ProviderAnthropic, ProviderOpenAI, ProviderDeepSeek)
	}
	return cfg, validateRemoteLLM(cfg)
}

func validateRemoteLLM(cfg LLM) error {
	if cfg.Model == "" {
		return fmt.Errorf("PARADOX_LLM_MODEL is required for provider %q", cfg.Provider)
	}
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil {
		return fmt.Errorf("PARADOX_LLM_BASE_URL is invalid: %w", err)
	}
	local := isLocalHost(parsed.Hostname())
	if parsed.Scheme != "https" && !local {
		return fmt.Errorf("PARADOX_LLM_BASE_URL must use https for non-local hosts")
	}
	// Local OpenAI-compatible servers (Ollama, LM Studio) usually need no key.
	if cfg.APIKey == "" && !local {
		return fmt.Errorf("AI_PROVIDER_API_KEY is required for provider %q", cfg.Provider)
	}
	return nil
}

func isLocalHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func allowedRoots(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	roots := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, fmt.Errorf("PARADOX_ALLOWED_ROOTS entry %q: %w", trimmed, err)
		}
		roots = append(roots, filepath.Clean(abs))
	}
	return roots, nil
}

func stringEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, raw)
	}
	return value, nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", key, raw)
	}
	return value, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 90s, got %q", key, raw)
	}
	return value, nil
}
