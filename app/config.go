package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultProvider = "openai"
	DefaultModel    = "gpt-5.5"
)

type ProviderConfig struct {
	Type             string `json:"type"`
	BaseURL          string `json:"base_url,omitempty"`
	APIKeyEnv        string `json:"api_key_env,omitempty"`
	AccessTokenEnv   string `json:"access_token_env,omitempty"`
	AccountIDEnv     string `json:"account_id_env,omitempty"`
	DefaultModel     string `json:"default_model,omitempty"`
	ReasoningEffort  string `json:"reasoning_effort,omitempty"`
	ReasoningSummary string `json:"reasoning_summary,omitempty"`
}

type ProviderConfigFile struct {
	DefaultProvider string                    `json:"default_provider"`
	Providers       map[string]ProviderConfig `json:"providers"`
}

func DefaultProviderConfig() ProviderConfigFile {
	return ProviderConfigFile{
		DefaultProvider: DefaultProvider,
		Providers: map[string]ProviderConfig{
			"openai": {
				Type:         "openai-compatible",
				BaseURL:      "https://api.openai.com/v1",
				APIKeyEnv:    "OPENAI_API_KEY",
				DefaultModel: DefaultModel,
			},
			"codex": {
				Type:             "openai-codex",
				BaseURL:          "https://chatgpt.com/backend-api",
				AccessTokenEnv:   "OPENAI_CODEX_ACCESS_TOKEN",
				AccountIDEnv:     "OPENAI_CODEX_ACCOUNT_ID",
				DefaultModel:     DefaultModel,
				ReasoningSummary: "auto",
			},
		},
	}
}

func LoadProviderConfig(path string) (ProviderConfigFile, error) {
	config := DefaultProviderConfig()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return ProviderConfigFile{}, err
	}
	var disk ProviderConfigFile
	if err := json.Unmarshal(data, &disk); err != nil {
		return ProviderConfigFile{}, fmt.Errorf("decode provider config %s: %w", path, err)
	}
	if strings.TrimSpace(disk.DefaultProvider) != "" {
		config.DefaultProvider = strings.ToLower(strings.TrimSpace(disk.DefaultProvider))
	}
	for name, provider := range disk.Providers {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		provider = mergeProviderConfig(config.Providers[name], provider)
		config.Providers[name] = provider
	}
	if _, ok := config.Providers[config.DefaultProvider]; !ok {
		return ProviderConfigFile{}, fmt.Errorf("default provider %q is not configured", config.DefaultProvider)
	}
	return config, nil
}

func SaveProviderConfig(path string, config ProviderConfigFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, append(data, '\n'), 0o600)
}

func mergeProviderConfig(base, override ProviderConfig) ProviderConfig {
	if override.Type != "" {
		base.Type = override.Type
	}
	if override.BaseURL != "" {
		base.BaseURL = override.BaseURL
	}
	if override.APIKeyEnv != "" {
		base.APIKeyEnv = override.APIKeyEnv
	}
	if override.AccessTokenEnv != "" {
		base.AccessTokenEnv = override.AccessTokenEnv
	}
	if override.AccountIDEnv != "" {
		base.AccountIDEnv = override.AccountIDEnv
	}
	if override.DefaultModel != "" {
		base.DefaultModel = override.DefaultModel
	}
	if override.ReasoningEffort != "" {
		base.ReasoningEffort = override.ReasoningEffort
	}
	if override.ReasoningSummary != "" {
		base.ReasoningSummary = override.ReasoningSummary
	}
	return base
}
