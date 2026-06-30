package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/session"
)

type Event = agent.Event
type EventSink = agent.EventSink

type SessionConfig struct {
	ProviderName     string
	Model            string
	SystemPrompt     string
	WorkspaceRoot    string
	SessionID        string
	SessionPath      string
	Home             string
	Title            string
	MaxTurns         int
	MaxParallelTools int

	PermissionPolicy coding.PermissionPolicy
	Provider         provider.ModelProvider
	Registry         *ProviderRegistry
	Tools            []agent.Tool
}

type CodingSession struct {
	Harness *agent.Harness
	Store   *session.Store
	Index   *session.Index

	ID            string
	ProviderName  string
	Model         string
	WorkspaceRoot string
	SystemPrompt  string

	mu                sync.Mutex
	record            session.Record
	persistedMessages int
}

func Load(ctx context.Context, cfg SessionConfig) (*CodingSession, error) {
	if cfg.MaxTurns < 0 {
		return nil, fmt.Errorf("max turns must not be negative")
	}
	root, err := ResolveWorkspaceRoot(cfg.WorkspaceRoot)
	if err != nil {
		return nil, err
	}
	paths, err := ResolvePaths(cfg.Home)
	if err != nil {
		return nil, err
	}

	sessionID := strings.TrimSpace(cfg.SessionID)
	path := strings.TrimSpace(cfg.SessionPath)
	if path != "" {
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if sessionID == "" {
			sessionID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
	}
	if sessionID == "" {
		sessionID = newSessionID()
	}
	if filepath.Base(sessionID) != sessionID || sessionID == "." || sessionID == ".." {
		return nil, fmt.Errorf("invalid session id %q", sessionID)
	}
	if path == "" {
		path = filepath.Join(paths.SessionsDir, sessionID+".jsonl")
	}

	store := session.NewStore(path)
	entries, err := store.Load()
	if err != nil {
		return nil, err
	}
	if existingID := entrySessionID(entries); existingID != "" {
		if cfg.SessionID != "" && cfg.SessionID != existingID {
			return nil, fmt.Errorf("session file belongs to %q, not %q", existingID, cfg.SessionID)
		}
		sessionID = existingID
	}

	providerName := strings.ToLower(strings.TrimSpace(cfg.ProviderName))
	model := strings.TrimSpace(cfg.Model)
	existingProvider, existingModel := lastModel(entries)
	if providerName == "" {
		providerName = existingProvider
	}
	if model == "" && (providerName == "" || providerName == existingProvider) {
		model = existingModel
	}

	runtimeProvider := cfg.Provider
	registry := cfg.Registry
	if runtimeProvider == nil {
		if registry == nil {
			registry, err = LoadProviderRegistry(paths)
			if err != nil {
				return nil, err
			}
		}
		created, resolvedName, defaultModel, createErr := registry.Create(ctx, providerName)
		if createErr != nil {
			return nil, createErr
		}
		runtimeProvider = created
		providerName = resolvedName
		if model == "" {
			model = defaultModel
		}
	} else {
		if providerName == "" {
			providerName = DefaultProvider
		}
		if model == "" {
			model = DefaultModel
		}
	}

	systemPrompt, _, err := (SystemPromptBuilder{Base: cfg.SystemPrompt, Root: root, CWD: root}).Build()
	if err != nil {
		return nil, err
	}
	promptHash := SystemPromptHash(systemPrompt)
	reasoning := configuredReasoning(registry, providerName)

	if len(entries) == 0 {
		meta := core.JSONObject{"cwd": root, "root": root, "system_prompt_hash": promptHash}
		if cfg.Title != "" {
			meta["title"] = cfg.Title
		}
		modelEntry := session.NewModelChange(providerName, model)
		modelEntry.Reasoning = reasoning
		modelEntry.Meta = core.JSONObject{"system_prompt_hash": promptHash}
		if err := store.AppendMany([]session.Entry{session.NewSessionInfo(sessionID, meta), modelEntry}); err != nil {
			return nil, err
		}
		entries, err = store.Load()
		if err != nil {
			return nil, err
		}
	} else if providerName != existingProvider || model != existingModel || lastPromptHash(entries) != promptHash {
		modelEntry := session.NewModelChange(providerName, model)
		modelEntry.Reasoning = reasoning
		modelEntry.Meta = core.JSONObject{"system_prompt_hash": promptHash}
		if err := store.Append(modelEntry); err != nil {
			return nil, err
		}
	}

	policy := RecordingPermissionPolicy{Policy: cfg.PermissionPolicy, Store: store}
	tools := cfg.Tools
	if tools == nil {
		tools, err = coding.NewTools(coding.Config{Root: root, PermissionPolicy: policy})
		if err != nil {
			return nil, err
		}
	}
	harness := agent.NewHarness(agent.RunConfig{
		Provider:         runtimeProvider,
		Model:            model,
		System:           systemPrompt,
		Tools:            tools,
		MaxTurns:         cfg.MaxTurns,
		MaxParallelTools: cfg.MaxParallelTools,
	}, session.ReplayMessages(entries))

	now := time.Now().UTC()
	info := firstSessionInfo(entries)
	createdAt := info.CreatedAt
	if createdAt.IsZero() {
		createdAt = info.Time
	}
	record := session.Record{
		ID: sessionID, Path: path, CreatedAt: createdAt, UpdatedAt: now,
		CWD:      coalesce(info.CWD, metaString(info.Meta, "cwd"), root),
		Root:     coalesce(info.Root, metaString(info.Meta, "root"), root),
		Title:    coalesce(cfg.Title, info.Title, metaString(info.Meta, "title")),
		Provider: providerName, Model: model,
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}
	index := session.NewIndex(paths.SessionIndex)
	if err := index.Upsert(record); err != nil {
		return nil, err
	}

	return &CodingSession{
		Harness: harness, Store: store, Index: index, ID: sessionID,
		ProviderName: providerName, Model: model, WorkspaceRoot: root, SystemPrompt: systemPrompt,
		record: record, persistedMessages: len(session.ReplayMessages(entries)),
	}, nil
}

func (s *CodingSession) Prompt(ctx context.Context, prompt string, emit agent.EventSink) error {
	if strings.TrimSpace(prompt) == "" {
		return fmt.Errorf("prompt is required")
	}
	return s.run(func(sink agent.EventSink) error { return s.Harness.Prompt(ctx, prompt, sink) }, emit)
}

func (s *CodingSession) Continue(ctx context.Context, emit agent.EventSink) error {
	return s.run(func(sink agent.EventSink) error { return s.Harness.Continue(ctx, sink) }, emit)
}

func (s *CodingSession) run(runHarness func(agent.EventSink) error, emit agent.EventSink) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	runErr := runHarness(s.auditSink(emit))
	messages := s.Harness.Messages()
	var persistErr error
	if s.persistedMessages < len(messages) {
		persistErr = s.Store.AppendMany(session.MessageEntries(messages[s.persistedMessages:]))
		if persistErr == nil {
			s.persistedMessages = len(messages)
		}
	}
	if persistErr == nil {
		s.record.UpdatedAt = time.Now().UTC()
		persistErr = s.Index.Upsert(s.record)
	}
	return errors.Join(runErr, persistErr)
}

