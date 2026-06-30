package coding

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/aymanbagabas/go-udiff"
	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/internal/textlimit"
)

func NewTools(config Config) ([]agent.Tool, error) {
	cfg, err := config.withDefaults()
	if err != nil {
		return nil, err
	}
	return []agent.Tool{
		readTool(cfg),
		writeTool(cfg),
		editTool(cfg),
		bashTool(cfg),
	}, nil
}

func readTool(cfg Config) agent.Tool {
	return agent.Tool{
		Spec: core.ToolSpec{
			Name:        "read",
			Description: "Read a UTF-8 text file or supported image inside the workspace. Text output is truncated; use offset and limit for large files.",
			InputSchema: core.JSONObject{
				"type": "object",
				"properties": core.JSONObject{
					"path":   core.JSONObject{"type": "string", "description": "Path to the file to read"},
					"offset": core.JSONObject{"type": "integer", "description": "1-indexed starting line; 0 means the start"},
					"limit":  core.JSONObject{"type": "integer", "description": "Maximum number of lines"},
				},
				"required": []string{"path"},
			},
			PromptSnippet:    "Read file contents",
			PromptGuidelines: []string{"Use read to examine files instead of shelling out to cat or sed."},
		},
		Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
			rawPath, err := stringArg(call.Arguments, "path")
			if err != nil {
				return core.ToolResult{}, err
			}
			path, err := resolveContained(cfg.Root, rawPath, true)
			if err != nil {
				return core.ToolResult{}, err
			}
			if err := cfg.allow(ctx, PermissionRequest{
				Action:     ActionRead,
				Path:       path,
				ToolName:   "read",
				ToolCallID: call.ID,
			}); err != nil {
				return core.ToolResult{}, err
			}
			offset, hasOffset, err := optionalIntArg(call.Arguments, "offset")
			if err != nil {
				return core.ToolResult{}, err
			}
			limit, hasLimit, err := optionalIntArg(call.Arguments, "limit")
			if err != nil {
				return core.ToolResult{}, err
			}
			if hasOffset && offset < 0 {
				return core.ToolResult{}, ToolInputError{Message: "offset must be at least 0"}
			}
			if hasLimit && limit < 1 {
				return core.ToolResult{}, ToolInputError{Message: "limit must be at least 1"}
			}
			info, err := os.Stat(path)
			if err != nil {
				return core.ToolResult{}, err
			}
			if info.IsDir() {
				return core.ToolResult{}, ToolInputError{Message: "path is a directory: " + path}
			}
			if mimeType := supportedImage(path); mimeType != "" {
				data, err := os.ReadFile(path)
				if err != nil {
					return core.ToolResult{}, err
				}
				return core.ToolResult{
					ToolCallID: call.ID,
					Name:       "read",
					OK:         true,
					Content:    "Read image file [" + mimeType + "]",
					Data: core.JSONObject{
						"path":         path,
						"mime_type":    mimeType,
						"bytes":        len(data),
						"image_base64": base64.StdEncoding.EncodeToString(data),
					},
				}, nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return core.ToolResult{}, err
			}
			text := string(data)
			lines := strings.Split(text, "\n")
			start := 0
			if hasOffset && offset > 0 {
				start = offset - 1
			}
			if start >= len(lines) {
				return core.ToolResult{}, ToolInputError{Message: fmt.Sprintf("offset %d is beyond end of file (%d lines total)", offset, len(lines))}
			}
			end := len(lines)
			userLimited := false
			if hasLimit && start+limit < end {
				end = start + limit
				userLimited = true
			}
			selected := strings.Join(lines[start:end], "\n")
			trunc := textlimit.Head(selected, cfg.MaxOutputLines, cfg.MaxOutputBytes)
			output := trunc.Content
			startDisplay := start + 1
			if trunc.FirstLineExceedsLimit {
				output = fmt.Sprintf("[Line %d exceeds %d byte limit. Use bash or offset/limit to inspect smaller content.]", startDisplay, cfg.MaxOutputBytes)
			} else if trunc.Truncated {
				endDisplay := startDisplay + trunc.OutputLines - 1
				output += fmt.Sprintf("\n\n[Showing lines %d-%d of %d. Use offset=%d to continue.]", startDisplay, endDisplay, len(lines), endDisplay+1)
			} else if userLimited {
				next := end + 1
				remaining := len(lines) - end
				output += fmt.Sprintf("\n\n[%d more lines in file. Use offset=%d to continue.]", remaining, next)
			}
			return core.ToolResult{
				ToolCallID: call.ID,
				Name:       "read",
				OK:         true,
				Content:    output,
				Data:       core.JSONObject{"path": path, "truncation": trunc},
			}, nil
		},
	}
}

