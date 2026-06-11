// Package piagent provides a production-quality Go SDK for the Pi coding agent RPC protocol.
//
// The SDK wraps the `pi --mode rpc` subprocess, providing a clean, type-safe Go API
// for embedding the Pi agent in Go applications.
package piagent

import "encoding/json"

// ThinkingLevel represents the reasoning/thinking level for models that support it.
type ThinkingLevel string

const (
	// ThinkingOff disables thinking entirely.
	ThinkingOff ThinkingLevel = "off"
	// ThinkingMinimal uses minimal thinking.
	ThinkingMinimal ThinkingLevel = "minimal"
	// ThinkingLow uses low thinking.
	ThinkingLow ThinkingLevel = "low"
	// ThinkingMedium uses medium thinking (often the default).
	ThinkingMedium ThinkingLevel = "medium"
	// ThinkingHigh uses high thinking.
	ThinkingHigh ThinkingLevel = "high"
	// ThinkingXHigh uses extended high thinking (only supported by OpenAI codex-max models).
	ThinkingXHigh ThinkingLevel = "xhigh"
)

// StreamingBehavior controls how a prompt is handled when the agent is already streaming.
type StreamingBehavior string

const (
	// StreamingSteer queues the message while the agent is running. It is delivered after
	// the current assistant turn finishes executing its tool calls, before the next LLM call.
	StreamingSteer StreamingBehavior = "steer"
	// StreamingFollowUp waits until the agent finishes. The message is delivered only when
	// the agent stops.
	StreamingFollowUp StreamingBehavior = "followUp"
)

// SteeringMode controls how steering messages are delivered.
type SteeringMode string

const (
	// SteeringModeAll delivers all steering messages after the current assistant turn
	// finishes executing its tool calls.
	SteeringModeAll SteeringMode = "all"
	// SteeringModeOneAtATime delivers one steering message per completed assistant turn.
	SteeringModeOneAtATime SteeringMode = "one-at-a-time"
)

// FollowUpMode controls how follow-up messages are delivered.
type FollowUpMode string

const (
	// FollowUpModeAll delivers all follow-up messages when the agent finishes.
	FollowUpModeAll FollowUpMode = "all"
	// FollowUpModeOneAtATime delivers one follow-up message per agent completion.
	FollowUpModeOneAtATime FollowUpMode = "one-at-a-time"
)

// CompactionReason indicates why compaction was triggered.
type CompactionReason string

const (
	// CompactionReasonManual indicates user-initiated compaction.
	CompactionReasonManual CompactionReason = "manual"
	// CompactionReasonThreshold indicates automatic compaction due to context threshold.
	CompactionReasonThreshold CompactionReason = "threshold"
	// CompactionReasonOverflow indicates compaction due to context overflow.
	CompactionReasonOverflow CompactionReason = "overflow"
)

// Cost represents the per-token pricing for a model or the cost of a single request.
type Cost struct {
	// Input is the cost per million input tokens, or the total input cost for a request.
	Input float64 `json:"input"`
	// Output is the cost per million output tokens, or the total output cost for a request.
	Output float64 `json:"output"`
	// CacheRead is the cost per million cache-read tokens, or the total cache-read cost.
	CacheRead float64 `json:"cacheRead"`
	// CacheWrite is the cost per million cache-write tokens, or the total cache-write cost.
	CacheWrite float64 `json:"cacheWrite"`
	// Total is the sum of all costs.
	Total float64 `json:"total,omitempty"`
}

// Model represents an LLM model configuration.
type Model struct {
	// ID is the unique model identifier (e.g., "claude-sonnet-4-20250514").
	ID string `json:"id"`
	// Name is the human-readable display name.
	Name string `json:"name"`
	// API is the API type used to call this model (e.g., "anthropic-messages").
	API string `json:"api"`
	// Provider is the LLM provider name (e.g., "anthropic", "openai").
	Provider string `json:"provider"`
	// BaseURL is the API endpoint URL.
	BaseURL string `json:"baseUrl"`
	// Reasoning indicates whether the model supports extended thinking/reasoning.
	Reasoning bool `json:"reasoning"`
	// Input lists the supported input modalities (e.g., ["text", "image"]).
	Input []string `json:"input"`
	// ContextWindow is the maximum context window size in tokens.
	ContextWindow int `json:"contextWindow"`
	// MaxTokens is the maximum output tokens.
	MaxTokens int `json:"maxTokens"`
	// Cost is the per-token pricing for this model.
	Cost *Cost `json:"cost,omitempty"`
}

