# Pi Agent Go SDK — Specification

## Goal
Create a production-quality Go SDK for the Pi coding agent RPC protocol. The SDK wraps the `pi --mode rpc` subprocess, providing a clean, type-safe Go API for embedding the Pi agent in Go applications.

## Reference
The full RPC protocol spec is in `rpc-protocol.md`. Read it first.

## Package Structure
```
pi-agent-go/
  client.go       — Main Client struct, constructor, lifecycle (Start, Close)
  commands.go     — Command types and send methods
  events.go       — Event types and handler interface
  types.go        — Shared types (Model, Messages, etc.)
  jsonl.go        — JSONL reader/writer (framing, LF delimiter, \r stripping)
  extension_ui.go — Extension UI dialog handling
  client_test.go  — Tests
```

## Requirements

### client.go
- `Client` struct with embedded `*os.Process`, stdin pipe, stdout pipe
- `NewClient(opts ...ClientOption) (*Client, error)` — spawns `pi --mode rpc`
- `ClientOption` functional options: WithProvider, WithModel, WithSessionDir, WithNoSession, WithName, WithWorkDir
- `Start() error` — starts the process + JSONL reader goroutine
- `Close() error` — sends abort, closes stdin, waits for process
- `Send(cmd Command) error` — write JSONL to stdin, return error if closed
- `Responses() <-chan Response` — channel of command responses
- `Events() <-chan Event` — channel of agent events
- Request/response correlation via `id` field (auto-generate UUIDs)
- Context support: `SendContext(ctx, cmd)` with deadline

### commands.go
All command types as Go structs with json tags. Each has a `Type() string` method.
- `PromptCmd`, `SteerCmd`, `FollowUpCmd`, `AbortCmd`
- `NewSessionCmd`, `GetStateCmd`, `GetMessagesCmd`
- `SetModelCmd`, `CycleModelCmd`, `GetAvailableModelsCmd`
- `SetThinkingLevelCmd`, `CycleThinkingLevelCmd`
- `SetSteeringModeCmd`, `SetFollowUpModeCmd`
- `CompactCmd`, `SetAutoCompactionCmd`
- `SetAutoRetryCmd`, `AbortRetryCmd`
- `BashCmd`, `AbortBashCmd`
- `GetSessionStatsCmd`, `ExportHTMLCmd`
- `SwitchSessionCmd`, `ForkCmd`, `CloneCmd`
- `GetForkMessagesCmd`, `GetLastAssistantTextCmd`
- `SetSessionNameCmd`, `GetCommandsCmd`
- Convenience methods on Client: `Prompt(msg)`, `Steer(msg)`, `Abort()`, `Bash(cmd)`, etc.

### events.go
- `EventHandler` interface with methods for each event type
- `BaseEventHandler` with no-op defaults for easy override
- All event structs: AgentStart, AgentEnd, TurnStart, TurnEnd, MessageStart, MessageUpdate, MessageEnd, ToolExecutionStart, ToolExecutionUpdate, ToolExecutionEnd, QueueUpdate, CompactionStart, CompactionEnd, AutoRetryStart, AutoRetryEnd, ExtensionError
- `StreamText(ctx)` helper that filters text_delta events into a string channel

### types.go
- Model, UserMessage, AssistantMessage, ToolResultMessage, BashExecutionMessage
- All content types: TextContent, ThinkingContent, ToolCallContent, ImageContent
- Usage, Cost, ContextUsage, SessionStats
- Thinking level constants
- StreamingBehavior, SteeringMode, FollowUpMode types

### jsonl.go
- `JSONLWriter` wrapping an `io.Writer` with mutex
- `JSONLReader` that properly splits on `\n`, strips optional `\r`
- NOT using `bufio.Scanner` (splits on Unicode separators too)

### extension_ui.go
- `ExtensionUIHandler` interface for handling dialogs
- Auto-respond to fire-and-forget methods (notify, setStatus, etc.) — no response needed
- Block on dialog methods (select, confirm, input, editor) until handler returns
- Timeout support — if request has timeout field, auto-resolve after timeout
- Helper: `WithExtensionUI(handler)` option for Client

### Tests (client_test.go)
- Test that doesn't require pi binary: test type marshaling/unmarshaling, JSONL framing
- Test with real pi if available: basic prompt/response roundtrip
- Use `testing.T` properly, table-driven tests where appropriate

## Style
- Standard Go idioms, no frameworks
- Full godoc comments on every exported type, function, method
- Error wrapping with fmt.Errorf(...%w...)
- Context-aware operations
- No panics in library code
- Use `sync.Mutex` for thread safety where needed
- Go 1.21+ compatibility
