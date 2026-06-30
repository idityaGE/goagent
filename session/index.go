package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Record struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CWD       string    `json:"cwd,omitempty"`
	Root      string    `json:"root,omitempty"`
	Title     string    `json:"title,omitempty"`
	Provider  string    `json:"provider,omitempty"`
	Model     string    `json:"model,omitempty"`
}

type indexFile struct {
	Sessions []Record `json:"sessions"`
}

type Index struct {
	path string
	mu   sync.Mutex
}

func NewIndex(path string) *Index { return &Index{path: path} }

func (i *Index) Path() string { return i.path }

func (i *Index) List() ([]Record, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	records, err := i.load()
	if err != nil {
		return nil, err
	}
	sort.Slice(records, func(a, b int) bool {
		if records[a].UpdatedAt.Equal(records[b].UpdatedAt) {
			return records[a].ID < records[b].ID
		}
		return records[a].UpdatedAt.After(records[b].UpdatedAt)
	})
	return records, nil
}

func (i *Index) Get(id string) (Record, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	records, err := i.load()
	if err != nil {
		return Record{}, false, err
	}
	for _, record := range records {
		if record.ID == id {
			return record, true, nil
		}
	}
	return Record{}, false, nil
}

// Load is an alias for Get, making the create/list/load index workflow
// explicit at call sites.
func (i *Index) Load(id string) (Record, bool, error) { return i.Get(id) }

func (i *Index) Create(record Record) error {
	if _, ok, err := i.Get(record.ID); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("session %q already exists", record.ID)
	}
	return i.Upsert(record)
}

func (i *Index) Upsert(record Record) error {
	if record.ID == "" {
		return fmt.Errorf("session record requires id")
	}
	if record.Path == "" {
		return fmt.Errorf("session record requires path")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	records, err := i.load()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = now
	}
	found := false
	for index := range records {
		if records[index].ID == record.ID {
			if record.CreatedAt.IsZero() {
				record.CreatedAt = records[index].CreatedAt
			}
			records[index] = record
			found = true
			break
		}
	}
	if !found {
		if record.CreatedAt.IsZero() {
			record.CreatedAt = now
		}
		records = append(records, record)
	}
	return i.save(records)
}

func (i *Index) load() ([]Record, error) {
	data, err := os.ReadFile(i.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file indexFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode session index %s: %w", i.path, err)
	}
	return append([]Record(nil), file.Sessions...), nil
}

func (i *Index) save(records []Record) error {
	if err := os.MkdirAll(filepath.Dir(i.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(indexFile{Sessions: records}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(i.path), ".index-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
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
	return os.Rename(tmpName, i.path)
}
