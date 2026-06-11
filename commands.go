package piagent

import "encoding/json"

// Command is the marker interface for all RPC commands. Each command type has a
// "type" JSON field used as the RPC command discriminator.
type Command interface {
	commandMarker()
}

// commandBase provides common fields for all commands.
type commandBase struct {
	// ID is an optional request identifier for response correlation. If set, the
	// corresponding response will include the same ID.
	ID string `json:"id,omitempty"`
	// Type is the RPC command discriminator (set by each concrete command type).
	Type string `json:"type"`
}

func (commandBase) commandMarker() {}

// PromptCmd sends a user prompt to the agent.
type PromptCmd struct {
	commandBase
	// Message is the prompt text. Skill commands and prompt templates are expanded.
	Message string `json:"message"`
	// Images is an optional list of images to include with the prompt.
	Images []ImageInput `json:"images,omitempty"`
	// StreamingBehavior controls how the prompt is handled when the agent is streaming.
	// Must be set if the agent is currently streaming, or the command will error.
	StreamingBehavior StreamingBehavior `json:"streamingBehavior,omitempty"`
}

// NewPromptCmd creates a new prompt command.
func NewPromptCmd(message string) *PromptCmd {
	return &PromptCmd{
		commandBase: commandBase{Type: "prompt"},
		Message:     message,
	}
}

// ImageInput represents an image to include with a prompt or steer command.
type ImageInput struct {
	// Type is always "image".
	Type string `json:"type"`
	// Data is the base64-encoded image data.
	Data string `json:"data"`
	// MimeType is the image MIME type (e.g., "image/png").
	MimeType string `json:"mimeType"`
}

// SteerCmd queues a steering message while the agent is running. It is delivered
// after the current assistant turn finishes executing its tool calls, before the
// next LLM call.
type SteerCmd struct {
	commandBase
	// Message is the steering text. Skill commands and prompt templates are expanded.
	Message string `json:"message"`
	// Images is an optional list of images.
	Images []ImageInput `json:"images,omitempty"`
}

// NewSteerCmd creates a new steer command.
func NewSteerCmd(message string) *SteerCmd {
	return &SteerCmd{
		commandBase: commandBase{Type: "steer"},
		Message:     message,
	}
}

// FollowUpCmd queues a follow-up message to be processed after the agent finishes.
type FollowUpCmd struct {
	commandBase
	// Message is the follow-up text. Skill commands and prompt templates are expanded.
	Message string `json:"message"`
	// Images is an optional list of images.
	Images []ImageInput `json:"images,omitempty"`
}

// NewFollowUpCmd creates a new follow_up command.
func NewFollowUpCmd(message string) *FollowUpCmd {
	return &FollowUpCmd{
		commandBase: commandBase{Type: "follow_up"},
		Message:     message,
	}
}

// AbortCmd aborts the current agent operation.
type AbortCmd struct {
	commandBase
}

// NewAbortCmd creates a new abort command.
func NewAbortCmd() *AbortCmd {
	return &AbortCmd{
		commandBase: commandBase{Type: "abort"},
	}
}

// NewSessionCmd starts a fresh session.
type NewSessionCmd struct {
	commandBase
	// ParentSession is an optional path to a parent session JSONL file for tracking.
	ParentSession string `json:"parentSession,omitempty"`
}

// NewNewSessionCmd creates a new new_session command.
func NewNewSessionCmd() *NewSessionCmd {
	return &NewSessionCmd{
		commandBase: commandBase{Type: "new_session"},
	}
}

// GetStateCmd requests the current session state.
type GetStateCmd struct {
	commandBase
}

// NewGetStateCmd creates a new get_state command.
func NewGetStateCmd() *GetStateCmd {
	return &GetStateCmd{
		commandBase: commandBase{Type: "get_state"},
	}
}

// GetMessagesCmd requests all messages in the conversation.
type GetMessagesCmd struct {
	commandBase
}

// NewGetMessagesCmd creates a new get_messages command.
func NewGetMessagesCmd() *GetMessagesCmd {
	return &GetMessagesCmd{
		commandBase: commandBase{Type: "get_messages"},
	}
}

// SetModelCmd switches to a specific model.
type SetModelCmd struct {
	commandBase
	// Provider is the LLM provider name.
	Provider string `json:"provider"`
	// ModelID is the model identifier.
	ModelID string `json:"modelId"`
}

// NewSetModelCmd creates a new set_model command.
func NewSetModelCmd(provider, modelID string) *SetModelCmd {
	return &SetModelCmd{
		commandBase: commandBase{Type: "set_model"},
		Provider:    provider,
		ModelID:     modelID,
	}
}

// CycleModelCmd cycles to the next available model.
type CycleModelCmd struct {
	commandBase
}