// Usage tracks token usage for a single request.
type Usage struct {
	// Input is the number of input tokens consumed.
	Input int `json:"input"`
	// Output is the number of output tokens generated.
	Output int `json:"output"`
	// CacheRead is the number of tokens read from cache.
	CacheRead int `json:"cacheRead"`
	// CacheWrite is the number of tokens written to cache.
	CacheWrite int `json:"cacheWrite"`
	// Total is the sum of all token counts (may be omitted in responses).
	Total int `json:"total,omitempty"`
	// Cost is the monetary cost of this request (may be omitted in responses).
	Cost *Cost `json:"cost,omitempty"`
}

// ContextUsage tracks the current context window utilization.
type ContextUsage struct {
	// Tokens is the estimated number of tokens currently in context.
	// May be nil immediately after compaction.
	Tokens *int `json:"tokens"`
	// ContextWindow is the model's context window size.
	ContextWindow int `json:"contextWindow"`
	// Percent is the context utilization percentage.
	// May be nil immediately after compaction.
	Percent *int `json:"percent"`
}

// SessionStats contains session-level statistics.
type SessionStats struct {
	// SessionFile is the path to the session JSONL file.
	SessionFile string `json:"sessionFile"`
	// SessionID is the unique session identifier.
	SessionID string `json:"sessionId"`
	// UserMessages is the count of user messages in the session.
	UserMessages int `json:"userMessages"`
	// AssistantMessages is the count of assistant messages in the session.
	AssistantMessages int `json:"assistantMessages"`
	// ToolCalls is the count of tool calls in the session.
	ToolCalls int `json:"toolCalls"`
	// ToolResults is the count of tool results in the session.
	ToolResults int `json:"toolResults"`
	// TotalMessages is the total count of messages.
	TotalMessages int `json:"totalMessages"`
	// Tokens contains assistant usage totals for the current session.
	Tokens *Usage `json:"tokens"`
	// Cost is the total monetary cost for the session.
	Cost float64 `json:"cost"`
	// ContextUsage contains the current context-window estimate.
	// Omitted when no model or context window is available.
	ContextUsage *ContextUsage `json:"contextUsage,omitempty"`
}

// ContentBlock represents a content block within a message. It uses a flat struct
// where fields are populated based on the Type discriminator.
type ContentBlock struct {
	// Type discriminates the content block kind: "text", "thinking", "toolCall", or "image".
	Type string `json:"type"`
	// Text is the text content (for "text" blocks).
	Text string `json:"text,omitempty"`
	// Thinking is the thinking/reasoning content (for "thinking" blocks).
	Thinking string `json:"thinking,omitempty"`
	// ID is the tool call identifier (for "toolCall" blocks).
	ID string `json:"id,omitempty"`
	// Name is the tool name (for "toolCall" blocks).
	Name string `json:"name,omitempty"`
	// Arguments contains the raw JSON arguments (for "toolCall" blocks).
	Arguments json.RawMessage `json:"arguments,omitempty"`
	// Data is the base64-encoded image data (for "image" blocks).
	Data string `json:"data,omitempty"`
	// MimeType is the image MIME type (for "image" blocks).
	MimeType string `json:"mimeType,omitempty"`
}

// TextContent creates a text content block.
func TextContent(text string) ContentBlock {
	return ContentBlock{Type: "text", Text: text}
}

// ThinkingContent creates a thinking content block.
func ThinkingContent(thinking string) ContentBlock {
	return ContentBlock{Type: "thinking", Thinking: thinking}
}

// ToolCallContent creates a tool call content block.
func ToolCallContent(id, name string, arguments json.RawMessage) ContentBlock {
	return ContentBlock{Type: "toolCall", ID: id, Name: name, Arguments: arguments}
}

// ImageContent creates an image content block.
func ImageContent(data, mimeType string) ContentBlock {
	return ContentBlock{Type: "image", Data: data, MimeType: mimeType}
}

// UserMessage represents a message from the user.
type UserMessage struct {
	// Role is always "user".
	Role string `json:"role"`
	// Content is either a plain text string or an array of ContentBlock.
	// Use GetText() and GetBlocks() to access the content.
	Content json.RawMessage `json:"content"`
	// Timestamp is the Unix millisecond timestamp.
	Timestamp int64 `json:"timestamp"`
	// Attachments contains attached files/images.
	Attachments []Attachment `json:"attachments,omitempty"`
}

// GetText returns the content as a plain text string. Returns the text and true
// if the content is a string, or "" and false if it's an array of blocks.
func (m UserMessage) GetText() (string, bool) {
	var s string
	if err := json.Unmarshal(m.Content, &s); err == nil {
		return s, true
	}
	return "", false
}

// GetBlocks returns the content as a slice of content blocks. Returns the blocks
// and true if the content is an array, or nil and false if it's a plain string.
func (m UserMessage) GetBlocks() ([]ContentBlock, bool) {
	var blocks []ContentBlock
	if err := json.Unmarshal(m.Content, &blocks); err == nil {
		return blocks, true
	}
	return nil, false
}

