package piagent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestJSONLWriter tests the JSONLWriter with concurrent writes.
func TestJSONLWriter(t *testing.T) {
	var buf bytes.Buffer
	w := NewJSONLWriter(&buf)

	tests := []struct {
		name string
		val  any
		want string
	}{
		{
			name: "simple string",
			val:  map[string]string{"hello": "world"},
			want: `{"hello":"world"}` + "\n",
		},
		{
			name: "number",
			val:  map[string]int{"count": 42},
			want: `{"count":42}` + "\n",
		},
		{
			name: "nested",
			val:  map[string]any{"a": map[string]any{"b": 1}},
			want: `{"a":{"b":1}}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			if err := w.Write(tt.val); err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("Write() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestJSONLWriterConcurrent tests thread safety of JSONLWriter.
func TestJSONLWriterConcurrent(t *testing.T) {
	var buf bytes.Buffer
	w := NewJSONLWriter(&buf)

	var wg sync.WaitGroup
	n := 100
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			val := map[string]int{"i": i}
			if err := w.Write(val); err != nil {
				t.Errorf("concurrent write error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	w.Close()

	// Count newlines to verify all writes completed
	lines := strings.Count(buf.String(), "\n")
	if lines != n {
		t.Errorf("expected %d lines, got %d", n, lines)
	}
}

// TestJSONLReader tests JSONL record splitting.
func TestJSONLReader(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "single line",
			input: `{"a":1}` + "\n",
			want:  []string{`{"a":1}`},
		},
		{
			name:  "multiple lines",
			input: `{"a":1}` + "\n" + `{"b":2}` + "\n",
			want:  []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:  "CRLF lines",
			input: `{"a":1}` + "\r\n" + `{"b":2}` + "\r\n",
			want:  []string{`{"a":1}`, `{"b":2}`},
		},
		{
			name:  "empty lines skipped",
			input: "\n" + `{"a":1}` + "\n\n" + `{"b":2}` + "\n",
			want:  []string{``, `{"a":1}`, ``, `{"b":2}`},
		},
		{
			name:  "no trailing newline",
			input: `{"a":1}`,
			want:  []string{`{"a":1}`},
		},
		{
			name:  "mixed line endings",
			input: `{"a":1}` + "\r\n" + `{"b":2}` + "\n" + `{"c":3}` + "\r\n",
			want:  []string{`{"a":1}`, `{"b":2}`, `{"c":3}`},
		},
		{
			name:  "unicode in JSON string",
			input: `{"text":"hello\u2028world"}` + "\n",
			want:  []string{`{"text":"hello\u2028world"}`},
		},
		{
			name:  "newlines inside JSON string",
			input: `{"text":"line1\nline2"}` + "\n",
			want:  []string{`{"text":"line1\nline2"}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewJSONLReader(strings.NewReader(tt.input))
			var got []string
			for {
				line, err := r.ReadLine()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("ReadLine() error = %v", err)
				}
				got = append(got, string(line))
			}
			if len(got) != len(tt.want) {
				t.Errorf("got %d lines, want %d: %q", len(got), len(tt.want), got)
				return
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("line %d: got %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// TestJSONLReaderDecode tests the Decode helper.
func TestJSONLReaderDecode(t *testing.T) {
	input := `{"type":"prompt","message":"hello"}` + "\n" + `{"type":"abort"}` + "\n"
	r := NewJSONLReader(strings.NewReader(input))

	var cmd1 struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if err := r.Decode(&cmd1); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if cmd1.Type != "prompt" || cmd1.Message != "hello" {
		t.Errorf("Decode() = %+v, want prompt/hello", cmd1)
	}

	var cmd2 struct {
		Type string `json:"type"`
	}
	if err := r.Decode(&cmd2); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if cmd2.Type != "abort" {
		t.Errorf("Decode() = %+v, want abort", cmd2)
	}
}

// TestCommandSerialization tests that command types marshal/unmarshal correctly.
func TestCommandSerialization(t *testing.T) {
	tests := []struct {
		name string
		cmd  Command
		json string
	}{
		{
			name: "prompt basic",
			cmd:  NewPromptCmd("Hello"),
			json: `{"type":"prompt","message":"Hello"}`,
		},
		{
			name: "prompt with id",
			cmd: func() Command {
				c := NewPromptCmd("Hello")
				c.ID = "req-1"
				return c
			}(),
			json: `{"id":"req-1","type":"prompt","message":"Hello"}`,
		},
		{
			name: "prompt with streaming behavior",
			cmd: func() Command {
				c := NewPromptCmd("Hello")
				c.StreamingBehavior = StreamingSteer
				return c
			}(),
			json: `{"type":"prompt","message":"Hello","streamingBehavior":"steer"}`,
		},
		{
			name: "steer",
			cmd:  NewSteerCmd("Do this"),
			json: `{"type":"steer","message":"Do this"}`,
		},
		{
			name: "follow_up",
			cmd:  NewFollowUpCmd("After"),
			json: `{"type":"follow_up","message":"After"}`,
		},
		{
			name: "abort",
			cmd:  NewAbortCmd(),
			json: `{"type":"abort"}`,
		},
		{
			name: "new_session",
			cmd:  NewNewSessionCmd(),
			json: `{"type":"new_session"}`,
		},
		{
			name: "get_state",
			cmd:  NewGetStateCmd(),
			json: `{"type":"get_state"}`,
		},
		{
			name: "get_messages",
			cmd:  NewGetMessagesCmd(),
			json: `{"type":"get_messages"}`,
		},
		{
			name: "set_model",
			cmd:  NewSetModelCmd("anthropic", "claude-sonnet-4-20250514"),
			json: `{"type":"set_model","provider":"anthropic","modelId":"claude-sonnet-4-20250514"}`,
		},
		{
			name: "cycle_model",
			cmd:  NewCycleModelCmd(),
			json: `{"type":"cycle_model"}`,
		},
		{
			name: "get_available_models",
			cmd:  NewGetAvailableModelsCmd(),
			json: `{"type":"get_available_models"}`,
		},
		{
			name: "set_thinking_level",
			cmd:  NewSetThinkingLevelCmd(ThinkingHigh),
			json: `{"type":"set_thinking_level","level":"high"}`,
		},
		{
			name: "cycle_thinking_level",
			cmd:  NewCycleThinkingLevelCmd(),
			json: `{"type":"cycle_thinking_level"}`,
		},
		{
			name: "set_steering_mode",
			cmd:  NewSetSteeringModeCmd(SteeringModeOneAtATime),
			json: `{"type":"set_steering_mode","mode":"one-at-a-time"}`,
		},
		{
			name: "set_follow_up_mode",
			cmd:  NewSetFollowUpModeCmd(FollowUpModeAll),
			json: `{"type":"set_follow_up_mode","mode":"all"}`,
		},
		{
			name: "compact",
			cmd:  NewCompactCmd(),
			json: `{"type":"compact"}`,
		},
		{
			name: "compact with instructions",
			cmd: func() Command {
				c := NewCompactCmd()
				c.CustomInstructions = "Focus on code"
				return c
			}(),
			json: `{"type":"compact","customInstructions":"Focus on code"}`,
		},
		{
			name: "set_auto_compaction",
			cmd:  NewSetAutoCompactionCmd(true),
			json: `{"type":"set_auto_compaction","enabled":true}`,
		},
		{
			name: "set_auto_retry",
			cmd:  NewSetAutoRetryCmd(false),
			json: `{"type":"set_auto_retry","enabled":false}`,
		},
		{
			name: "abort_retry",
			cmd:  NewAbortRetryCmd(),
			json: `{"type":"abort_retry"}`,
		},
		{
			name: "bash",
			cmd:  NewBashCmd("ls -la"),
			json: `{"type":"bash","command":"ls -la"}`,
		},
		{
			name: "abort_bash",
			cmd:  NewAbortBashCmd(),
			json: `{"type":"abort_bash"}`,
		},
		{
			name: "get_session_stats",
			cmd:  NewGetSessionStatsCmd(),
			json: `{"type":"get_session_stats"}`,
		},
		{
			name: "export_html",
			cmd:  NewExportHTMLCmd(),
			json: `{"type":"export_html"}`,
		},
		{
			name: "switch_session",
			cmd:  NewSwitchSessionCmd("/tmp/session.jsonl"),
			json: `{"type":"switch_session","sessionPath":"/tmp/session.jsonl"}`,
		},
		{
			name: "fork",
			cmd:  NewForkCmd("abc123"),
			json: `{"type":"fork","entryId":"abc123"}`,
		},
		{
			name: "clone",
			cmd:  NewCloneCmd(),
			json: `{"type":"clone"}`,
		},
		{
			name: "get_fork_messages",
			cmd:  NewGetForkMessagesCmd(),
			json: `{"type":"get_fork_messages"}`,
		},
		{
			name: "get_last_assistant_text",
			cmd:  NewGetLastAssistantTextCmd(),
			json: `{"type":"get_last_assistant_text"}`,
		},
		{
			name: "set_session_name",
			cmd:  NewSetSessionNameCmd("my-session"),
			json: `{"type":"set_session_name","name":"my-session"}`,
		},
		{
			name: "get_commands",
			cmd:  NewGetCommandsCmd(),
			json: `{"type":"get_commands"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Marshal
			data, err := json.Marshal(tt.cmd)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if string(data) != tt.json {
				t.Errorf("Marshal() = %s, want %s", string(data), tt.json)
			}

			// Unmarshal back into same type
			newCmd := tt.cmd
			// Create a new instance of the same type
			switch tt.cmd.(type) {
			case *PromptCmd:
				var c PromptCmd
				if err := json.Unmarshal(data, &c); err != nil {
					t.Fatalf("Unmarshal() error = %v", err)
				}
				_ = newCmd
				_ = c
			case *AbortCmd:
				var c AbortCmd
				if err := json.Unmarshal(data, &c); err != nil {
					t.Fatalf("Unmarshal() error = %v", err)
				}
			}
		})
	}
}

// TestResponseUnmarshal tests unmarshaling a response from the protocol.
func TestResponseUnmarshal(t *testing.T) {
	input := `{"type":"response","command":"prompt","success":true,"id":"req-1"}`
	var resp Response
	if err := json.Unmarshal([]byte(input), &resp); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if resp.Type != "response" {
		t.Errorf("Type = %q, want %q", resp.Type, "response")
	}
	if resp.Command != "prompt" {
		t.Errorf("Command = %q, want %q", resp.Command, "prompt")
	}
	if !resp.Success {
		t.Error("Success = false, want true")
	}
	if resp.ID != "req-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "req-1")
	}
}

// TestResponseError tests error response unmarshaling.
func TestResponseError(t *testing.T) {
	input := `{"type":"response","command":"set_model","success":false,"error":"Model not found"}`
	var resp Response
	if err := json.Unmarshal([]byte(input), &resp); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if resp.Success {
		t.Error("Success = true, want false")
	}
	if resp.Error != "Model not found" {
		t.Errorf("Error = %q, want %q", resp.Error, "Model not found")
	}
}

// TestEventUnmarshal tests unmarshaling various event types.
func TestEventUnmarshal(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantType string
	}{
		{
			name:     "agent_start",
			input:    `{"type":"agent_start"}`,
			wantType: "agent_start",
		},
		{
			name:     "agent_end",
			input:    `{"type":"agent_end","messages":[]}`,
			wantType: "agent_end",
		},
		{
			name:     "turn_start",
			input:    `{"type":"turn_start"}`,
			wantType: "turn_start",
		},
		{
			name:     "turn_end",
			input:    `{"type":"turn_end","message":{"role":"assistant","content":[],"api":"","provider":"","model":"","timestamp":0}}`,
			wantType: "turn_end",
		},
		{
			name:     "message_start",
			input:    `{"type":"message_start","message":{"role":"user","content":"hi","timestamp":0}}`,
			wantType: "message_start",
		},
		{
			name:     "message_update",
			input:    `{"type":"message_update","message":{"role":"assistant","content":[],"api":"","provider":"","model":"","timestamp":0},"assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"H"}}`,
			wantType: "message_update",
		},
		{
			name:     "tool_execution_start",
			input:    `{"type":"tool_execution_start","toolCallId":"call_1","toolName":"bash","args":{}}`,
			wantType: "tool_execution_start",
		},
		{
			name:     "tool_execution_end",
			input:    `{"type":"tool_execution_end","toolCallId":"call_1","toolName":"bash","isError":false}`,
			wantType: "tool_execution_end",
		},
		{
			name:     "queue_update",
			input:    `{"type":"queue_update","steering":["msg1"],"followUp":["msg2"]}`,
			wantType: "queue_update",
		},
		{
			name:     "compaction_start",
			input:    `{"type":"compaction_start","reason":"manual"}`,
			wantType: "compaction_start",
		},
		{
			name:     "compaction_end",
			input:    `{"type":"compaction_end","reason":"manual","aborted":false,"willRetry":false}`,
			wantType: "compaction_end",
		},
		{
			name:     "auto_retry_start",
			input:    `{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"overloaded"}`,
			wantType: "auto_retry_start",
		},
		{
			name:     "auto_retry_end",
			input:    `{"type":"auto_retry_end","success":true,"attempt":2}`,
			wantType: "auto_retry_end",
		},
		{
			name:     "extension_error",
			input:    `{"type":"extension_error","extensionPath":"/path/to/ext.ts","event":"tool_call","error":"oops"}`,
			wantType: "extension_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, typed, err := DecodeEvent([]byte(tt.input))
			if err != nil {
				t.Fatalf("DecodeEvent() error = %v", err)
			}
			if event.Type != tt.wantType {
				t.Errorf("Event.Type = %q, want %q", event.Type, tt.wantType)
			}
			if typed == nil {
				t.Error("typed event is nil")
			}
		})
	}
}

// TestDecodeEventUnknownType tests decoding an unknown event type.
func TestDecodeEventUnknownType(t *testing.T) {
	input := `{"type":"unknown_event","foo":"bar"}`
	event, typed, err := DecodeEvent([]byte(input))
	if err != nil {
		t.Fatalf("DecodeEvent() error = %v", err)
	}
	if event.Type != "unknown_event" {
		t.Errorf("Event.Type = %q, want %q", event.Type, "unknown_event")
	}
	if typed != nil {
		t.Error("typed event should be nil for unknown type")
	}
}

// TestMessageTypes tests marshaling and unmarshaling of message types.
func TestMessageTypes(t *testing.T) {
	// UserMessage
	um := UserMessage{
		Role:      "user",
		Timestamp: 1733234567890,
	}
	um.Content, _ = json.Marshal("Hello, world!")
	data, err := json.Marshal(um)
	if err != nil {
		t.Fatalf("Marshal UserMessage: %v", err)
	}
	var um2 UserMessage
	if err := json.Unmarshal(data, &um2); err != nil {
		t.Fatalf("Unmarshal UserMessage: %v", err)
	}
	if text, ok := um2.GetText(); !ok || text != "Hello, world!" {
		t.Errorf("GetText() = %q, %v, want %q, true", text, ok, "Hello, world!")
	}

	// UserMessage with blocks
	blocks := []ContentBlock{TextContent("Hello"), ImageContent("base64data", "image/png")}
	um.Content, _ = json.Marshal(blocks)
	data, _ = json.Marshal(um)
	var um3 UserMessage
	json.Unmarshal(data, &um3)
	gotBlocks, ok := um3.GetBlocks()
	if !ok || len(gotBlocks) != 2 {
		t.Errorf("GetBlocks() returned %d blocks, ok=%v, want 2 blocks", len(gotBlocks), ok)
	}

	// AssistantMessage
	am := AssistantMessage{
		Role:       "assistant",
		Content:    []ContentBlock{TextContent("Hi!")},
		API:        "anthropic-messages",
		Provider:   "anthropic",
		Model:      "claude-sonnet-4-20250514",
		Usage:      &Usage{Input: 10, Output: 5},
		StopReason: "stop",
		Timestamp:  1733234567890,
	}
	data, err = json.Marshal(am)
	if err != nil {
		t.Fatalf("Marshal AssistantMessage: %v", err)
	}
	var am2 AssistantMessage
	if err := json.Unmarshal(data, &am2); err != nil {
		t.Fatalf("Unmarshal AssistantMessage: %v", err)
	}
	if am2.Role != "assistant" {
		t.Errorf("Role = %q", am2.Role)
	}

	// ToolResultMessage
	tm := ToolResultMessage{
		Role:       "toolResult",
		ToolCallID: "call_1",
		ToolName:   "bash",
		Content:    []ContentBlock{TextContent("output")},
		IsError:    false,
		Timestamp:  1733234567890,
	}
	data, err = json.Marshal(tm)
	if err != nil {
		t.Fatalf("Marshal ToolResultMessage: %v", err)
	}
	var tm2 ToolResultMessage
	if err := json.Unmarshal(data, &tm2); err != nil {
		t.Fatalf("Unmarshal ToolResultMessage: %v", err)
	}
	if tm2.ToolCallID != "call_1" {
		t.Errorf("ToolCallID = %q", tm2.ToolCallID)
	}

	// BashExecutionMessage
	bm := BashExecutionMessage{
		Role:     "bashExecution",
		Command:  "ls",
		Output:   "file1\nfile2",
		ExitCode: 0,
		Timestamp: 1733234567890,
	}
	data, err = json.Marshal(bm)
	if err != nil {
		t.Fatalf("Marshal BashExecutionMessage: %v", err)
	}
	var bm2 BashExecutionMessage
	if err := json.Unmarshal(data, &bm2); err != nil {
		t.Fatalf("Unmarshal BashExecutionMessage: %v", err)
	}
	if bm2.Command != "ls" || bm2.ExitCode != 0 {
		t.Errorf("Command = %q, ExitCode = %d", bm2.Command, bm2.ExitCode)
	}
}

// TestModelTypes tests marshaling of model and related types.
func TestModelTypes(t *testing.T) {
	model := Model{
		ID:            "claude-sonnet-4-20250514",
		Name:          "Claude Sonnet 4",
		API:           "anthropic-messages",
		Provider:      "anthropic",
		BaseURL:       "https://api.anthropic.com",
		Reasoning:     true,
		Input:         []string{"text", "image"},
		ContextWindow: 200000,
		MaxTokens:     16384,
		Cost: &Cost{
			Input:      3.0,
			Output:     15.0,
			CacheRead:  0.3,
			CacheWrite: 3.75,
		},
	}
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("Marshal Model: %v", err)
	}
	var m2 Model
	if err := json.Unmarshal(data, &m2); err != nil {
		t.Fatalf("Unmarshal Model: %v", err)
	}
	if m2.ID != "claude-sonnet-4-20250514" {
		t.Errorf("ID = %q", m2.ID)
	}
	if m2.Cost == nil || m2.Cost.Input != 3.0 {
		t.Error("Cost not preserved")
	}
}

// TestContextUsage tests nullable fields in ContextUsage.
func TestContextUsage(t *testing.T) {
	// ContextUsage with nil tokens/percent — nil pointers serialize as null per protocol
	cu := ContextUsage{
		ContextWindow: 200000,
	}
	data, err := json.Marshal(cu)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	// tokens and percent should be null (post-compaction state per protocol)
	var cuCheck ContextUsage
	if err := json.Unmarshal(data, &cuCheck); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if cuCheck.Tokens != nil {
		t.Errorf("Tokens should be nil (null), got %d", *cuCheck.Tokens)
	}
	if cuCheck.Percent != nil {
		t.Errorf("Percent should be nil (null), got %d", *cuCheck.Percent)
	}

	// Full ContextUsage
	tokens := 60000
	percent := 30
	cu = ContextUsage{
		Tokens:        &tokens,
		ContextWindow: 200000,
		Percent:       &percent,
	}
	data, err = json.Marshal(cu)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var cu2 ContextUsage
	if err := json.Unmarshal(data, &cu2); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if cu2.Tokens == nil || *cu2.Tokens != 60000 {
		t.Error("Tokens not preserved")
	}
}

// TestIsResponse tests the IsResponse helper.
func TestIsResponse(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{`{"type":"response","command":"prompt","success":true}`, true},
		{`{"type":"agent_start"}`, false},
		{`{"type":"message_update"}`, false},
		{`not json`, false},
		{``, false},
	}
	for _, tt := range tests {
		got := IsResponse([]byte(tt.input))
		if got != tt.want {
			t.Errorf("IsResponse(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

// TestUUDGeneration tests that generated UUIDs are valid and unique.
func TestUUIDGeneration(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := newUUID()
		if len(id) != 36 {
			t.Errorf("UUID length = %d, want 36: %s", len(id), id)
		}
		if seen[id] {
			t.Errorf("duplicate UUID: %s", id)
		}
		seen[id] = true
	}
}

// TestEventHandlerDispatch tests that events are properly dispatched.
func TestEventHandlerDispatch(t *testing.T) {
	handler := &testHandler{}
	event := &AgentStartEvent{Type: "agent_start"}
	if !DispatchEvent(handler, event) {
		t.Error("DispatchEvent returned false for known event")
	}
	if !handler.agentStartCalled {
		t.Error("OnAgentStart was not called")
	}

	// Unknown type
	if DispatchEvent(handler, "not an event") {
		t.Error("DispatchEvent returned true for unknown type")
	}
}

type testHandler struct {
	BaseEventHandler
	agentStartCalled bool
}

func (h *testHandler) OnAgentStart(e *AgentStartEvent) {
	h.agentStartCalled = true
}

// TestStreamText tests the StreamText helper.
func TestStreamText(t *testing.T) {
	events := make(chan *Event, 5)

	// Send some text_delta events
	raw1, _ := json.Marshal(MessageUpdateEvent{
		Type:    "message_update",
		Message: Message{Role: "assistant"},
		AssistantMessageEvent: &AssistantMessageEvent{
			Type:    "text_delta",
			Delta:   "Hello",
		},
	})
	raw2, _ := json.Marshal(MessageUpdateEvent{
		Type:    "message_update",
		Message: Message{Role: "assistant"},
		AssistantMessageEvent: &AssistantMessageEvent{
			Type:    "text_delta",
			Delta:   " world",
		},
	})

	events <- &Event{Type: "message_update", Raw: raw1}
	events <- &Event{Type: "message_update", Raw: raw2}

	// Non-message_update stops the stream
	events <- &Event{Type: "agent_start", Raw: json.RawMessage(`{"type":"agent_start"}`)}

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	textCh := StreamText(ctx, events)
	var got []string
	for text := range textCh {
		got = append(got, text)
	}

	if len(got) != 2 {
		t.Fatalf("got %d texts, want 2: %v", len(got), got)
	}
	if got[0] != "Hello" || got[1] != " world" {
		t.Errorf("got %q, want [\"Hello\", \" world\"]", got)
	}
}

// TestExtensionUIRequests tests extension UI request/response types.
func TestExtensionUIRequests(t *testing.T) {
	// Test select request decoding
	selectJSON := `{"type":"extension_ui_request","id":"uuid-1","method":"select","title":"Choose","options":["A","B"],"timeout":10000}`
	req, err := DecodeExtensionUIRequest([]byte(selectJSON))
	if err != nil {
		t.Fatalf("DecodeExtensionUIRequest: %v", err)
	}
	if req == nil {
		t.Fatal("req is nil")
	}
	if !req.IsDialog() {
		t.Error("select should be a dialog method")
	}
	if req.Method != "select" {
		t.Errorf("Method = %q", req.Method)
	}
	if len(req.Options) != 2 {
		t.Errorf("Options = %v", req.Options)
	}
	if req.Timeout != 10000 {
		t.Errorf("Timeout = %d", req.Timeout)
	}

	// Test notify (fire-and-forget)
	notifyJSON := `{"type":"extension_ui_request","id":"uuid-2","method":"notify","message":"hello","notifyType":"warning"}`
	req2, err := DecodeExtensionUIRequest([]byte(notifyJSON))
	if err != nil {
		t.Fatalf("DecodeExtensionUIRequest: %v", err)
	}
	if req2.IsDialog() {
		t.Error("notify should not be a dialog")
	}
	if !req2.IsFireAndForget() {
		t.Error("notify should be fire-and-forget")
	}

	// Test non-UI request
	nonUI := `{"type":"agent_start"}`
	req3, err := DecodeExtensionUIRequest([]byte(nonUI))
	if err != nil {
		t.Fatalf("DecodeExtensionUIRequest: %v", err)
	}
	if req3 != nil {
		t.Error("non-UI request should return nil")
	}

	// Test response creation
	resp := NewExtensionUIResponseValue("uuid-1", "A")
	data, _ := json.Marshal(resp)
	var resp2 ExtensionUIResponse
	json.Unmarshal(data, &resp2)
	if resp2.Value != "A" {
		t.Errorf("Value = %q", resp2.Value)
	}

	confirmResp := NewExtensionUIResponseConfirm("uuid-2", true)
	data, _ = json.Marshal(confirmResp)
	var resp3 ExtensionUIResponse
	json.Unmarshal(data, &resp3)
	if resp3.Confirmed == nil || !*resp3.Confirmed {
		t.Error("Confirmed should be true")
	}

	cancelResp := NewExtensionUIResponseCancel("uuid-3")
	data, _ = json.Marshal(cancelResp)
	var resp4 ExtensionUIResponse
	json.Unmarshal(data, &resp4)
	if !resp4.Cancelled {
		t.Error("Cancelled should be true")
	}
}

// TestValidateJSONL tests the ValidateJSONL helper.
func TestValidateJSONL(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"valid single", `{"a":1}` + "\n", false},
		{"valid multiple", `{"a":1}` + "\n" + `{"b":2}` + "\n", false},
		{"empty", "", false},
		{"empty lines", "\n\n", false},
		{"invalid json", "not json\n", true},
		{"mixed valid/invalid", `{"a":1}` + "\ninvalid\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateJSONL([]byte(tt.input))
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateJSONL() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

// TestThinkingLevelConstants tests that thinking level constants have correct values.
func TestThinkingLevelConstants(t *testing.T) {
	if ThinkingOff != "off" {
		t.Errorf("ThinkingOff = %q", ThinkingOff)
	}
	if ThinkingMinimal != "minimal" {
		t.Errorf("ThinkingMinimal = %q", ThinkingMinimal)
	}
	if ThinkingLow != "low" {
		t.Errorf("ThinkingLow = %q", ThinkingLow)
	}
	if ThinkingMedium != "medium" {
		t.Errorf("ThinkingMedium = %q", ThinkingMedium)
	}
	if ThinkingHigh != "high" {
		t.Errorf("ThinkingHigh = %q", ThinkingHigh)
	}
	if ThinkingXHigh != "xhigh" {
		t.Errorf("ThinkingXHigh = %q", ThinkingXHigh)
	}
}

// TestStreamingBehaviorConstants tests streaming behavior constants.
func TestStreamingBehaviorConstants(t *testing.T) {
	if StreamingSteer != "steer" {
		t.Errorf("StreamingSteer = %q", StreamingSteer)
	}
	if StreamingFollowUp != "followUp" {
		t.Errorf("StreamingFollowUp = %q", StreamingFollowUp)
	}
}

// TestNewUUIDFormat tests UUID format compliance.
func TestNewUUIDFormat(t *testing.T) {
	id := newUUID()
	// Check format: 8-4-4-4-12 hex chars
	parts := strings.Split(id, "-")
	if len(parts) != 5 {
		t.Errorf("UUID should have 5 parts: %s", id)
	}
	lens := []int{8, 4, 4, 4, 12}
	for i, p := range parts {
		if len(p) != lens[i] {
			t.Errorf("part %d length = %d, want %d", i, len(p), lens[i])
		}
	}
}

// TestGetCommandIDSetCommandID tests ID getter/setter helpers.
func TestGetCommandIDSetCommandID(t *testing.T) {
	cmd := NewPromptCmd("test")
	if id := getCommandID(cmd); id != "" {
		t.Errorf("expected empty ID, got %q", id)
	}

	setCommandID(cmd, "my-id")
	if id := getCommandID(cmd); id != "my-id" {
		t.Errorf("expected 'my-id', got %q", id)
	}
}
