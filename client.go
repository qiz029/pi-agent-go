package piagent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
)

// ClientState represents the lifecycle state of the Client.
type ClientState int32

const (
	// ClientStateNew is the initial state before Start is called.
	ClientStateNew ClientState = iota
	// ClientStateRunning indicates the client is connected and processing.
	ClientStateRunning
	// ClientStateClosing indicates Close has been called and shutdown is in progress.
	ClientStateClosing
	// ClientStateClosed indicates the client has been fully shut down.
	ClientStateClosed
)

// Client is the main entry point for interacting with the Pi coding agent via RPC.
// It manages a `pi --mode rpc` subprocess and provides type-safe methods for sending
// commands and receiving responses and events.
//
// After creating a Client with NewClient, call Start to begin processing. Call Close
// when finished to cleanly shut down the subprocess.
type Client struct {
	cmd *exec.Cmd

	stdin  io.WriteCloser
	stdout io.ReadCloser

	jsonlWriter *JSONLWriter
	jsonlReader *JSONLReader

	// responses is the channel for command response correlation.
	responses chan *Response
	// events is the channel for agent events.
	events chan *Event

	// pending tracks in-flight requests by ID
	pending   map[string]chan *Response
	pendingMu sync.Mutex

	// eventHandler is an optional user-provided handler for typed events.
	eventHandler EventHandler

	// uiManager handles extension UI dialogs.
	uiManager *extensionUIManager

	// state tracks the client lifecycle state (atomic).
	state int32

	// closeOnce ensures Close is only executed once.
	closeOnce sync.Once
	// done is closed when the client has fully shut down.
	done chan struct{}
	// err holds the shutdown error, if any.
	err error

	// options
	provider   string
	model      string
	sessionDir string
	noSession  bool
	name       string
	workDir    string
	skills     []string
	env        []string
}

// ClientOption is a functional option for configuring a Client.
type ClientOption func(*Client)

// WithProvider sets the LLM provider (e.g., "anthropic", "openai").
func WithProvider(provider string) ClientOption {
	return func(c *Client) {
		c.provider = provider
	}
}

// WithModel sets the model pattern or ID.
func WithModel(model string) ClientOption {
	return func(c *Client) {
		c.model = model
	}
}

// WithSessionDir sets a custom session storage directory.
func WithSessionDir(dir string) ClientOption {
	return func(c *Client) {
		c.sessionDir = dir
	}
}

// WithNoSession disables session persistence.
func WithNoSession() ClientOption {
	return func(c *Client) {
		c.noSession = true
	}
}

// WithName sets the session display name at startup.
func WithName(name string) ClientOption {
	return func(c *Client) {
		c.name = name
	}
}

// WithWorkDir sets the working directory for the subprocess.
func WithWorkDir(dir string) ClientOption {
	return func(c *Client) {
		c.workDir = dir
	}
}

// WithSkill passes a --skill flag to the pi process. Repeatable — each call
// adds another skill path. Skills are loaded by pi at startup and are available
// as /skill:name commands for the agent to invoke.
//
// Paths can be:
//   - A single SKILL.md file
//   - A skill directory containing SKILL.md
//   - A directory of skill directories (recursively discovered)
//
// Example:
//
//	client, _ := pi.NewClient(
//	    pi.WithSkill("~/.pi/agent/skills/brave-search"),
//	    pi.WithSkill("./my-project-skills"),
//	)
func WithSkill(path string) ClientOption {
	return func(c *Client) {
		c.skills = append(c.skills, path)
	}
}

// WithEnv adds an environment variable for the pi subprocess. Repeatable.
// Use this to inject API keys or other secrets without exposing them
// in the parent process environment.
//
// Common environment variables:
//
//	ANTHROPIC_API_KEY    — Anthropic API key
//	OPENAI_API_KEY       — OpenAI API key
//	GOOGLE_API_KEY       — Google Gemini API key
//	GROQ_API_KEY         — Groq API key
//	DEEPSEEK_API_KEY     — DeepSeek API key
//
// Example:
//
//	client, _ := pi.NewClient(
//	    pi.WithEnv("ANTHROPIC_API_KEY", os.Getenv("ANTHROPIC_API_KEY")),
//	    pi.WithEnv("OPENAI_API_KEY", os.Getenv("OPENAI_API_KEY")),
//	)
//
// The subprocess inherits the parent's environment by default, then
// WithEnv entries are merged in. If you need to clear inherited vars,
// set them to empty string.
func WithEnv(key, value string) ClientOption {
	return func(c *Client) {
		c.env = append(c.env, key+"="+value)
	}
}

