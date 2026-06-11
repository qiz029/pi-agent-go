# pi-agent-go

Go SDK for the [Pi coding agent](https://github.com/earendil-works/pi) RPC protocol. Zero external dependencies. Well-documented, fully tested.

```bash
go get github.com/qiz029/pi-agent-go
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"os"

	pi "github.com/qiz029/pi-agent-go"
)

func main() {
	client, err := pi.NewClient(
		pi.WithModel("anthropic", "claude-sonnet-4-20250514"),
		pi.WithNoSession(),
	)
	if err != nil {
		panic(err)
	}
	defer client.Close()

	if err := client.Start(); err != nil {
		panic(err)
	}

	// Stream text output
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		for text := range client.StreamText(ctx) {
			fmt.Print(text)
		}
	}()

	// Send a prompt and wait for completion
	if err := client.Prompt("Write a hello world program in Go"); err != nil {
		panic(err)
	}

	for event := range client.Events() {
		if _, ok := event.(*pi.AgentEndEvent); ok {
			fmt.Println()
			os.Exit(0)
		}
	}
}
```

## Features

### Client Options

```go
client, _ := pi.NewClient(
	pi.WithProvider("anthropic"),
	pi.WithModel("anthropic", "claude-sonnet-4-20250514"),
	pi.WithSessionDir("/path/to/sessions"),
	pi.WithNoSession(),
	pi.WithName("my-work-session"),
	pi.WithWorkDir("/path/to/project"),
	pi.WithSkill("~/.pi/agent/skills/brave-search"),
	pi.WithSkill("./my-project-skills"),
	pi.WithEnv("ANTHROPIC_API_KEY", os.Getenv("ANTHROPIC_API_KEY")),
	pi.WithEventHandler(myHandler),
	pi.WithExtensionUI(myUIHandler),
)
```

### Sending Commands

All 27 RPC commands have convenience methods:

```go
// Prompting
client.Prompt("Hello, world!")
client.PromptContext(ctx, "Do something")
client.Steer("Stop and do this instead")
client.FollowUp("After you finish, also do this")
client.Abort()

// Session management
client.NewSession()
client.SwitchSession("/path/to/session.jsonl")
client.Fork("entry-id")
client.Clone()
client.SetSessionName("my-work")

// Model control
client.SetModel("anthropic", "claude-opus-4-20250514")
client.CycleModel()
client.SetThinkingLevel(pi.ThinkingHigh)
client.CycleThinkingLevel()

// Queue modes
client.SetSteeringMode(pi.SteeringOneAtATime)
client.SetFollowUpMode(pi.FollowUpAll)

// Compaction
client.Compact()
client.SetAutoCompaction(true)

// Retry
client.SetAutoRetry(true)
client.AbortRetry()

// Bash execution
result, _ := client.Bash("ls -la")
fmt.Println(result.Output, result.ExitCode)
client.AbortBash()

// Information
state, _ := client.GetState()
models, _ := client.GetAvailableModels()
messages, _ := client.GetMessages()
stats, _ := client.GetSessionStats()
text, _ := client.GetLastAssistantText()
path, _ := client.ExportHTML("/tmp/session.html")
forks, _ := client.GetForkMessages()
cmds, _ := client.GetCommands()
```

### Handling Events

```go
type MyHandler struct {
	pi.BaseEventHandler // embed for no-op defaults
}

func (h *MyHandler) OnMessageUpdate(event *pi.MessageUpdateEvent) {
	delta := event.AssistantMessageEvent
	if td, ok := delta.Value.(*pi.TextDeltaEvent); ok {
		fmt.Print(td.Delta)
	}
}

func (h *MyHandler) OnAgentEnd(event *pi.AgentEndEvent) {
	fmt.Println("\nAgent finished!")
}
```

### Streaming Text

```go
for text := range client.StreamText(ctx) {
	fmt.Print(text)
}
```

### Extension UI Dialogs

```go
type MyUI struct{}

func (u *MyUI) HandleSelect(req *pi.ExtensionUIRequest) string {
	fmt.Printf("Pi asks: %s\n", req.Title)
	for i, opt := range req.Options {
		fmt.Printf("  %d) %s\n", i+1, opt)
	}
	var choice int
	fmt.Scan(&choice)
	return req.Options[choice-1]
}

func (u *MyUI) HandleConfirm(req *pi.ExtensionUIRequest) bool {
	fmt.Printf("%s\n%s [y/N]: ", req.Title, req.Message)
	var answer string
	fmt.Scan(&answer)
	return answer == "y"
}

client, _ := pi.NewClient(pi.WithExtensionUI(&MyUI{}))
```

### Raw Commands & Response Correlation

```go
// Send with auto-generated UUID
respChan, _ := client.SendContext(ctx, pi.NewPromptCmd("Hello"))

// Or with explicit ID
cmd := pi.NewPromptCmd("Hello")
cmd.SetID("my-request-1")
client.Send(cmd)

// Read response
resp := <-respChan
if !resp.Success {
	fmt.Printf("Error: %s\n", resp.Error)
}
```

## Skills

Skills are reusable capability packages loaded at startup. Pi auto-discovers skills from `~/.pi/agent/skills/`, `.pi/skills/`, and package directories. You can explicitly inject additional skills with `WithSkill`:

```go
client, _ := pi.NewClient(
    // Built-in skills (auto-discovered from ~/.pi/agent/skills/)
    // Explicit skill paths:
    pi.WithSkill("~/.pi/agent/skills/brave-search"),
    pi.WithSkill("./my-project-skills/custom-tools"),
)
```

Once loaded, skills are available as `/skill:name` commands. The agent invokes them on-demand based on task matching.

See [Pi Skills Documentation](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md).

## Session Management

### Starting fresh

By default, Pi persists sessions as JSONL files in `~/.pi/sessions/`. Use `WithSessionDir` to customize, or `WithNoSession` for transient sessions:

```go
client, _ := pi.NewClient(
    pi.WithSessionDir("/home/user/work-sessions"),
    pi.WithName("bugfix-2026-06"),
)
```

### Resuming a session

To restart a previous session, use `SwitchSession` after starting:

```go
client.Start()

// Load a specific session file
client.SwitchSession("/home/user/work-sessions/session-abc123.jsonl")

// Get current session info
state, _ := client.GetState()
fmt.Println(state.SessionFile, state.SessionName)

// Continue the conversation
client.Prompt("Continue where we left off")
```

### Session operations

```go
client.NewSession()                           // Start fresh
client.Fork("entry-id")                       // Branch from a message
client.Clone()                                // Duplicate current branch
client.SetSessionName("my-work")             // Name the session
client.GetForkMessages()                      // List forkable messages
client.ExportHTML("/tmp/session.html")        // Export for sharing
client.GetSessionStats()                      // Token usage & cost
```

## API Overview

| File | Purpose |
|------|---------|
| `client.go` | Client lifecycle, command sending, response/event channels |
| `commands.go` | 31 command types + `Response` + constructors |
| `events.go` | 16 event types + `EventHandler` interface + `StreamText` |
| `types.go` | Model, messages, content blocks, usage, cost types |
| `jsonl.go` | Strict JSONL framing (LF only, no Unicode separator issues) |
| `extension_ui.go` | Extension UI dialog protocol (select, confirm, input, editor) |

## Testing

```bash
go test ./...        # 25 table-driven tests
go build ./...       # zero warnings
go vet ./...         # zero warnings
```

## License

MIT

## Related

- [Pi coding agent](https://github.com/earendil-works/pi) — the upstream agent
- [RPC protocol docs](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/rpc.md) — full protocol reference