func (s *CodingSession) auditSink(emit agent.EventSink) agent.EventSink {
	return func(event agent.Event) error {
		switch event.Type {
		case agent.EventToolExecutionStart:
			if err := s.Store.Append(session.NewToolStart(event.ToolCall)); err != nil {
				return err
			}
		case agent.EventToolExecutionEnd:
			if err := s.Store.Append(session.NewToolEnd(event.Result)); err != nil {
				return err
			}
		}
		if emit != nil {
			return emit(event)
		}
		return nil
	}
}

func entrySessionID(entries []session.Entry) string {
	for _, entry := range entries {
		if entry.Type == session.EntrySessionInfo {
			return entry.SessionID
		}
	}
	return ""
}

func firstSessionInfo(entries []session.Entry) session.Entry {
	for _, entry := range entries {
		if entry.Type == session.EntrySessionInfo {
			return entry
		}
	}
	return session.Entry{}
}

func lastModel(entries []session.Entry) (string, string) {
	var providerName, model string
	for _, entry := range entries {
		if entry.Type == session.EntryModelChange {
			providerName, model = entry.Provider, entry.Model
		}
	}
	return providerName, model
}

func lastPromptHash(entries []session.Entry) string {
	var hash string
	for _, entry := range entries {
		if entry.Type == session.EntrySessionInfo || entry.Type == session.EntryModelChange {
			if value := metaString(entry.Meta, "system_prompt_hash"); value != "" {
				hash = value
			}
		}
	}
	return hash
}

