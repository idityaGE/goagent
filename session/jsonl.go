package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/idityage/goagent/core"
)

type Store struct {
	path string
	mu   sync.Mutex
}

type LoadOptions struct {
	// RecoverPartialLastLine permits an invalid final unterminated line to be
	// ignored. Load is strict by default so corruption is never silent.
	RecoverPartialLastLine bool
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Append(entry Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appendMany([]Entry{entry})
}

func (s *Store) appendMany(entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	lines := make([][]byte, len(entries))
	for index, entry := range entries {
		data, err := entry.MarshalJSONLine()
		if err != nil {
			return err
		}
		lines[index] = append(data, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	for _, line := range lines {
		if _, err := file.Write(line); err != nil {
			return err
		}
	}
	return file.Sync()
}

func (s *Store) AppendMany(entries []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appendMany(entries)
}

func (s *Store) Load() ([]Entry, error) {
	return s.LoadWithOptions(LoadOptions{})
}

func (s *Store) LoadWithOptions(options LoadOptions) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	lines := strings.Split(string(data), "\n")
	terminated := len(data) == 0 || data[len(data)-1] == '\n'
	for index, raw := range lines {
		lineNo := index + 1
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			if options.RecoverPartialLastLine && !terminated && index == len(lines)-1 {
				break
			}
			return nil, fmt.Errorf("%s:%d: decode session entry: %w", s.path, lineNo, err)
		}
		if err := entry.Validate(); err != nil {
			if options.RecoverPartialLastLine && !terminated && index == len(lines)-1 {
				break
			}
			return nil, fmt.Errorf("%s:%d: invalid session entry: %w", s.path, lineNo, err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func ReplayMessages(entries []Entry) []core.Message {
	messages := make([]core.Message, 0, len(entries))
	for _, entry := range entries {
		if (entry.Type == EntryMessage || entry.Type == EntrySummary) && entry.Message != nil {
			messages = append(messages, *entry.Message)
		}
	}
	return messages
}

func MessageEntries(messages []core.Message) []Entry {
	entries := make([]Entry, 0, len(messages))
	for _, message := range messages {
		entries = append(entries, NewMessage(message))
	}
	return entries
}
