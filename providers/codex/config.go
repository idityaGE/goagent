package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	DefaultBaseURL          = "https://chatgpt.com/backend-api"
	DefaultOriginator       = "goagent"
	DefaultReasoningSummary = "auto"
	AccountClaim            = "https://api.openai.com/auth"
)

type Credentials struct {
	AccessToken string
	AccountID   string
}

type CredentialResolver interface {
	Resolve(ctx context.Context) (Credentials, error)
}

type CredentialResolverFunc func(context.Context) (Credentials, error)

func (f CredentialResolverFunc) Resolve(ctx context.Context) (Credentials, error) {
	return f(ctx)
}

type EnvCredentialResolver struct {
	AccessTokenEnv string
	AccountIDEnv   string
}

func (r EnvCredentialResolver) Resolve(ctx context.Context) (Credentials, error) {
	select {
	case <-ctx.Done():
		return Credentials{}, ctx.Err()
	default:
	}
	accessEnv := r.AccessTokenEnv
	if accessEnv == "" {
		accessEnv = "OPENAI_CODEX_ACCESS_TOKEN"
	}
	accountEnv := r.AccountIDEnv
	if accountEnv == "" {
		accountEnv = "OPENAI_CODEX_ACCOUNT_ID"
	}
	token := strings.TrimSpace(os.Getenv(accessEnv))
	if token == "" {
		return Credentials{}, fmt.Errorf("missing required environment variable: %s", accessEnv)
	}
	accountID := strings.TrimSpace(os.Getenv(accountEnv))
	if accountID == "" {
		accountID = AccountIDFromAccessToken(token)
	}
	if accountID == "" {
		return Credentials{}, fmt.Errorf("%s must contain an OpenAI Codex access JWT or %s must be set", accessEnv, accountEnv)
	}
	return Credentials{AccessToken: token, AccountID: accountID}, nil
}

type Config struct {
	Credentials      CredentialResolver
	BaseURL          string
	Headers          map[string]string
	HTTPClient       *http.Client
	Timeout          time.Duration
	MaxRetries       int
	MaxRetryDelay    time.Duration
	Originator       string
	ReasoningEffort  string
	ReasoningSummary string
}

func FromEnv() Config {
	return Config{
		Credentials:      EnvCredentialResolver{},
		BaseURL:          getenvDefault("OPENAI_CODEX_BASE_URL", DefaultBaseURL),
		Timeout:          60 * time.Second,
		MaxRetries:       2,
		MaxRetryDelay:    time.Second,
		Originator:       DefaultOriginator,
		ReasoningSummary: DefaultReasoningSummary,
	}
}

func (c Config) withDefaults() Config {
	if c.Credentials == nil {
		c.Credentials = EnvCredentialResolver{}
	}
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	if c.Timeout == 0 {
		c.Timeout = 60 * time.Second
	}
	if c.MaxRetryDelay == 0 {
		c.MaxRetryDelay = time.Second
	}
	if c.Originator == "" {
		c.Originator = DefaultOriginator
	}
	if c.ReasoningSummary == "" {
		c.ReasoningSummary = DefaultReasoningSummary
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: c.Timeout}
	}
	return c
}

func AccountIDFromAccessToken(accessToken string) string {
	parts := strings.Split(accessToken, ".")
	if len(parts) != 3 {
		return ""
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return ""
	}
	auth, ok := payload[AccountClaim].(map[string]any)
	if !ok {
		return ""
	}
	accountID, ok := auth["chatgpt_account_id"].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(accountID)
}

func getenvDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
