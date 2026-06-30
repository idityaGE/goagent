package session

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/idityage/goagent/core"
)

type EntryType string

const (
	EntrySessionInfo        EntryType = "session_info"
	EntryModelChange        EntryType = "model_change"
	EntryMessage            EntryType = "message"
	EntryToolEvent          EntryType = "tool_event"
	EntryPermissionDecision EntryType = "permission_decision"
	EntrySummary            EntryType = "summary"
	EntryCheckpoint         EntryType = "checkpoint"
)

type Entry struct {
	Type       EntryType       `json:"type"`
	Time       time.Time       `json:"time"`
	SessionID  string          `json:"session_id,omitempty"`
	CreatedAt  time.Time       `json:"created_at,omitempty"`
	CWD        string          `json:"cwd,omitempty"`
	Root       string          `json:"root,omitempty"`
	Title      string          `json:"title,omitempty"`
	Model      string          `json:"model,omitempty"`
	Provider   string          `json:"provider,omitempty"`
	Reasoning  core.JSONObject `json:"reasoning,omitempty"`
	Message    *core.Message   `json:"message,omitempty"`
	ToolEvent  *ToolEvent      `json:"tool_event,omitempty"`
	Permission *Permission     `json:"permission,omitempty"`
	Meta       core.JSONObject `json:"meta,omitempty"`
}

type ToolEvent struct {
	Phase    string           `json:"phase"`
	ToolCall *core.ToolCall   `json:"tool_call,omitempty"`
	Result   *core.ToolResult `json:"result,omitempty"`
}

type Permission struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	Command string `json:"command,omitempty"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason,omitempty"`
}

func NewSessionInfo(sessionID string, meta core.JSONObject) Entry {
	now := time.Now().UTC()
	entry := Entry{Type: EntrySessionInfo, Time: now, CreatedAt: now, SessionID: sessionID, Meta: cloneObject(meta)}
	entry.CWD, _ = stringValue(meta, "cwd")
	entry.Root, _ = stringValue(meta, "root")
	entry.Title, _ = stringValue(meta, "title")
	return entry
}

func NewModelChange(providerName, model string) Entry {
	return Entry{Type: EntryModelChange, Time: time.Now().UTC(), Provider: providerName, Model: model}
}

func NewMessage(message core.Message) Entry {
	msg := message
	return Entry{Type: EntryMessage, Time: time.Now().UTC(), Message: &msg}
}

func NewToolStart(call core.ToolCall) Entry {
	copy := call
	return Entry{Type: EntryToolEvent, Time: time.Now().UTC(), ToolEvent: &ToolEvent{Phase: "start", ToolCall: &copy}}
}

func NewToolEnd(result core.ToolResult) Entry {
	copy := result
	return Entry{Type: EntryToolEvent, Time: time.Now().UTC(), ToolEvent: &ToolEvent{Phase: "end", Result: &copy}}
}

func NewPermissionDecision(action, path, command string, allowed bool, reason string) Entry {
	return Entry{
		Type:       EntryPermissionDecision,
		Time:       time.Now().UTC(),
		Permission: &Permission{Action: action, Path: path, Command: command, Allowed: allowed, Reason: reason},
	}
}

// NewSummary records a compacted transcript message. Summary entries affect
// replay; audit entries such as tool and permission events do not.
func NewSummary(message core.Message, meta core.JSONObject) Entry {
	copy := message
	return Entry{Type: EntrySummary, Time: time.Now().UTC(), Message: &copy, Meta: cloneObject(meta)}
}

func NewCheckpoint(meta core.JSONObject) Entry {
	return Entry{Type: EntryCheckpoint, Time: time.Now().UTC(), Meta: cloneObject(meta)}
}

func (e Entry) Validate() error {
	switch e.Type {
	case EntrySessionInfo:
		if e.SessionID == "" {
			return fmt.Errorf("session_info entry requires session_id")
		}
	case EntryModelChange:
		if e.Provider == "" {
			return fmt.Errorf("model_change entry requires provider")
		}
		if e.Model == "" {
			return fmt.Errorf("model_change entry requires model")
		}
	case EntryMessage:
		if e.Message == nil {
			return fmt.Errorf("message entry requires message")
		}
	case EntryToolEvent:
		if e.ToolEvent == nil || (e.ToolEvent.Phase != "start" && e.ToolEvent.Phase != "end") {
			return fmt.Errorf("tool_event entry requires phase start or end")
		}
		if e.ToolEvent.Phase == "start" && e.ToolEvent.ToolCall == nil {
			return fmt.Errorf("tool_event start requires tool_call")
		}
		if e.ToolEvent.Phase == "end" && e.ToolEvent.Result == nil {
			return fmt.Errorf("tool_event end requires result")
		}
	case EntryPermissionDecision:
		if e.Permission == nil || e.Permission.Action == "" {
			return fmt.Errorf("permission_decision entry requires permission action")
		}
	case EntrySummary:
		if e.Message == nil {
			return fmt.Errorf("summary entry requires message")
		}
	case EntryCheckpoint:
	default:
		return fmt.Errorf("unknown session entry type %q", e.Type)
	}
	return nil
}

func stringValue(object core.JSONObject, key string) (string, bool) {
	if object == nil {
		return "", false
	}
	value, ok := object[key].(string)
	return value, ok
}

func (e Entry) MarshalJSONLine() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	return json.Marshal(e)
}

func cloneObject(in core.JSONObject) core.JSONObject {
	if in == nil {
		return nil
	}
	out := make(core.JSONObject, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
