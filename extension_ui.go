package piagent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// ExtensionUIRequest represents a request from an extension for user interaction.
// All requests have type "extension_ui_request", a unique ID, and a method field.
type ExtensionUIRequest struct {
	// Type is always "extension_ui_request".
	Type string `json:"type"`
	// ID is a unique request identifier for dialog correlation.
	ID string `json:"id"`
	// Method is the UI method being invoked.
	Method string `json:"method"`

	// --- select ---
	// Title is the prompt title (used by select, confirm, input, editor).
	Title string `json:"title,omitempty"`
	// Options is the list of choices (select only).
	Options []string `json:"options,omitempty"`

	// --- confirm ---
	// Message is the confirmation message (confirm) or notification text (notify).
	Message string `json:"message,omitempty"`

	// --- input ---
	// Placeholder is the input placeholder text.
	Placeholder string `json:"placeholder,omitempty"`

	// --- editor ---
	// Prefill is the initial text content for the editor.
	Prefill string `json:"prefill,omitempty"`

	// --- dialog timeout ---
	// Timeout is the timeout in milliseconds. The agent auto-resolves if the client
	// doesn't respond in time. Only present on dialog methods.
	Timeout int `json:"timeout,omitempty"`

	// --- notify ---
	// NotifyType is the notification type: "info", "warning", or "error".
	NotifyType string `json:"notifyType,omitempty"`

	// --- setStatus ---
	// StatusKey is the status entry key.
	StatusKey string `json:"statusKey,omitempty"`
	// StatusText is the status text. Omit or send nil to clear.
	StatusText *string `json:"statusText,omitempty"`

	// --- setWidget ---
	// WidgetKey is the widget identifier.
	WidgetKey string `json:"widgetKey,omitempty"`
	// WidgetLines is the array of text lines for the widget.
	WidgetLines []string `json:"widgetLines,omitempty"`
	// WidgetPlacement is "aboveEditor" (default) or "belowEditor".
	WidgetPlacement string `json:"widgetPlacement,omitempty"`

	// --- setTitle ---
	// (Title field above is reused for setTitle)

	// --- set_editor_text ---
	// Text is the text to set in the editor.
	Text string `json:"text,omitempty"`
}

// IsDialog returns true if this is a dialog method that expects a response
// (select, confirm, input, editor).
func (r *ExtensionUIRequest) IsDialog() bool {
	switch r.Method {
	case "select", "confirm", "input", "editor":
		return true
	}
	return false
}

// IsFireAndForget returns true if this is a fire-and-forget method that does
// not expect a response (notify, setStatus, setWidget, setTitle, set_editor_text).
func (r *ExtensionUIRequest) IsFireAndForget() bool {
	return !r.IsDialog()
}

// ExtensionUIResponse is the client's response to a dialog ExtensionUIRequest.
// Only dialog methods expect a response; fire-and-forget methods do not.
type ExtensionUIResponse struct {
	// Type is always "extension_ui_response".
	Type string `json:"type"`
	// ID must match the request ID.
	ID string `json:"id"`

	// Value is the response value for select, input, and editor.
	Value string `json:"value,omitempty"`
	// Confirmed is the response for confirm (true/false).
	Confirmed *bool `json:"confirmed,omitempty"`
	// Cancelled indicates the dialog was dismissed.
	Cancelled bool `json:"cancelled,omitempty"`
}

// NewExtensionUIResponseValue creates a value response for select, input, or editor.
func NewExtensionUIResponseValue(id, value string) *ExtensionUIResponse {
	return &ExtensionUIResponse{
		Type:  "extension_ui_response",
		ID:    id,
		Value: value,
	}
}

// NewExtensionUIResponseConfirm creates a confirmation response.
func NewExtensionUIResponseConfirm(id string, confirmed bool) *ExtensionUIResponse {
	return &ExtensionUIResponse{
		Type:      "extension_ui_response",
		ID:        id,
		Confirmed: &confirmed,
	}
}

// NewExtensionUIResponseCancel creates a cancellation response for any dialog.
func NewExtensionUIResponseCancel(id string) *ExtensionUIResponse {
	return &ExtensionUIResponse{
		Type:      "extension_ui_response",
		ID:        id,
		Cancelled: true,
	}
}