// NewCycleModelCmd creates a new cycle_model command.
func NewCycleModelCmd() *CycleModelCmd {
	return &CycleModelCmd{
		commandBase: commandBase{Type: "cycle_model"},
	}
}

// GetAvailableModelsCmd lists all configured models.
type GetAvailableModelsCmd struct {
	commandBase
}

// NewGetAvailableModelsCmd creates a new get_available_models command.
func NewGetAvailableModelsCmd() *GetAvailableModelsCmd {
	return &GetAvailableModelsCmd{
		commandBase: commandBase{Type: "get_available_models"},
	}
}

// SetThinkingLevelCmd sets the reasoning/thinking level.
type SetThinkingLevelCmd struct {
	commandBase
	// Level is the thinking level: "off", "minimal", "low", "medium", "high", "xhigh".
	Level ThinkingLevel `json:"level"`
}

// NewSetThinkingLevelCmd creates a new set_thinking_level command.
func NewSetThinkingLevelCmd(level ThinkingLevel) *SetThinkingLevelCmd {
	return &SetThinkingLevelCmd{
		commandBase: commandBase{Type: "set_thinking_level"},
		Level:       level,
	}
}

// CycleThinkingLevelCmd cycles through available thinking levels.
type CycleThinkingLevelCmd struct {
	commandBase
}

// NewCycleThinkingLevelCmd creates a new cycle_thinking_level command.
func NewCycleThinkingLevelCmd() *CycleThinkingLevelCmd {
	return &CycleThinkingLevelCmd{
		commandBase: commandBase{Type: "cycle_thinking_level"},
	}
}

// SetSteeringModeCmd controls how steering messages are delivered.
type SetSteeringModeCmd struct {
	commandBase
	// Mode is the steering mode: "all" or "one-at-a-time".
	Mode SteeringMode `json:"mode"`
}

// NewSetSteeringModeCmd creates a new set_steering_mode command.
func NewSetSteeringModeCmd(mode SteeringMode) *SetSteeringModeCmd {
	return &SetSteeringModeCmd{
		commandBase: commandBase{Type: "set_steering_mode"},
		Mode:        mode,
	}
}

// SetFollowUpModeCmd controls how follow-up messages are delivered.
type SetFollowUpModeCmd struct {
	commandBase
	// Mode is the follow-up mode: "all" or "one-at-a-time".
	Mode FollowUpMode `json:"mode"`
}

// NewSetFollowUpModeCmd creates a new set_follow_up_mode command.
func NewSetFollowUpModeCmd(mode FollowUpMode) *SetFollowUpModeCmd {
	return &SetFollowUpModeCmd{
		commandBase: commandBase{Type: "set_follow_up_mode"},
		Mode:        mode,
	}
}

// CompactCmd manually compacts the conversation context.
type CompactCmd struct {
	commandBase
	// CustomInstructions provides optional custom compaction instructions.
	CustomInstructions string `json:"customInstructions,omitempty"`
}

// NewCompactCmd creates a new compact command.
func NewCompactCmd() *CompactCmd {
	return &CompactCmd{
		commandBase: commandBase{Type: "compact"},
	}
}

// SetAutoCompactionCmd enables or disables automatic compaction.
type SetAutoCompactionCmd struct {
	commandBase
	// Enabled specifies whether auto-compaction is on or off.
	Enabled bool `json:"enabled"`
}

// NewSetAutoCompactionCmd creates a new set_auto_compaction command.
func NewSetAutoCompactionCmd(enabled bool) *SetAutoCompactionCmd {
	return &SetAutoCompactionCmd{
		commandBase: commandBase{Type: "set_auto_compaction"},
		Enabled:     enabled,
	}
}

// SetAutoRetryCmd enables or disables automatic retry on transient errors.
type SetAutoRetryCmd struct {
	commandBase
	// Enabled specifies whether auto-retry is on or off.
	Enabled bool `json:"enabled"`
}

// NewSetAutoRetryCmd creates a new set_auto_retry command.
func NewSetAutoRetryCmd(enabled bool) *SetAutoRetryCmd {
	return &SetAutoRetryCmd{
		commandBase: commandBase{Type: "set_auto_retry"},
		Enabled:     enabled,
	}
}

// AbortRetryCmd aborts an in-progress retry.
type AbortRetryCmd struct {
	commandBase
}

// NewAbortRetryCmd creates a new abort_retry command.
func NewAbortRetryCmd() *AbortRetryCmd {
	return &AbortRetryCmd{
		commandBase: commandBase{Type: "abort_retry"},
	}
}

// BashCmd executes a shell command and adds the output to the conversation context.
// Note: the JSON field is "command" to match the protocol, but the Go field is Cmd
// since "Command" conflicts with the Command interface.
type BashCmd struct {
	commandBase
	// Cmd is the shell command to execute.
	Cmd string `json:"command"`
}

