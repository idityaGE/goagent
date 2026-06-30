package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCodexAuthFallback(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("skipping test; user home dir not available:", err)
	}

	// Setup fake ~/.codex/auth.json
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0700); err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(codexDir, "auth.json")
	
	// Check if a file already exists to preserve it
	var originalData []byte
	exists := false
	if _, err := os.Stat(authPath); err == nil {
		originalData, _ = os.ReadFile(authPath)
		exists = true
	}
	defer func() {
		if exists {
			_ = os.WriteFile(authPath, originalData, 0600)
		} else {
			_ = os.Remove(authPath)
		}
	}()

	fakeAuth := map[string]string{
		"access_token": "fake_token_abc.payload.sig",
		"account_id":   "fake_account_123",
	}
	data, _ := json.Marshal(fakeAuth)
	if err := os.WriteFile(authPath, data, 0600); err != nil {
		t.Fatal(err)
	}

	// Resolve using empty credentials file config
	resolver := StoredCredentialResolver{
		Credentials: CredentialsFile{
			Providers: map[string]ProviderCredentials{},
		},
	}
	
	cfg := ProviderConfig{
		AccessTokenEnv: "ACCESS_TOKEN",
		AccountIDEnv:   "ACCOUNT_ID",
	}

	creds, err := resolver.Resolve(context.Background(), "codex", cfg)
	if err != nil {
		t.Fatal(err)
	}

	if creds.AccessToken != "fake_token_abc.payload.sig" {
		t.Errorf("expected access token fake_token_abc.payload.sig, got %s", creds.AccessToken)
	}
	if creds.AccountID != "fake_account_123" {
		t.Errorf("expected account ID fake_account_123, got %s", creds.AccountID)
	}
}