// AssistantMessage represents a message from the assistant (LLM).
type AssistantMessage struct {
	// Role is always "assistant".
	Role string `json:"role"`
	// Content is the array of content blocks (text, thinking, tool calls).
	Content []ContentBlock `json:"content"`
	// API is the API type used for this request.
	API string `json:"api"`
	// Provider is the LLM provider.
	Provider string `json:"provider"`
	// Model is the model identifier.
	Model string `json:"model"`
	// Usage tracks token consumption for this message.
	Usage *Usage `json:"usage,omitempty"`
	// StopReason indicates why generation stopped: "stop", "length", "toolUse", "error", "aborted".
	StopReason string `json:"stopReason,omitempty"`
	// Timestamp is the Unix millisecond timestamp.
	Timestamp int64 `json:"timestamp"`
}

// ToolResultMessage represents the result of a tool execution.
type ToolResultMessage struct {
	// Role is always "toolResult".
	Role string `json:"role"`
	// ToolCallID is the identifier of the tool call this result corresponds to.
	ToolCallID string `json:"toolCallId"`
	// ToolName is the name of the executed tool.
	ToolName string `json:"toolName"`
	// Content is the tool output content blocks.
	Content []ContentBlock `json:"content"`
	// IsError indicates whether the tool execution resulted in an error.
	IsError bool `json:"isError"`
	// Timestamp is the Unix millisecond timestamp.
	Timestamp int64 `json:"timestamp"`
}

// BashExecutionMessage represents a bash command executed via the bash RPC command.
// This is created by the bash RPC command, not by LLM tool calls.
type BashExecutionMessage struct {
	// Role is always "bashExecution".
	Role string `json:"role"`
	// Command is the shell command that was executed.
	Command string `json:"command"`
	// Output is the captured stdout/stderr.
	Output string `json:"output"`
	// ExitCode is the command exit code.
	ExitCode int `json:"exitCode"`
	// Cancelled indicates whether the command was cancelled.
	Cancelled bool `json:"cancelled"`
	// Truncated indicates whether the output was truncated.
	Truncated bool `json:"truncated"`
	// FullOutputPath is the path to the complete output when truncated.
	FullOutputPath *string `json:"fullOutputPath,omitempty"`
	// Timestamp is the Unix millisecond timestamp.
	Timestamp int64 `json:"timestamp"`
}

// Attachment represents a file or image attached to a user message.
type Attachment struct {
	// ID is the unique attachment identifier.
	ID string `json:"id"`
	// Type is the attachment type (e.g., "image").
	Type string `json:"type"`
	// FileName is the original filename.
	FileName string `json:"fileName"`
	// MimeType is the MIME type.
	MimeType string `json:"mimeType"`
	// Size is the file size in bytes.
	Size int64 `json:"size"`
	// Content is the base64-encoded file content.
	Content string `json:"content"`
	// ExtractedText is any text extracted from the file.
	ExtractedText *string `json:"extractedText,omitempty"`
	// Preview is a preview/thumbnail of the attachment.
	Preview *string `json:"preview,omitempty"`
}