func configuredReasoning(registry *ProviderRegistry, providerName string) core.JSONObject {
	if registry == nil {
		return nil
	}
	config, ok := registry.Config.Providers[providerName]
	if !ok || (config.ReasoningEffort == "" && config.ReasoningSummary == "") {
		return nil
	}
	result := core.JSONObject{}
	if config.ReasoningEffort != "" {
		result["effort"] = config.ReasoningEffort
	}
	if config.ReasoningSummary != "" {
		result["summary"] = config.ReasoningSummary
	}
	return result
}

func metaString(meta core.JSONObject, key string) string {
	value, _ := meta[key].(string)
	return value
}

func coalesce(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func newSessionID() string {
	var random [6]byte
	if _, err := rand.Read(random[:]); err == nil {
		return "session-" + time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(random[:])
	}
	return fmt.Sprintf("session-%d-%d", time.Now().UTC().UnixNano(), os.Getpid())
}

type SessionInfo struct {
	ID            string
	Title         string
	Provider      string
	Model         string
	WorkspaceRoot string
	SessionPath   string
	CreatedAt     time.Time
}

func (s *CodingSession) Info() SessionInfo {
	return SessionInfo{
		ID:            s.ID,
		Title:         s.record.Title,
		Provider:      s.ProviderName,
		Model:         s.Model,
		WorkspaceRoot: s.WorkspaceRoot,
		SessionPath:   s.record.Path,
		CreatedAt:     s.record.CreatedAt,
	}
}

func (s *CodingSession) Messages() []core.Message {
	return s.Harness.Messages()
}

func ListSessions(ctx context.Context, home string) ([]SessionInfo, error) {
	paths, err := ResolvePaths(home)
	if err != nil {
		return nil, err
	}
	index := session.NewIndex(paths.SessionIndex)
	records, err := index.List()
	if err != nil {
		return nil, err
	}
	var list []SessionInfo
	for _, record := range records {
		list = append(list, SessionInfo{
			ID:            record.ID,
			Title:         record.Title,
			Provider:      record.Provider,
			Model:         record.Model,
			WorkspaceRoot: record.Root,
			SessionPath:   record.Path,
			CreatedAt:     record.CreatedAt,
		})
	}
	return list, nil
}

func LoadLatest(ctx context.Context, cfg SessionConfig) (*CodingSession, error) {
	paths, err := ResolvePaths(cfg.Home)
	if err != nil {
		return nil, err
	}
	index := session.NewIndex(paths.SessionIndex)
	records, err := index.List()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("no sessions found")
	}
	latest := records[0]
	cfg.SessionID = latest.ID
	cfg.SessionPath = latest.Path
	return Load(ctx, cfg)
}

type RunEvent struct {
	AgentEvent *agent.Event
	Err        error
	Done       bool
}

func (s *CodingSession) PromptAsync(ctx context.Context, prompt string) <-chan RunEvent {
	ch := make(chan RunEvent, 1)
	go func() {
		defer close(ch)
		err := s.Prompt(ctx, prompt, func(ev agent.Event) error {
			ch <- RunEvent{AgentEvent: &ev}
			return nil
		})
		ch <- RunEvent{Err: err, Done: true}
	}()
	return ch
}

func (s *CodingSession) ContinueAsync(ctx context.Context) <-chan RunEvent {
	ch := make(chan RunEvent, 1)
	go func() {
		defer close(ch)
		err := s.Continue(ctx, func(ev agent.Event) error {
			ch <- RunEvent{AgentEvent: &ev}
			return nil
		})
		ch <- RunEvent{Err: err, Done: true}
	}()
	return ch
}