// NewBashCmd creates a new bash command.
func NewBashCmd(command string) *BashCmd {
	return &BashCmd{
		commandBase: commandBase{Type: "bash"},
		Cmd:         command,
	}
}

// AbortBashCmd aborts a running bash command.
type AbortBashCmd struct {
	commandBase
}

// NewAbortBashCmd creates a new abort_bash command.
func NewAbortBashCmd() *AbortBashCmd {
	return &AbortBashCmd{
		commandBase: commandBase{Type: "abort_bash"},
	}
}

// GetSessionStatsCmd requests token usage and cost statistics.
type GetSessionStatsCmd struct {
	commandBase
}

// NewGetSessionStatsCmd creates a new get_session_stats command.
func NewGetSessionStatsCmd() *GetSessionStatsCmd {
	return &GetSessionStatsCmd{
		commandBase: commandBase{Type: "get_session_stats"},
	}
}

// ExportHTMLCmd exports the session to an HTML file.
type ExportHTMLCmd struct {
	commandBase
	// OutputPath is an optional custom output path.
	OutputPath string `json:"outputPath,omitempty"`
}

// NewExportHTMLCmd creates a new export_html command.
func NewExportHTMLCmd() *ExportHTMLCmd {
	return &ExportHTMLCmd{
		commandBase: commandBase{Type: "export_html"},
	}
}

// SwitchSessionCmd loads a different session file.
type SwitchSessionCmd struct {
	commandBase
	// SessionPath is the path to the session JSONL file to load.
	SessionPath string `json:"sessionPath"`
}

// NewSwitchSessionCmd creates a new switch_session command.
func NewSwitchSessionCmd(sessionPath string) *SwitchSessionCmd {
	return &SwitchSessionCmd{
		commandBase: commandBase{Type: "switch_session"},
		SessionPath: sessionPath,
	}
}

// ForkCmd creates a new fork from a previous user message on the active branch.
type ForkCmd struct {
	commandBase
	// EntryID is the ID of the user message to fork from.
	EntryID string `json:"entryId"`
}

// NewForkCmd creates a new fork command.
func NewForkCmd(entryID string) *ForkCmd {
	return &ForkCmd{
		commandBase: commandBase{Type: "fork"},
		EntryID:     entryID,
	}
}

// CloneCmd duplicates the current active branch into a new session at the current position.
type CloneCmd struct {
	commandBase
}

// NewCloneCmd creates a new clone command.
func NewCloneCmd() *CloneCmd {
	return &CloneCmd{
		commandBase: commandBase{Type: "clone"},
	}
}

// GetForkMessagesCmd requests user messages available for forking.
type GetForkMessagesCmd struct {
	commandBase
}

// NewGetForkMessagesCmd creates a new get_fork_messages command.
func NewGetForkMessagesCmd() *GetForkMessagesCmd {
	return &GetForkMessagesCmd{
		commandBase: commandBase{Type: "get_fork_messages"},
	}
}

// GetLastAssistantTextCmd requests the text content of the last assistant message.
type GetLastAssistantTextCmd struct {
	commandBase
}

// NewGetLastAssistantTextCmd creates a new get_last_assistant_text command.
func NewGetLastAssistantTextCmd() *GetLastAssistantTextCmd {
	return &GetLastAssistantTextCmd{
		commandBase: commandBase{Type: "get_last_assistant_text"},
	}
}

// SetSessionNameCmd sets a display name for the current session.
type SetSessionNameCmd struct {
	commandBase
	// Name is the display name for the session.
	Name string `json:"name"`
}

// NewSetSessionNameCmd creates a new set_session_name command.
func NewSetSessionNameCmd(name string) *SetSessionNameCmd {
	return &SetSessionNameCmd{
		commandBase: commandBase{Type: "set_session_name"},
		Name:        name,
	}
}

// GetCommandsCmd requests available commands (extensions, prompt templates, skills).
type GetCommandsCmd struct {
	commandBase
}

// NewGetCommandsCmd creates a new get_commands command.
func NewGetCommandsCmd() *GetCommandsCmd {
	return &GetCommandsCmd{
		commandBase: commandBase{Type: "get_commands"},
	}
}

// Response is the common response structure returned for all commands.
type Response struct {
	// ID is the request ID the response correlates to (if provided in the command).
	ID string `json:"id,omitempty"`
	// Type is always "response".
	Type string `json:"type"`
	// Command is the name of the command this response corresponds to.
	Command string `json:"command"`
	// Success indicates whether the command was accepted.
	Success bool `json:"success"`
	// Error contains the error message when Success is false.
	Error string `json:"error,omitempty"`
	// Data contains the command-specific response data.
	Data json.RawMessage `json:"data,omitempty"`
}

// IsResponse checks if a JSON value has type "response".
func IsResponse(data []byte) bool {
	var t struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return false
	}
	return t.Type == "response"
}
