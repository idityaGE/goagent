package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const homeEnv = "GOAGENT_HOME"

type Paths struct {
	Home            string
	SessionsDir     string
	SessionIndex    string
	ProviderConfig  string
	CredentialsFile string
}

func DefaultHome() (string, error) {
	if home := strings.TrimSpace(os.Getenv(homeEnv)); home != "" {
		return filepath.Abs(home)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	return filepath.Join(configDir, "goagent"), nil
}

func ResolvePaths(home string) (Paths, error) {
	var err error
	if strings.TrimSpace(home) == "" {
		home, err = DefaultHome()
	} else {
		home, err = filepath.Abs(home)
	}
	if err != nil {
		return Paths{}, err
	}
	home = filepath.Clean(home)
	sessions := filepath.Join(home, "sessions")
	return Paths{
		Home:            home,
		SessionsDir:     sessions,
		SessionIndex:    filepath.Join(sessions, "index.json"),
		ProviderConfig:  filepath.Join(home, "providers.json"),
		CredentialsFile: filepath.Join(home, "credentials.json"),
	}, nil
}

func ResolveWorkspaceRoot(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		raw = wd
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if evaluated, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		abs = evaluated
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace root is not a directory: %s", abs)
	}
	return filepath.Clean(abs), nil
}