// ExtensionUIHandler is the interface for handling extension UI requests.
// Implement this to provide custom handling for dialogs.
type ExtensionUIHandler interface {
	// HandleSelect is called for select dialogs. Return the selected option, or
	// an empty string and cancelled=true to dismiss.
	HandleSelect(ctx context.Context, req *ExtensionUIRequest) (value string, cancelled bool, err error)
	// HandleConfirm is called for confirmation dialogs.
	HandleConfirm(ctx context.Context, req *ExtensionUIRequest) (confirmed bool, cancelled bool, err error)
	// HandleInput is called for text input dialogs.
	HandleInput(ctx context.Context, req *ExtensionUIRequest) (value string, cancelled bool, err error)
	// HandleEditor is called for multi-line editor dialogs.
	HandleEditor(ctx context.Context, req *ExtensionUIRequest) (value string, cancelled bool, err error)
	// HandleFireAndForget is called for fire-and-forget methods (notify, setStatus, etc.).
	// These do not require a response; the method is purely informational.
	HandleFireAndForget(ctx context.Context, req *ExtensionUIRequest)
}

// extensionUIManager handles the extension UI sub-protocol. It reads requests from
// a channel and dispatches them to the handler. For dialog methods, it sends the
// response back through the send function.
type extensionUIManager struct {
	handler ExtensionUIHandler
	send    func(any) error
	mu      sync.Mutex
	// Pending tracks in-flight dialog requests for timeout/cancellation.
	pending map[string]context.CancelFunc
}

func newExtensionUIManager(handler ExtensionUIHandler, send func(any) error) *extensionUIManager {
	return &extensionUIManager{
		handler: handler,
		send:    send,
		pending: make(map[string]context.CancelFunc),
	}
}

// handleRequest processes an extension UI request. For dialog methods, it calls
// the appropriate handler, builds a response, and sends it. For fire-and-forget
// methods, it just calls the handler.
func (m *extensionUIManager) handleRequest(req *ExtensionUIRequest) error {
	if req.IsFireAndForget() {
		m.handler.HandleFireAndForget(context.Background(), req)
		return nil
	}

	// Dialog methods — use timeout if present
	ctx := context.Background()
	var cancel context.CancelFunc
	if req.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.Timeout)*time.Millisecond)
		defer cancel()
	}

	m.mu.Lock()
	m.pending[req.ID] = cancel
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.pending, req.ID)
		m.mu.Unlock()
	}()

	var resp *ExtensionUIResponse

	switch req.Method {
	case "select":
		value, cancelled, err := m.handler.HandleSelect(ctx, req)
		if err != nil {
			return fmt.Errorf("handle select %q: %w", req.ID, err)
		}
		if cancelled {
			resp = NewExtensionUIResponseCancel(req.ID)
		} else {
			resp = NewExtensionUIResponseValue(req.ID, value)
		}
	case "confirm":
		confirmed, cancelled, err := m.handler.HandleConfirm(ctx, req)
		if err != nil {
			return fmt.Errorf("handle confirm %q: %w", req.ID, err)
		}
		if cancelled {
			resp = NewExtensionUIResponseCancel(req.ID)
		} else {
			resp = NewExtensionUIResponseConfirm(req.ID, confirmed)
		}
	case "input":
		value, cancelled, err := m.handler.HandleInput(ctx, req)
		if err != nil {
			return fmt.Errorf("handle input %q: %w", req.ID, err)
		}
		if cancelled {
			resp = NewExtensionUIResponseCancel(req.ID)
		} else {
			resp = NewExtensionUIResponseValue(req.ID, value)
		}
	case "editor":
		value, cancelled, err := m.handler.HandleEditor(ctx, req)
		if err != nil {
			return fmt.Errorf("handle editor %q: %w", req.ID, err)
		}
		if cancelled {
			resp = NewExtensionUIResponseCancel(req.ID)
		} else {
			resp = NewExtensionUIResponseValue(req.ID, value)
		}
	default:
		// Unknown dialog method — ignore
		return nil
	}

	return m.send(resp)
}

// DecodeExtensionUIRequest decodes a JSON line into an ExtensionUIRequest.
// Returns nil if the line is not an extension UI request.
func DecodeExtensionUIRequest(line []byte) (*ExtensionUIRequest, error) {
	var t struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(line, &t); err != nil {
		return nil, err
	}
	if t.Type != "extension_ui_request" {
		return nil, nil
	}
	var req ExtensionUIRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return nil, fmt.Errorf("decode extension ui request: %w", err)
	}
	return &req, nil
}