func writeTool(cfg Config) agent.Tool {
	return agent.Tool{
		Spec: core.ToolSpec{
			Name:        "write",
			Description: "Create or overwrite a UTF-8 text file inside the workspace, creating parent directories as needed.",
			InputSchema: core.JSONObject{
				"type": "object",
				"properties": core.JSONObject{
					"path":    core.JSONObject{"type": "string"},
					"content": core.JSONObject{"type": "string"},
				},
				"required": []string{"path", "content"},
			},
			PromptSnippet:    "Create or overwrite files",
			PromptGuidelines: []string{"Use write only for new files or complete rewrites."},
		},
		Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
			rawPath, err := stringArg(call.Arguments, "path")
			if err != nil {
				return core.ToolResult{}, err
			}
			content, err := stringArg(call.Arguments, "content")
			if err != nil {
				return core.ToolResult{}, err
			}
			path, err := resolveContained(cfg.Root, rawPath, false)
			if err != nil {
				return core.ToolResult{}, err
			}
			var previewKind PermissionPreviewKind = PreviewText
			var preview string = content
			if _, err := os.Stat(path); err == nil {
				if oldData, err := os.ReadFile(path); err == nil {
					previewKind = PreviewDiff
					preview = udiff.Unified(path, path, string(oldData), content)
				}
			}
			req := PermissionRequest{
				Action:      ActionWrite,
				Path:        path,
				PreviewKind: previewKind,
				Preview:     preview,
				ToolName:    "write",
				ToolCallID:  call.ID,
			}
			if err := cfg.allow(ctx, req); err != nil {
				return core.ToolResult{}, err
			}
			lock := fileLock(path)
			lock.Lock()
			defer lock.Unlock()
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return core.ToolResult{}, err
			}
			if err := atomicWrite(path, []byte(content)); err != nil {
				return core.ToolResult{}, err
			}
			return core.ToolResult{
				ToolCallID: call.ID,
				Name:       "write",
				OK:         true,
				Content:    "Successfully wrote to " + path + ".",
				Data:       core.JSONObject{"path": path, "characters": len([]rune(content))},
			}, nil
		},
	}
}

func editTool(cfg Config) agent.Tool {
	return agent.Tool{
		Spec: core.ToolSpec{
			Name:        "edit",
			Description: "Edit one UTF-8 file using exact, unique, non-overlapping text replacements.",
			InputSchema: core.JSONObject{
				"type": "object",
				"properties": core.JSONObject{
					"path": core.JSONObject{"type": "string"},
					"edits": core.JSONObject{
						"type": "array",
						"items": core.JSONObject{
							"type": "object",
							"properties": core.JSONObject{
								"oldText": core.JSONObject{"type": "string"},
								"newText": core.JSONObject{"type": "string"},
							},
							"required": []string{"oldText", "newText"},
						},
					},
				},
				"required": []string{"path", "edits"},
			},
			PromptSnippet: "Make precise file edits with exact text replacement",
			PromptGuidelines: []string{
				"Use edit for precise changes.",
				"Every oldText must match exactly once in the original file.",
				"Use one edit call with multiple entries for separate changes in the same file.",
			},
		},
		Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
			rawPath, err := stringArg(call.Arguments, "path")
			if err != nil {
				return core.ToolResult{}, err
			}
			path, err := resolveContained(cfg.Root, rawPath, true)
			if err != nil {
				return core.ToolResult{}, err
			}
			edits, err := parseEdits(call.Arguments)
			if err != nil {
				return core.ToolResult{}, err
			}
			info, err := os.Stat(path)
			if err != nil {
				return core.ToolResult{}, err
			}
			if info.IsDir() {
				return core.ToolResult{}, ToolInputError{Message: "could not edit file; path is a directory: " + path}
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return core.ToolResult{}, err
			}
			raw := string(data)
			bom := ""
			content := raw
			if strings.HasPrefix(content, "\ufeff") {
				bom = "\ufeff"
				content = strings.TrimPrefix(content, "\ufeff")
			}
			base := normalizeLF(content)
			updated, err := applyEdits(base, edits, path)
			if err != nil {
				return core.ToolResult{}, err
			}
			patch := udiff.Unified(path, path, base, updated)

			req := PermissionRequest{
				Action:      ActionEdit,
				Path:        path,
				PreviewKind: PreviewDiff,
				Preview:     patch,
				ToolName:    "edit",
				ToolCallID:  call.ID,
			}
			if err := cfg.allow(ctx, req); err != nil {
				return core.ToolResult{}, err
			}

			lock := fileLock(path)
			lock.Lock()
			defer lock.Unlock()
			ending := detectLineEnding(content)
			final := bom + restoreLineEndings(updated, ending)
			if err := atomicWrite(path, []byte(final)); err != nil {
				return core.ToolResult{}, err
			}
			firstChanged := firstChangedLine(base, updated)
			return core.ToolResult{
				ToolCallID: call.ID,
				Name:       "edit",
				OK:         true,
				Content:    fmt.Sprintf("Successfully replaced %d block(s) in %s.", len(edits), path),
				Data: core.JSONObject{
					"path":               path,
					"edits":              len(edits),
					"patch":              patch,
					"first_changed_line": firstChanged,
				},
			}, nil
		},
	}
}