// Message is a union type that can hold any of the message types. Use type switching
// on the Role field or the concrete type to determine which message it is.
type Message struct {
	// Role is the message role discriminator: "user", "assistant", "toolResult", "bashExecution".
	Role string `json:"role"`
	// Raw holds the raw JSON so callers can unmarshal into the appropriate concrete type.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON implements custom unmarshaling for Message, capturing the raw JSON.
func (m *Message) UnmarshalJSON(data []byte) error {
	type alias Message
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*m = Message(a)
	m.Raw = data
	return nil
}

// MarshalJSON implements custom marshaling for Message.
func (m Message) MarshalJSON() ([]byte, error) {
	if m.Raw != nil {
		return m.Raw, nil
	}
	type alias Message
	return json.Marshal(alias(m))
}

// ForkMessageEntry represents a user message available for forking.
type ForkMessageEntry struct {
	// EntryID is the unique entry identifier.
	EntryID string `json:"entryId"`
	// Text is the message text content.
	Text string `json:"text"`
}

// AvailableCommand represents a command available in the agent (extension, prompt template, or skill).
type AvailableCommand struct {
	// Name is the command name (invoke with /name).
	Name string `json:"name"`
	// Description is a human-readable description.
	Description string `json:"description,omitempty"`
	// Source indicates the command kind: "extension", "prompt", or "skill".
	Source string `json:"source"`
	// Location indicates where the command was loaded from: "user", "project", or "path".
	Location string `json:"location,omitempty"`
	// Path is the absolute file path to the command source.
	Path string `json:"path,omitempty"`
}

// CompactionResult contains the result of a compaction operation.
type CompactionResult struct {
	// Summary is the generated conversation summary.
	Summary string `json:"summary"`
	// FirstKeptEntryID is the ID of the first entry retained after compaction.
	FirstKeptEntryID string `json:"firstKeptEntryId"`
	// TokensBefore is the token count before compaction.
	TokensBefore int `json:"tokensBefore"`
	// Details contains additional compaction metadata.
	Details map[string]any `json:"details,omitempty"`
}

// BashResult contains the result of a bash command execution.
type BashResult struct {
	// Output is the captured stdout/stderr.
	Output string `json:"output"`
	// ExitCode is the command exit code.
	ExitCode int `json:"exitCode"`
	// Cancelled indicates whether the command was cancelled.
	Cancelled bool `json:"cancelled"`
	// Truncated indicates whether the output was truncated.
	Truncated bool `json:"truncated"`
	// FullOutputPath is the path to the complete output when truncated.
	FullOutputPath string `json:"fullOutputPath,omitempty"`
}

// GetStateData contains the state information returned by get_state.
type GetStateData struct {
	// Model is the current model, or nil if no model is set.
	Model *Model `json:"model"`
	// ThinkingLevel is the current thinking level.
	ThinkingLevel string `json:"thinkingLevel"`
	// IsStreaming indicates whether the agent is currently streaming.
	IsStreaming bool `json:"isStreaming"`
	// IsCompacting indicates whether the agent is currently compacting.
	IsCompacting bool `json:"isCompacting"`
	// SteeringMode is the current steering mode.
	SteeringMode string `json:"steeringMode"`
	// FollowUpMode is the current follow-up mode.
	FollowUpMode string `json:"followUpMode"`
	// SessionFile is the path to the session JSONL file.
	SessionFile string `json:"sessionFile"`
	// SessionID is the unique session identifier.
	SessionID string `json:"sessionId"`
	// SessionName is the display name, or empty if not set.
	SessionName string `json:"sessionName,omitempty"`
	// AutoCompactionEnabled indicates whether auto-compaction is enabled.
	AutoCompactionEnabled bool `json:"autoCompactionEnabled"`
	// MessageCount is the total message count.
	MessageCount int `json:"messageCount"`
	// PendingMessageCount is the count of pending (queued) messages.
	PendingMessageCount int `json:"pendingMessageCount"`
}

// ToolResultDetails contains metadata about a tool execution result.
type ToolResultDetails struct {
	// Truncation is set when output was truncated.
	Truncation *string `json:"truncation,omitempty"`
	// FullOutputPath is the path to complete output when truncated.
	FullOutputPath *string `json:"fullOutputPath,omitempty"`
}

// ToolResultContent contains the output content of a tool execution.
type ToolResultContent struct {
	// Content is the output content blocks.
	Content []ContentBlock `json:"content"`
	// Details contains execution metadata.
	Details ToolResultDetails `json:"details,omitempty"`
}

// PartialToolResult is the partial tool result during streaming execution.
type PartialToolResult struct {
	// Content is the partial output content blocks.
	Content []ContentBlock `json:"content"`
	// Details contains execution metadata.
	Details ToolResultDetails `json:"details,omitempty"`
}

// AssistantMessageEvent is the streaming delta event within a message_update.
type AssistantMessageEvent struct {
	// Type is the event type: "start", "text_start", "text_delta", "text_end",
	// "thinking_start", "thinking_delta", "thinking_end", "toolcall_start",
	// "toolcall_delta", "toolcall_end", "done", "error".
	Type string `json:"type"`
	// ContentIndex is the index of the content block being streamed.
	ContentIndex int `json:"contentIndex,omitempty"`
	// Delta is the incremental text/thinking/tool-args chunk.
	Delta string `json:"delta,omitempty"`
	// Content is the complete content block value (on *_end events).
	Content string `json:"content,omitempty"`
	// Partial is the partial content block being built.
	Partial *ContentBlock `json:"partial,omitempty"`
	// ToolCall is the complete tool call (on toolcall_end).
	ToolCall *ContentBlock `json:"toolCall,omitempty"`
	// Reason indicates why streaming ended (on done/error events).
	Reason string `json:"reason,omitempty"`
}

// CycleModelData contains the result of a cycle_model command.
type CycleModelData struct {
	// Model is the new model after cycling.
	Model *Model `json:"model"`
	// ThinkingLevel is the thinking level for the new model.
	ThinkingLevel string `json:"thinkingLevel"`
	// IsScoped indicates whether the model is scoped.
	IsScoped bool `json:"isScoped"`
}
