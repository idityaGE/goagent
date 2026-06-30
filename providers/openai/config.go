package openai

import (
	"net/http"
	"os"
	"time"
)

const DefaultBaseURL = "https://api.openai.com/v1"

type Config struct {
	BaseURL                  string
	APIKey                   string
	Headers                  map[string]string
	HTTPClient               *http.Client
	Timeout                  time.Duration
	MaxRetries               int
	MaxRetryDelay            time.Duration
	ReasoningEffort          string
	ReasoningEffortParameter string
}

func FromEnv() Config {
	baseURL := os.Getenv("OPENAI_BASE_URL")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return Config{
		BaseURL:       baseURL,
		APIKey:        os.Getenv("OPENAI_API_KEY"),
		Timeout:       60 * time.Second,
		MaxRetries:    2,
		MaxRetryDelay: 2 * time.Second,
	}
}

func (c Config) withDefaults() Config {
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	if c.Timeout == 0 {
		c.Timeout = 60 * time.Second
	}
	if c.MaxRetryDelay == 0 {
		c.MaxRetryDelay = 2 * time.Second
	}
	if c.ReasoningEffortParameter == "" {
		c.ReasoningEffortParameter = "reasoning_effort"
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: c.Timeout}
	}
	return c
}