func bashTool(cfg Config) agent.Tool {
	return agent.Tool{
		Spec: core.ToolSpec{
			Name:        "bash",
			Description: "Execute a bash command in the workspace root. Combined stdout and stderr are returned and tail-truncated.",
			InputSchema: core.JSONObject{
				"type": "object",
				"properties": core.JSONObject{
					"command": core.JSONObject{"type": "string"},
					"timeout": core.JSONObject{"type": "number", "description": "Timeout in seconds"},
				},
				"required": []string{"command"},
			},
			PromptSnippet: "Execute bash commands",
		},
		Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
			command, err := stringArg(call.Arguments, "command")
			if err != nil {
				return core.ToolResult{}, err
			}
			timeout, hasTimeout, err := optionalFloatArg(call.Arguments, "timeout")
			if err != nil {
				return core.ToolResult{}, err
			}
			if hasTimeout && timeout <= 0 {
				return core.ToolResult{}, ToolInputError{Message: "timeout must be greater than 0"}
			}
			req := PermissionRequest{
				Action:      ActionBash,
				Command:     command,
				PreviewKind: PreviewCommand,
				Preview:     command,
				ToolName:    "bash",
				ToolCallID:  call.ID,
			}
			if err := cfg.allow(ctx, req); err != nil {
				return core.ToolResult{}, err
			}
			runCtx := ctx
			cancel := func() {}
			if hasTimeout {
				runCtx, cancel = context.WithTimeout(ctx, time.Duration(timeout*float64(time.Second)))
			}
			defer cancel()
			shellCommand := command
			prefixApplied := false
			if strings.TrimSpace(cfg.ShellCommandPrefix) != "" {
				shellCommand = strings.TrimSpace(cfg.ShellCommandPrefix) + "\n" + command
				prefixApplied = true
			}
			start := time.Now()
			output, exitCode, timedOut, cancelled, err := runShell(runCtx, cfg.Root, shellCommand)
			if err != nil && exitCode == 0 && !timedOut && !cancelled {
				return core.ToolResult{}, err
			}
			trunc := textlimit.Tail(output, cfg.MaxOutputLines, cfg.MaxOutputBytes)
			content := trunc.Content
			if content == "" {
				content = "(no output)"
			}
			fullOutputPath := ""
			if trunc.Truncated {
				fullOutputPath = writeTempOutput(cfg.TempDir, output)
				content += "\n\n[Output truncated. Full output: " + fullOutputPath + "]"
			}
			status := ""
			if timedOut {
				status = "Command timed out"
				if hasTimeout {
					status = fmt.Sprintf("Command timed out after %g seconds", timeout)
				}
			} else if cancelled {
				status = "Command cancelled"
			} else if exitCode != 0 {
				status = "Command exited with code " + strconv.Itoa(exitCode)
			}
			if status != "" {
				content += "\n\n" + status
			}
			ok := exitCode == 0 && !timedOut && !cancelled
			return core.ToolResult{
				ToolCallID: call.ID,
				Name:       "bash",
				OK:         ok,
				Content:    content,
				Error:      mapError(ok, status),
				Data: core.JSONObject{
					"command":                      command,
					"exit_code":                    exitCode,
					"timed_out":                    timedOut,
					"cancelled":                    cancelled,
					"duration_seconds":             time.Since(start).Seconds(),
					"truncation":                   trunc,
					"full_output_path":             fullOutputPath,
					"shell_command_prefix_applied": prefixApplied,
				},
			}, nil
		},
	}
}

