package main

import (
	"context"
	"fmt"
	"os"

	"github.com/idityage/goagent/app"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/internal/tui"
	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/providers/fake"
)

func main() {
	// 1. Script the model provider responses for your manual turns:
	modelProvider := fake.New(
		// Turn 1 Response
		[]provider.Event{
			provider.ResponseStart("fake-model"),
			provider.ResponseEnd(core.NewAssistantMessage("Hello! I am a fake provider. Ask me to make changes and I will trigger a tool call.", nil), "stop"),
		},
		// Turn 2 Response (Tool Call write file)
		[]provider.Event{
			provider.ResponseStart("fake-model"),
			provider.ResponseEnd(core.NewAssistantMessage("I will now write a test file.", []core.ToolCall{
				{
					ID:   "call-write-fake",
					Name: "write",
					Arguments: core.JSONObject{
						"path":    "demo_file.txt",
						"content": "Hello from fake provider!",
					},
				},
			}), "tool_calls"),
		},
		// Turn 3 Response (Acknowledge successful write)
		[]provider.Event{
			provider.ResponseStart("fake-model"),
			provider.ResponseEnd(core.NewAssistantMessage("I have successfully written the file!", nil), "stop"),
		},
	)

	// 2. Setup config with the fake provider injected
	cfg := app.SessionConfig{
		Home:             os.TempDir(),
		WorkspaceRoot:    os.TempDir(),
		ProviderName:     "fake",
		Model:            "fake-model",
		Provider:         modelProvider,
		MaxParallelTools: 1,
	}

	fmt.Println("Launching TUI with Mock Provider...")
	if err := tui.Run(context.Background(), cfg); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
