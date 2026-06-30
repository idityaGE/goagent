package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ProviderCredentials struct {
	APIKey      string `json:"api_key,omitempty"`
	AccessToken string `json:"access_token,omitempty"`
	AccountID   string `json:"account_id,omitempty"`
}

type CredentialsFile struct {
	Providers map[string]ProviderCredentials `json:"providers"`
}

type ResolvedCredentials struct {
	APIKey      string
	AccessToken string
	AccountID   string
}

// CredentialResolver is deliberately runtime-oriented so OAuth-backed
// implementations can refresh a token on each Resolve call.
type CredentialResolver interface {
	Resolve(context.Context, string, ProviderConfig) (ResolvedCredentials, error)
}

type StoredCredentialResolver struct {
	Credentials CredentialsFile
	LookupEnv   func(string) string
}

func (r StoredCredentialResolver) Resolve(ctx context.Context, providerName string, config ProviderConfig) (ResolvedCredentials, error) {
	if err := ctx.Err(); err != nil {
		return ResolvedCredentials{}, err
	}
	lookup := r.LookupEnv
	if lookup == nil {
		lookup = os.Getenv
	}
	stored := r.Credentials.Providers[strings.ToLower(providerName)]
	resolved := ResolvedCredentials{
		APIKey:      stored.APIKey,
		AccessToken: stored.AccessToken,
		AccountID:   stored.AccountID,
	}
	if config.APIKeyEnv != "" {
		if value := strings.TrimSpace(lookup(config.APIKeyEnv)); value != "" {
			resolved.APIKey = value
		}
	}
	if config.AccessTokenEnv != "" {
		if value := strings.TrimSpace(lookup(config.AccessTokenEnv)); value != "" {
			resolved.AccessToken = value
		}
	}
	if config.AccountIDEnv != "" {
		if value := strings.TrimSpace(lookup(config.AccountIDEnv)); value != "" {
			resolved.AccountID = value
		}
	}
	if resolved.AccessToken == "" && strings.Contains(strings.ToLower(providerName), "codex") {
		if codexCreds, err := loadCodexAuthJson(); err == nil {
			resolved.AccessToken = codexCreds.AccessToken
			if resolved.AccountID == "" {
				resolved.AccountID = codexCreds.AccountID
			}
		}
	}
	return resolved, nil
}

func loadCodexAuthJson() (ResolvedCredentials, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return ResolvedCredentials{}, err
	}
	path := filepath.Join(home, ".codex", "auth.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return ResolvedCredentials{}, err
	}
	var auth struct {
		AccessToken string `json:"access_token"`
		AccountID   string `json:"account_id"`
	}
	if err := json.Unmarshal(data, &auth); err != nil {
		return ResolvedCredentials{}, err
	}
	return ResolvedCredentials{
		AccessToken: auth.AccessToken,
		AccountID:   auth.AccountID,
	}, nil
}

func LoadCredentials(path string) (CredentialsFile, error) {
	result := CredentialsFile{Providers: map[string]ProviderCredentials{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return CredentialsFile{}, err
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return CredentialsFile{}, fmt.Errorf("decode credentials %s: %w", path, err)
	}
	if result.Providers == nil {
		result.Providers = map[string]ProviderCredentials{}
	}
	return result, nil
}

func SaveCredentials(path string, credentials CredentialsFile) error {
	if credentials.Providers == nil {
		credentials.Providers = map[string]ProviderCredentials{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(credentials, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, append(data, '\n'), 0o600)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".goagent-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