func supportedImage(path string) string {
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if i := strings.Index(mimeType, ";"); i >= 0 {
		mimeType = mimeType[:i]
	}
	switch mimeType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return mimeType
	default:
		return ""
	}
}

func atomicWrite(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

type edit struct {
	OldText string
	NewText string
}

func parseEdits(args core.JSONObject) ([]edit, error) {
	value := args["edits"]
	if text, ok := value.(string); ok {
		var parsed []map[string]string
		if err := json.Unmarshal([]byte(text), &parsed); err == nil {
			value = parsed
		}
	}
	var rawItems []any
	switch v := value.(type) {
	case []any:
		rawItems = v
	case []map[string]string:
		for _, item := range v {
			rawItems = append(rawItems, item)
		}
	default:
		return nil, ToolInputError{Message: "edits must contain at least one replacement"}
	}
	if len(rawItems) == 0 {
		return nil, ToolInputError{Message: "edits must contain at least one replacement"}
	}
	edits := make([]edit, 0, len(rawItems))
	for i, item := range rawItems {
		m, ok := item.(map[string]any)
		if !ok {
			if typed, ok := item.(map[string]string); ok {
				m = map[string]any{"oldText": typed["oldText"], "newText": typed["newText"]}
			} else {
				return nil, ToolInputError{Message: fmt.Sprintf("edits[%d] must be an object", i)}
			}
		}
		oldText, oldOK := m["oldText"].(string)
		newText, newOK := m["newText"].(string)
		if !oldOK || !newOK {
			return nil, ToolInputError{Message: fmt.Sprintf("edits[%d].oldText and edits[%d].newText must be strings", i, i)}
		}
		edits = append(edits, edit{OldText: oldText, NewText: newText})
	}
	return edits, nil
}

type span struct {
	start int
	end   int
	text  string
}

func applyEdits(content string, edits []edit, path string) (string, error) {
	spans := make([]span, 0, len(edits))
	for i, edit := range edits {
		oldText := normalizeLF(edit.OldText)
		if oldText == "" {
			return "", ToolInputError{Message: fmt.Sprintf("edits[%d].oldText must not be empty", i)}
		}
		count := strings.Count(content, oldText)
		if count == 0 {
			return "", ToolInputError{Message: fmt.Sprintf("could not find edits[%d] in %s", i, path)}
		}
		if count > 1 {
			return "", ToolInputError{Message: fmt.Sprintf("found %d occurrences of edits[%d] in %s; oldText must be unique", count, i, path)}
		}
		start := strings.Index(content, oldText)
		spans = append(spans, span{start: start, end: start + len(oldText), text: normalizeLF(edit.NewText)})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return "", ToolInputError{Message: "edits must not overlap"}
		}
	}
	var out strings.Builder
	last := 0
	for _, span := range spans {
		out.WriteString(content[last:span.start])
		out.WriteString(span.text)
		last = span.end
	}
	out.WriteString(content[last:])
	updated := out.String()
	if updated == content {
		return "", ToolInputError{Message: "edits would not change " + path}
	}
	return updated, nil
}

func firstChangedLine(oldText, newText string) int {
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")
	n := min(len(newLines), len(oldLines))
	for i := range n {
		if oldLines[i] != newLines[i] {
			return i + 1
		}
	}
	if len(oldLines) != len(newLines) {
		return n + 1
	}
	return 0
}

func runShell(ctx context.Context, root, command string) (string, int, bool, bool, error) {
	cmd := exec.CommandContext(ctx, "bash", "-lc", command)
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		return "", 0, false, false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		err = <-done
	}
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	timedOut := ctx.Err() == context.DeadlineExceeded
	cancelled := ctx.Err() == context.Canceled
	return output.String(), exitCode, timedOut, cancelled, err
}

func writeTempOutput(dir, content string) string {
	file, err := os.CreateTemp(dir, "goagent-output-*.log")
	if err != nil {
		return ""
	}
	defer file.Close()
	_, _ = file.WriteString(content)
	return file.Name()
}

func mapError(ok bool, status string) string {
	if ok {
		return ""
	}
	return status
}