// WithEventHandler sets an event handler for typed event dispatch. When set, events
// are dispatched to the handler in addition to being sent on the Events channel.
func WithEventHandler(handler EventHandler) ClientOption {
	return func(c *Client) {
		c.eventHandler = handler
	}
}

// WithExtensionUI sets a handler for extension UI dialogs. When extension UI
// requests are detected on stdout, the handler is invoked and responses are
// automatically sent back on stdin.
func WithExtensionUI(handler ExtensionUIHandler) ClientOption {
	return func(c *Client) {
		c.uiManager = newExtensionUIManager(handler, func(v any) error {
			return c.jsonlWriter.Write(v)
		})
	}
}

// NewClient creates a new Client. The pi binary is not started until Start is called.
// Use ClientOption functions to configure the client.
func NewClient(opts ...ClientOption) (*Client, error) {
	c := &Client{
		responses: make(chan *Response, 100),
		events:    make(chan *Event, 100),
		pending:   make(map[string]chan *Response),
		done:      make(chan struct{}),
	}

	for _, opt := range opts {
		opt(c)
	}

	// Build command arguments
	args := []string{"--mode", "rpc"}
	if c.provider != "" {
		args = append(args, "--provider", c.provider)
	}
	if c.model != "" {
		args = append(args, "--model", c.model)
	}
	if c.sessionDir != "" {
		args = append(args, "--session-dir", c.sessionDir)
	}
	if c.noSession {
		args = append(args, "--no-session")
	}
	if c.name != "" {
		args = append(args, "--name", c.name)
	}
	for _, skill := range c.skills {
		args = append(args, "--skill", skill)
	}

	c.cmd = exec.Command("pi", args...)
	if c.workDir != "" {
		c.cmd.Dir = c.workDir
	}
	if len(c.env) > 0 {
		c.cmd.Env = append(os.Environ(), c.env...)
	}

	// Set up pipes
	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("pi-agent-go: create stdin pipe: %w", err)
	}
	c.stdin = stdin
	c.jsonlWriter = NewJSONLWriter(stdin)

	stdout, err := c.cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("pi-agent-go: create stdout pipe: %w", err)
	}
	c.stdout = stdout
	c.jsonlReader = NewJSONLReader(stdout)

	// Capture stderr to the parent process stderr
	c.cmd.Stderr = os.Stderr

	atomic.StoreInt32(&c.state, int32(ClientStateNew))

	return c, nil
}

// Start launches the pi subprocess and begins reading JSONL from stdout. Events and
// responses are dispatched to their respective channels.
//
// Start must be called exactly once. After Start returns successfully, the client
// is in the Running state and ready to accept commands via Send.
func (c *Client) Start() error {
	if atomic.LoadInt32(&c.state) != int32(ClientStateNew) {
		return fmt.Errorf("pi-agent-go: client already started or closed")
	}

	if err := c.cmd.Start(); err != nil {
		return fmt.Errorf("pi-agent-go: start pi process: %w", err)
	}

	atomic.StoreInt32(&c.state, int32(ClientStateRunning))

	// Start the reader goroutine
	go c.readLoop()

	return nil
}

// readLoop reads JSONL lines from stdout and dispatches them as responses or events.
func (c *Client) readLoop() {
	defer func() {
		// Drain and clean up
		close(c.responses)
		close(c.events)
		c.cleanupPending()

		// Wait for process to exit
		if c.cmd.Process != nil {
			c.err = c.cmd.Wait()
		}
		close(c.done)
	}()

	for {
		line, err := c.jsonlReader.ReadLine()
		if err != nil {
			if err != io.EOF {
				// Unexpected error — could log here
			}
			return
		}

		if len(line) == 0 {
			continue
		}

		// Check if this is a response
		if IsResponse(line) {
			var resp Response
			if err := json.Unmarshal(line, &resp); err != nil {
				continue
			}
			c.dispatchResponse(&resp)
			continue
		}

		// Check if this is an extension UI request
		if c.uiManager != nil {
			uiReq, err := DecodeExtensionUIRequest(line)
			if err == nil && uiReq != nil {
				if err := c.uiManager.handleRequest(uiReq); err != nil {
					// Could log here
				}
				continue
			}
		}

		// Treat as an event
		event, typed, err := DecodeEvent(line)
		if err != nil {
			continue
		}

		// Dispatch to handler if set
		if c.eventHandler != nil && typed != nil {
			DispatchEvent(c.eventHandler, typed)
		}

		// Send on event channel
		select {
		case c.events <- event:
		default:
			// Channel full — drop event to avoid blocking
		}
	}
}

