package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/providers/codex"
	"github.com/idityage/goagent/providers/openai"
)

type ProviderRegistry struct {
	Config      ProviderConfigFile
	Credentials CredentialResolver
}

func NewProviderRegistry(config ProviderConfigFile, credentials CredentialResolver) *ProviderRegistry {
	return &ProviderRegistry{Config: config, Credentials: credentials}
}

func LoadProviderRegistry(paths Paths) (*ProviderRegistry, error) {
	config, err := LoadProviderConfig(paths.ProviderConfig)
	if err != nil {
		return nil, err
	}
	credentials, err := LoadCredentials(paths.CredentialsFile)
	if err != nil {
		return nil, err
	}
	return NewProviderRegistry(config, StoredCredentialResolver{Credentials: credentials}), nil
}

func (r *ProviderRegistry) Create(ctx context.Context, requestedName string) (provider.ModelProvider, string, string, error) {
	name := strings.ToLower(strings.TrimSpace(requestedName))
	if name == "" {
		name = strings.ToLower(strings.TrimSpace(r.Config.DefaultProvider))
	}
	config, ok := r.Config.Providers[name]
	if !ok {
		return nil, "", "", fmt.Errorf("unknown provider %q", name)
	}
	model := config.DefaultModel
	if model == "" {
		model = DefaultModel
	}
	resolver := r.Credentials
	if resolver == nil {
		resolver = StoredCredentialResolver{Credentials: CredentialsFile{Providers: map[string]ProviderCredentials{}}}
	}
	switch strings.ToLower(config.Type) {
	case "openai-compatible", "openai":
		credentials, err := resolver.Resolve(ctx, name, config)
		if err != nil {
			return nil, "", "", err
		}
		return openai.New(openai.Config{
			BaseURL:         config.BaseURL,
			APIKey:          credentials.APIKey,
			ReasoningEffort: config.ReasoningEffort,
		}), name, model, nil
	case "openai-codex", "codex":
		return codex.New(codex.Config{
			BaseURL:          config.BaseURL,
			ReasoningEffort:  config.ReasoningEffort,
			ReasoningSummary: config.ReasoningSummary,
			Credentials: codex.CredentialResolverFunc(func(resolveCtx context.Context) (codex.Credentials, error) {
				credentials, err := resolver.Resolve(resolveCtx, name, config)
				if err != nil {
					return codex.Credentials{}, err
				}
				if strings.TrimSpace(credentials.AccessToken) == "" {
					return codex.Credentials{}, fmt.Errorf("missing Codex access token; set %s or credentials.json", config.AccessTokenEnv)
				}
				accountID := strings.TrimSpace(credentials.AccountID)
				if accountID == "" {
					accountID = codex.AccountIDFromAccessToken(credentials.AccessToken)
				}
				if accountID == "" {
					return codex.Credentials{}, fmt.Errorf("missing Codex account ID; set %s or credentials.json", config.AccountIDEnv)
				}
				return codex.Credentials{AccessToken: credentials.AccessToken, AccountID: accountID}, nil
			}),
		}), name, model, nil
	default:
		return nil, "", "", fmt.Errorf("provider %q has unsupported type %q", name, config.Type)
	}
}
