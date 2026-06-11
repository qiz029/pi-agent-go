package piagent

import (
	"context"
	"encoding/json"
)

// EventHandler is the interface for handling agent events. Implement this interface
// to receive callbacks for each event type. All methods are called synchronously
// from the event processing goroutine.
type EventHandler interface {
	// OnAgentStart is called when the agent begins processing.
	OnAgentStart(event *AgentStartEvent)
	// OnAgentEnd is called when the agent completes. Contains all generated messages.
	OnAgentEnd(event *AgentEndEvent)
	// OnTurnStart is called when a new turn begins.
	OnTurnStart(event *TurnStartEvent)
	// OnTurnEnd is called when a turn completes.
	OnTurnEnd(event *TurnEndEvent)
	// OnMessageStart is called when a message begins.
	OnMessageStart(event *MessageStartEvent)
	// OnMessageUpdate is called during streaming with partial content.
	OnMessageUpdate(event *MessageUpdateEvent)
	// OnMessageEnd is called when a message completes.
	OnMessageEnd(event *MessageEndEvent)
	// OnToolExecutionStart is called when a tool begins execution.
	OnToolExecutionStart(event *ToolExecutionStartEvent)
	// OnToolExecutionUpdate is called during tool execution with streaming output.
	OnToolExecutionUpdate(event *ToolExecutionUpdateEvent)
	// OnToolExecutionEnd is called when a tool completes execution.
	OnToolExecutionEnd(event *ToolExecutionEndEvent)
	// OnQueueUpdate is called when the pending steering/follow-up queue changes.
	OnQueueUpdate(event *QueueUpdateEvent)
	// OnCompactionStart is called when compaction begins.
	OnCompactionStart(event *CompactionStartEvent)
	// OnCompactionEnd is called when compaction completes.
	OnCompactionEnd(event *CompactionEndEvent)
	// OnAutoRetryStart is called when auto-retry begins.
	OnAutoRetryStart(event *AutoRetryStartEvent)
	// OnAutoRetryEnd is called when auto-retry completes.
	OnAutoRetryEnd(event *AutoRetryEndEvent)
	// OnExtensionError is called when an extension throws an error.
	OnExtensionError(event *ExtensionErrorEvent)
}

// BaseEventHandler provides no-op default implementations for all EventHandler methods.
// Embed this in your handler to only override the events you care about.
type BaseEventHandler struct{}

func (BaseEventHandler) OnAgentStart(*AgentStartEvent)             {}
func (BaseEventHandler) OnAgentEnd(*AgentEndEvent)                 {}
func (BaseEventHandler) OnTurnStart(*TurnStartEvent)               {}
func (BaseEventHandler) OnTurnEnd(*TurnEndEvent)                   {}
func (BaseEventHandler) OnMessageStart(*MessageStartEvent)         {}
func (BaseEventHandler) OnMessageUpdate(*MessageUpdateEvent)       {}
func (BaseEventHandler) OnMessageEnd(*MessageEndEvent)             {}
func (BaseEventHandler) OnToolExecutionStart(*ToolExecutionStartEvent) {}
func (BaseEventHandler) OnToolExecutionUpdate(*ToolExecutionUpdateEvent) {}
func (BaseEventHandler) OnToolExecutionEnd(*ToolExecutionEndEvent)     {}
func (BaseEventHandler) OnQueueUpdate(*QueueUpdateEvent)           {}
func (BaseEventHandler) OnCompactionStart(*CompactionStartEvent)   {}
func (BaseEventHandler) OnCompactionEnd(*CompactionEndEvent)       {}
func (BaseEventHandler) OnAutoRetryStart(*AutoRetryStartEvent)     {}
func (BaseEventHandler) OnAutoRetryEnd(*AutoRetryEndEvent)         {}
func (BaseEventHandler) OnExtensionError(*ExtensionErrorEvent)     {}