// dispatchResponse routes a response to the appropriate pending request channel.
func (c *Client) dispatchResponse(resp *Response) {
	c.pendingMu.Lock()
	ch, ok := c.pending[resp.ID]
	if ok {
		delete(c.pending, resp.ID)
	}
	c.pendingMu.Unlock()

	if ok {
		select {
		case ch <- resp:
		default:
		}
		return
	}

	// No pending request — send on the general responses channel
	select {
	case c.responses <- resp:
	default:
	}
}

// cleanupPending closes all pending request channels.
func (c *Client) cleanupPending() {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
}

// Send writes a command to the pi process via stdin. The command is serialized as
// a JSONL record. Returns an error if the client is not running or if the write fails.
//
// To correlate the response, set the command's ID field before sending. The response
// will be delivered on the Responses channel with the matching ID.
func (c *Client) Send(cmd Command) error {
	if atomic.LoadInt32(&c.state) != int32(ClientStateRunning) {
		return fmt.Errorf("pi-agent-go: client not running")
	}
	return c.jsonlWriter.Write(cmd)
}

// SendContext is like Send but accepts a context for cancellation. It writes the
// command and waits for the corresponding response on the Responses channel.
// If a ctx deadline expires before the response arrives, it returns a context error.
//
// The command must have a non-empty ID for correlation. If the ID is empty, one is
// auto-generated.
func (c *Client) SendContext(ctx context.Context, cmd Command) (*Response, error) {
	if atomic.LoadInt32(&c.state) != int32(ClientStateRunning) {
		return nil, fmt.Errorf("pi-agent-go: client not running")
	}

	// Ensure command has an ID
	id := getCommandID(cmd)
	if id == "" {
		id = newUUID()
		setCommandID(cmd, id)
	}

	// Create a response channel for this request
	respCh := make(chan *Response, 1)
	c.pendingMu.Lock()
	c.pending[id] = respCh
	c.pendingMu.Unlock()

	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, id)
		close(respCh)
		c.pendingMu.Unlock()
	}()

	if err := c.jsonlWriter.Write(cmd); err != nil {
		return nil, fmt.Errorf("pi-agent-go: send: %w", err)
	}

	select {
	case resp := <-respCh:
		if resp == nil {
			return nil, fmt.Errorf("pi-agent-go: client closed before response")
		}
		return resp, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Responses returns a read-only channel of command responses. Responses include
// both correlated responses (with matching IDs) and uncorrelated responses.
func (c *Client) Responses() <-chan *Response {
	return c.responses
}

// Events returns a read-only channel of agent events. Events include streaming
// updates, tool execution progress, compaction notifications, etc.
func (c *Client) Events() <-chan *Event {
	return c.events
}

// Close shuts down the client. It sends an abort command, closes stdin, and waits
// for the subprocess to exit. Close is safe to call multiple times.
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		atomic.StoreInt32(&c.state, int32(ClientStateClosing))

		// Try to send abort
		abort := NewAbortCmd()
		c.jsonlWriter.Write(abort) //nolint:errcheck

		// Close stdin to signal the process
		c.stdin.Close()
		c.jsonlWriter.Close()

		// Wait for the read loop to finish
		<-c.done

		atomic.StoreInt32(&c.state, int32(ClientStateClosed))
	})

	<-c.done
	return c.err
}

// State returns the current client state.
func (c *Client) State() ClientState {
	return ClientState(atomic.LoadInt32(&c.state))
}

// --- Convenience methods ---

