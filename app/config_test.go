package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestProviderConfigDefaultsAndOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	if err := os.WriteFile(path, []byte(`{
  "default_provider": "codex",
  "providers": {"openai": {"base_url": "https://example.test/v1"}}
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadProviderConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.DefaultProvider != "codex" || config.Providers["openai"].Type != "openai-compatible" || config.Providers["openai"].BaseURL != "https://example.test/v1" {
		t.Fatalf("config = %#v", config)
	}
}

func TestCredentialFileModeAndEnvironmentPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	credentials := CredentialsFile{Providers: map[string]ProviderCredentials{"openai": {APIKey: "from-file"}}}
	if err := SaveCredentials(path, credentials); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	loaded, err := LoadCredentials(path)
	if err != nil {
		t.Fatal(err)
	}
	resolver := StoredCredentialResolver{
		Credentials: loaded,
		LookupEnv: func(name string) string {
			if name == "TEST_API_KEY" {
				return "from-env"
			}
			return ""
		},
	}
	resolved, err := resolver.Resolve(context.Background(), "openai", ProviderConfig{APIKeyEnv: "TEST_API_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.APIKey != "from-env" {
		t.Fatalf("api key = %q", resolved.APIKey)
	}
}

func TestProviderRegistryDefaults(t *testing.T) {
	registry := NewProviderRegistry(DefaultProviderConfig(), StoredCredentialResolver{Credentials: CredentialsFile{Providers: map[string]ProviderCredentials{}}})
	provider, name, model, err := registry.Create(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if provider == nil || name != DefaultProvider || model != DefaultModel {
		t.Fatalf("provider = %T, name = %q, model = %q", provider, name, model)
	}
}