// Event is the unified event type used on the Events() channel. It contains the
// raw JSON for custom processing plus a discriminator.
type Event struct {
	// Type is the event type discriminator.
	Type string `json:"type"`
	// Raw is the raw JSON of the event for custom unmarshaling.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON implements custom unmarshaling, capturing the raw JSON.
func (e *Event) UnmarshalJSON(data []byte) error {
	type alias Event
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*e = Event(a)
	e.Raw = data
	return nil
}

// AgentStartEvent is emitted when the agent begins processing a prompt.
type AgentStartEvent struct {
	Type string `json:"type"`
}

// AgentEndEvent is emitted when the agent completes. Contains all messages generated
// during this run.
type AgentEndEvent struct {
	Type     string    `json:"type"`
	Messages []Message `json:"messages"`
}

// TurnStartEvent is emitted when a new turn begins.
type TurnStartEvent struct {
	Type string `json:"type"`
}

// TurnEndEvent is emitted when a turn completes. A turn consists of one assistant
// response plus any resulting tool calls and results.
type TurnEndEvent struct {
	Type        string        `json:"type"`
	Message     Message       `json:"message"`
	ToolResults []Message     `json:"toolResults,omitempty"`
}

// MessageStartEvent is emitted when a message begins.
type MessageStartEvent struct {
	Type    string  `json:"type"`
	Message Message `json:"message"`
}

// MessageUpdateEvent is emitted during streaming of assistant messages. Contains
// both the partial message and the streaming delta event.
type MessageUpdateEvent struct {
	Type                 string                `json:"type"`
	Message              Message               `json:"message"`
	AssistantMessageEvent *AssistantMessageEvent `json:"assistantMessageEvent,omitempty"`
}

// MessageEndEvent is emitted when a message completes.
type MessageEndEvent struct {
	Type    string  `json:"type"`
	Message Message `json:"message"`
}

// ToolExecutionStartEvent is emitted when a tool begins execution.
type ToolExecutionStartEvent struct {
	Type       string          `json:"type"`
	ToolCallID string          `json:"toolCallId"`
	ToolName   string          `json:"toolName"`
	Args       json.RawMessage `json:"args"`
}

// ToolExecutionUpdateEvent is emitted during tool execution with streaming output.
// The PartialResult contains the accumulated output so far (not just the delta).
type ToolExecutionUpdateEvent struct {
	Type          string             `json:"type"`
	ToolCallID    string             `json:"toolCallId"`
	ToolName      string             `json:"toolName"`
	Args          json.RawMessage    `json:"args"`
	PartialResult *PartialToolResult `json:"partialResult,omitempty"`
}

// ToolExecutionEndEvent is emitted when a tool completes execution.
type ToolExecutionEndEvent struct {
	Type       string          `json:"type"`
	ToolCallID string          `json:"toolCallId"`
	ToolName   string          `json:"toolName"`
	Result     *ToolResultContent `json:"result,omitempty"`
	IsError    bool            `json:"isError"`
}

// QueueUpdateEvent is emitted whenever the pending steering or follow-up queue changes.
type QueueUpdateEvent struct {
	Type     string   `json:"type"`
	Steering []string `json:"steering,omitempty"`
	FollowUp []string `json:"followUp,omitempty"`
}

// CompactionStartEvent is emitted when compaction begins (manual or automatic).
type CompactionStartEvent struct {
	Type   string           `json:"type"`
	Reason CompactionReason `json:"reason"`
}

// CompactionEndEvent is emitted when compaction completes.
type CompactionEndEvent struct {
	Type         string            `json:"type"`
	Reason       CompactionReason  `json:"reason"`
	Result       *CompactionResult `json:"result,omitempty"`
	Aborted      bool              `json:"aborted"`
	WillRetry    bool              `json:"willRetry"`
	ErrorMessage string            `json:"errorMessage,omitempty"`
}

// AutoRetryStartEvent is emitted when automatic retry is triggered after a transient error.
type AutoRetryStartEvent struct {
	Type         string `json:"type"`
	Attempt      int    `json:"attempt"`
	MaxAttempts  int    `json:"maxAttempts"`
	DelayMs      int    `json:"delayMs"`
	ErrorMessage string `json:"errorMessage"`
}

// AutoRetryEndEvent is emitted when auto-retry completes.
type AutoRetryEndEvent struct {
	Type       string `json:"type"`
	Success    bool   `json:"success"`
	Attempt    int    `json:"attempt"`
	FinalError string `json:"finalError,omitempty"`
}

// ExtensionErrorEvent is emitted when an extension throws an error.
type ExtensionErrorEvent struct {
	Type          string `json:"type"`
	ExtensionPath string `json:"extensionPath"`
	Event         string `json:"event"`
	Error         string `json:"error"`
}

// eventTypeMap maps event type strings to their Go types for deserialization.
var eventTypeMap = map[string]func() any{
	"agent_start":             func() any { return &AgentStartEvent{} },
	"agent_end":               func() any { return &AgentEndEvent{} },
	"turn_start":              func() any { return &TurnStartEvent{} },
	"turn_end":                func() any { return &TurnEndEvent{} },
	"message_start":           func() any { return &MessageStartEvent{} },
	"message_update":          func() any { return &MessageUpdateEvent{} },
	"message_end":             func() any { return &MessageEndEvent{} },
	"tool_execution_start":    func() any { return &ToolExecutionStartEvent{} },
	"tool_execution_update":   func() any { return &ToolExecutionUpdateEvent{} },
	"tool_execution_end":      func() any { return &ToolExecutionEndEvent{} },
	"queue_update":            func() any { return &QueueUpdateEvent{} },
	"compaction_start":        func() any { return &CompactionStartEvent{} },
	"compaction_end":          func() any { return &CompactionEndEvent{} },
	"auto_retry_start":        func() any { return &AutoRetryStartEvent{} },
	"auto_retry_end":          func() any { return &AutoRetryEndEvent{} },
	"extension_error":         func() any { return &ExtensionErrorEvent{} },
}

// DecodeEvent decodes a raw JSONL line into the appropriate event type. Returns
// the typed event and the raw Event for channel dispatch.
func DecodeEvent(line []byte) (*Event, any, error) {
	var raw Event
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, nil, err
	}

	factory, ok := eventTypeMap[raw.Type]
	if !ok {
		// Unknown event type — return just the raw Event
		return &raw, nil, nil
	}

	typed := factory()
	if err := json.Unmarshal(line, typed); err != nil {
		return &raw, nil, err
	}
	return &raw, typed, nil
}

