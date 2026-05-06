package chat

const (
	RunStatusEventName    = "run.status"
	MessageDeltaEventName = "message.delta"
	MessageCompletedName  = "message.completed"
	RunErrorEventName     = "run.error"
)

type SendMessageRequest struct {
	Message        string `json:"message"`
	ConversationID string `json:"conversation_id,omitempty"`
}

type SendMessageResponse struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

type RunControlResponse struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

type ActionControlResponse struct {
	ActionID string `json:"action_id"`
	Status   string `json:"status"`
}

type MessagePart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type MessageCompletedData struct {
	Parts []MessagePart `json:"parts"`
}

type RunStatusEvent struct {
	Type   string `json:"type"`
	RunID  string `json:"run_id,omitempty"`
	Status string `json:"status"`
}

type MessageDeltaEvent struct {
	Type  string `json:"type"`
	RunID string `json:"run_id,omitempty"`
	Text  string `json:"text,omitempty"`
}

type MessageCompletedEvent struct {
	Type  string               `json:"type"`
	RunID string               `json:"run_id,omitempty"`
	Data  MessageCompletedData `json:"data"`
}

type RunErrorEvent struct {
	Type    string `json:"type"`
	RunID   string `json:"run_id,omitempty"`
	Message string `json:"message"`
}

func TextPart(text string) MessagePart {
	return MessagePart{Type: "text", Text: text}
}

func NewRunStatusEvent(runID, status string) RunStatusEvent {
	return RunStatusEvent{Type: RunStatusEventName, RunID: runID, Status: status}
}

func NewMessageDeltaEvent(runID, text string) MessageDeltaEvent {
	return MessageDeltaEvent{Type: MessageDeltaEventName, RunID: runID, Text: text}
}

func NewMessageCompletedEvent(runID string, parts ...MessagePart) MessageCompletedEvent {
	return MessageCompletedEvent{Type: MessageCompletedName, RunID: runID, Data: MessageCompletedData{Parts: parts}}
}

func NewRunErrorEvent(runID, message string) RunErrorEvent {
	return RunErrorEvent{Type: RunErrorEventName, RunID: runID, Message: message}
}
