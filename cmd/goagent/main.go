package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/app"
	"github.com/idityage/goagent/internal/tui"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("goagent", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	providerName := flags.String("provider", "", "configured provider name")
	model := flags.String("model", "", "model name")
	system := flags.String("system", "", "base system prompt")
	root := flags.String("cwd", "", "workspace root for coding tools")
	sessionPath := flags.String("session", "", "JSONL session path override")
	sessionID := flags.String("session-id", "", "session ID")
	home := flags.String("home", "", "goagent application directory")
	maxTurns := flags.Int("max-turns", 0, "maximum agent turns; 0 means unlimited")
	maxTools := flags.Int("max-parallel-tools", 4, "maximum parallel tool executions")
	yes := flags.Bool("yes", false, "allow write, edit, and bash tools")
	denyTools := flags.Bool("deny-tools", false, "deny write, edit, and bash tools")
	tuiFlag := flags.Bool("tui", false, "force TUI mode")
	printFlag := flags.Bool("print", false, "force print mode")
	continueFlag := flags.Bool("continue", false, "continue the latest session")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *yes && *denyTools {
		return fmt.Errorf("--yes and --deny-tools cannot be used together")
	}
	if *tuiFlag && *printFlag {
		return fmt.Errorf("--tui and --print cannot be used together")
	}
	prompt := strings.TrimSpace(strings.Join(flags.Args(), " "))

	useTUI := false
	if *tuiFlag {
		useTUI = true
	} else if *printFlag {
		useTUI = false
	} else {
		useTUI = (prompt == "")
	}

	if !useTUI && prompt == "" {
		return fmt.Errorf("prompt is required")
	}

	cfg := app.SessionConfig{
		ProviderName:     *providerName,
		Model:            *model,
		SystemPrompt:     *system,
		WorkspaceRoot:    *root,
		SessionID:        *sessionID,
		SessionPath:      *sessionPath,
		Home:             *home,
		MaxTurns:         *maxTurns,
		MaxParallelTools: *maxTools,
	}

	if useTUI {
		if *continueFlag {
			cfg.SessionID = "latest"
		}
		return tui.Run(ctx, cfg)
	}

	policy := newCLIPermissionPolicy(os.Stdin, os.Stderr, *yes, *denyTools)
	cfg.PermissionPolicy = policy

	var codingSession *app.CodingSession
	var err error
	if *continueFlag {
		codingSession, err = app.LoadLatest(ctx, cfg)
	} else {
		codingSession, err = app.Load(ctx, cfg)
	}
	if err != nil {
		return err
	}
	if err := codingSession.Prompt(ctx, prompt, printEvent); err != nil && ctx.Err() == nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "\n\nsession:", codingSession.Store.Path())
	return nil
}

func printEvent(event agent.Event) error {
	switch event.Type {
	case agent.EventMessageDelta:
		fmt.Print(event.Delta)
	case agent.EventThinkingDelta:
		// Print mode keeps reasoning hidden by default.
	case agent.EventRetry:
		fmt.Fprintf(os.Stderr, "\n[%s]\n", event.Text)
	case agent.EventToolExecutionStart:
		fmt.Fprintf(os.Stderr, "\n[tool start: %s]\n", event.ToolCall.Name)
	case agent.EventToolExecutionEnd:
		status := "ok"
		if !event.Result.OK {
			status = "failed"
		}
		fmt.Fprintf(os.Stderr, "\n[tool end: %s %s]\n", event.Result.Name, status)
	case agent.EventError:
		fmt.Fprintf(os.Stderr, "\n[error: %s]\n", event.Text)
	}
	return nil
}