// Prompt sends a prompt command and returns the response.
func (c *Client) Prompt(ctx context.Context, message string) (*Response, error) {
	cmd := NewPromptCmd(message)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Steer sends a steer command and returns the response.
func (c *Client) Steer(ctx context.Context, message string) (*Response, error) {
	cmd := NewSteerCmd(message)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// FollowUp sends a follow_up command and returns the response.
func (c *Client) FollowUp(ctx context.Context, message string) (*Response, error) {
	cmd := NewFollowUpCmd(message)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Abort aborts the current agent operation.
func (c *Client) Abort(ctx context.Context) (*Response, error) {
	cmd := NewAbortCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Bash executes a shell command via the agent.
func (c *Client) Bash(ctx context.Context, command string) (*Response, error) {
	cmd := NewBashCmd(command)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// NewSession starts a fresh session.
func (c *Client) NewSession(ctx context.Context) (*Response, error) {
	cmd := NewNewSessionCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetState requests the current session state.
func (c *Client) GetState(ctx context.Context) (*Response, error) {
	cmd := NewGetStateCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetMessages requests all messages in the conversation.
func (c *Client) GetMessages(ctx context.Context) (*Response, error) {
	cmd := NewGetMessagesCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetModel switches to a specific model.
func (c *Client) SetModel(ctx context.Context, provider, modelID string) (*Response, error) {
	cmd := NewSetModelCmd(provider, modelID)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// CycleModel cycles to the next available model.
func (c *Client) CycleModel(ctx context.Context) (*Response, error) {
	cmd := NewCycleModelCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetAvailableModels lists all configured models.
func (c *Client) GetAvailableModels(ctx context.Context) (*Response, error) {
	cmd := NewGetAvailableModelsCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetThinkingLevel sets the reasoning/thinking level.
func (c *Client) SetThinkingLevel(ctx context.Context, level ThinkingLevel) (*Response, error) {
	cmd := NewSetThinkingLevelCmd(level)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// CycleThinkingLevel cycles through available thinking levels.
func (c *Client) CycleThinkingLevel(ctx context.Context) (*Response, error) {
	cmd := NewCycleThinkingLevelCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetSteeringMode sets the steering mode.
func (c *Client) SetSteeringMode(ctx context.Context, mode SteeringMode) (*Response, error) {
	cmd := NewSetSteeringModeCmd(mode)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetFollowUpMode sets the follow-up mode.
func (c *Client) SetFollowUpMode(ctx context.Context, mode FollowUpMode) (*Response, error) {
	cmd := NewSetFollowUpModeCmd(mode)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Compact manually compacts the conversation context.
func (c *Client) Compact(ctx context.Context) (*Response, error) {
	cmd := NewCompactCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetAutoCompaction enables or disables automatic compaction.
func (c *Client) SetAutoCompaction(ctx context.Context, enabled bool) (*Response, error) {
	cmd := NewSetAutoCompactionCmd(enabled)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetAutoRetry enables or disables automatic retry on transient errors.
func (c *Client) SetAutoRetry(ctx context.Context, enabled bool) (*Response, error) {
	cmd := NewSetAutoRetryCmd(enabled)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// AbortRetry aborts an in-progress retry.
func (c *Client) AbortRetry(ctx context.Context) (*Response, error) {
	cmd := NewAbortRetryCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// AbortBash aborts a running bash command.
func (c *Client) AbortBash(ctx context.Context) (*Response, error) {
	cmd := NewAbortBashCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetSessionStats requests token usage and cost statistics.
func (c *Client) GetSessionStats(ctx context.Context) (*Response, error) {
	cmd := NewGetSessionStatsCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// ExportHTML exports the session to an HTML file.
func (c *Client) ExportHTML(ctx context.Context) (*Response, error) {
	cmd := NewExportHTMLCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SwitchSession loads a different session file.
func (c *Client) SwitchSession(ctx context.Context, sessionPath string) (*Response, error) {
	cmd := NewSwitchSessionCmd(sessionPath)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Fork creates a new fork from a previous user message.
func (c *Client) Fork(ctx context.Context, entryID string) (*Response, error) {
	cmd := NewForkCmd(entryID)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// Clone duplicates the current active branch into a new session.
func (c *Client) Clone(ctx context.Context) (*Response, error) {
	cmd := NewCloneCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetForkMessages requests user messages available for forking.
func (c *Client) GetForkMessages(ctx context.Context) (*Response, error) {
	cmd := NewGetForkMessagesCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetLastAssistantText requests the text content of the last assistant message.
func (c *Client) GetLastAssistantText(ctx context.Context) (*Response, error) {
	cmd := NewGetLastAssistantTextCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// SetSessionName sets a display name for the current session.
func (c *Client) SetSessionName(ctx context.Context, name string) (*Response, error) {
	cmd := NewSetSessionNameCmd(name)
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// GetCommands requests available commands (extensions, prompt templates, skills).
func (c *Client) GetCommands(ctx context.Context) (*Response, error) {
	cmd := NewGetCommandsCmd()
	cmd.ID = newUUID()
	return c.SendContext(ctx, cmd)
}

// getCommandID extracts the ID from a command using reflection. Returns empty string
// if the command has no ID or if the ID field is not accessible.
func getCommandID(cmd Command) string {
	// Use type switch on known command types
	switch c := cmd.(type) {
	case *PromptCmd:
		return c.ID
	case *SteerCmd:
		return c.ID
	case *FollowUpCmd:
		return c.ID
	case *AbortCmd:
		return c.ID
	case *NewSessionCmd:
		return c.ID
	case *GetStateCmd:
		return c.ID
	case *GetMessagesCmd:
		return c.ID
	case *SetModelCmd:
		return c.ID
	case *CycleModelCmd:
		return c.ID
	case *GetAvailableModelsCmd:
		return c.ID
	case *SetThinkingLevelCmd:
		return c.ID
	case *CycleThinkingLevelCmd:
		return c.ID
	case *SetSteeringModeCmd:
		return c.ID
	case *SetFollowUpModeCmd:
		return c.ID
	case *CompactCmd:
		return c.ID
	case *SetAutoCompactionCmd:
		return c.ID
	case *SetAutoRetryCmd:
		return c.ID
	case *AbortRetryCmd:
		return c.ID
	case *BashCmd:
		return c.ID
	case *AbortBashCmd:
		return c.ID
	case *GetSessionStatsCmd:
		return c.ID
	case *ExportHTMLCmd:
		return c.ID
	case *SwitchSessionCmd:
		return c.ID
	case *ForkCmd:
		return c.ID
	case *CloneCmd:
		return c.ID
	case *GetForkMessagesCmd:
		return c.ID
	case *GetLastAssistantTextCmd:
		return c.ID
	case *SetSessionNameCmd:
		return c.ID
	case *GetCommandsCmd:
		return c.ID
	}
	return ""
}

// setCommandID sets the ID on a command. Uses type switch for known types.
func setCommandID(cmd Command, id string) {
	switch c := cmd.(type) {
	case *PromptCmd:
		c.ID = id
	case *SteerCmd:
		c.ID = id
	case *FollowUpCmd:
		c.ID = id
	case *AbortCmd:
		c.ID = id
	case *NewSessionCmd:
		c.ID = id
	case *GetStateCmd:
		c.ID = id
	case *GetMessagesCmd:
		c.ID = id
	case *SetModelCmd:
		c.ID = id
	case *CycleModelCmd:
		c.ID = id
	case *GetAvailableModelsCmd:
		c.ID = id
	case *SetThinkingLevelCmd:
		c.ID = id
	case *CycleThinkingLevelCmd:
		c.ID = id
	case *SetSteeringModeCmd:
		c.ID = id
	case *SetFollowUpModeCmd:
		c.ID = id
	case *CompactCmd:
		c.ID = id
	case *SetAutoCompactionCmd:
		c.ID = id
	case *SetAutoRetryCmd:
		c.ID = id
	case *AbortRetryCmd:
		c.ID = id
	case *BashCmd:
		c.ID = id
	case *AbortBashCmd:
		c.ID = id
	case *GetSessionStatsCmd:
		c.ID = id
	case *ExportHTMLCmd:
		c.ID = id
	case *SwitchSessionCmd:
		c.ID = id
	case *ForkCmd:
		c.ID = id
	case *CloneCmd:
		c.ID = id
	case *GetForkMessagesCmd:
		c.ID = id
	case *GetLastAssistantTextCmd:
		c.ID = id
	case *SetSessionNameCmd:
		c.ID = id
	case *GetCommandsCmd:
		c.ID = id
	}
}

// newUUID generates a simple UUID v4 string for request correlation.
func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b) //nolint:errcheck
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