// DispatchEvent dispatches a typed event to the appropriate handler method.
// Returns false if the event type is unknown.
func DispatchEvent(handler EventHandler, typed any) bool {
	switch e := typed.(type) {
	case *AgentStartEvent:
		handler.OnAgentStart(e)
	case *AgentEndEvent:
		handler.OnAgentEnd(e)
	case *TurnStartEvent:
		handler.OnTurnStart(e)
	case *TurnEndEvent:
		handler.OnTurnEnd(e)
	case *MessageStartEvent:
		handler.OnMessageStart(e)
	case *MessageUpdateEvent:
		handler.OnMessageUpdate(e)
	case *MessageEndEvent:
		handler.OnMessageEnd(e)
	case *ToolExecutionStartEvent:
		handler.OnToolExecutionStart(e)
	case *ToolExecutionUpdateEvent:
		handler.OnToolExecutionUpdate(e)
	case *ToolExecutionEndEvent:
		handler.OnToolExecutionEnd(e)
	case *QueueUpdateEvent:
		handler.OnQueueUpdate(e)
	case *CompactionStartEvent:
		handler.OnCompactionStart(e)
	case *CompactionEndEvent:
		handler.OnCompactionEnd(e)
	case *AutoRetryStartEvent:
		handler.OnAutoRetryStart(e)
	case *AutoRetryEndEvent:
		handler.OnAutoRetryEnd(e)
	case *ExtensionErrorEvent:
		handler.OnExtensionError(e)
	default:
		return false
	}
	return true
}

// StreamText filters text_delta events from a message_update stream and writes
// the delta text to the returned channel. The channel is closed when the context
// is cancelled or when a non-message_update event arrives.
//
// Usage:
//
//	ctx, cancel := context.WithCancel(context.Background())
//	defer cancel()
//	for text := range StreamText(ctx, events) {
//	    fmt.Print(text)
//	}
func StreamText(ctx context.Context, events <-chan *Event) <-chan string {
	ch := make(chan string, 10)
	go func() {
		defer close(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				if event.Type != "message_update" {
					return
				}
				var me MessageUpdateEvent
				if err := json.Unmarshal(event.Raw, &me); err != nil {
					return
				}
				if me.AssistantMessageEvent != nil &&
					me.AssistantMessageEvent.Type == "text_delta" {
					select {
					case ch <- me.AssistantMessageEvent.Delta:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
	return ch
}
