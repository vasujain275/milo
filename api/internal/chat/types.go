package chat

import (
	"encoding/json"
	"time"
)

const (
	RunStatusEventName    = "run.status"
	MessageDeltaEventName = "message.delta"
	MessageCompletedName  = "message.completed"
	RunErrorEventName     = "run.error"
)

const (
	MessagePartTextType          = "text"
	MessagePartTitleCardsType    = "title_cards"
	MessagePartConfirmActionType = "confirm_action"
)

const (
	RunQueuedStatus    = "queued"
	RunRunningStatus   = "running"
	RunStreamingStatus = "streaming"
	RunCompletedStatus = "completed"
	RunStoppedStatus   = "stopped"
)

const (
	ActionPendingStatus   = "pending"
	ActionConfirmedStatus = "confirmed"
	ActionCanceledStatus  = "canceled"
	ActionExpiredStatus   = "expired"
	ActionFailedStatus    = "failed"
)

const (
	ActionWatchlistAddKind = "watchlist_add"
	ActionWatchedMarkKind  = "watched_mark"
)

type SendMessageHandoff struct {
	SourceSurface string `json:"source_surface,omitempty"`
	Prompt        string `json:"prompt,omitempty"`
	TitleID       string `json:"title_id,omitempty"`
	TitleName     string `json:"title_name,omitempty"`
	MediaType     string `json:"media_type,omitempty"`
	FeedID        string `json:"feed_id,omitempty"`
	SectionID     string `json:"section_id,omitempty"`
	CardID        string `json:"card_id,omitempty"`
	Rationale     string `json:"rationale,omitempty"`
	Context       string `json:"context,omitempty"`
}

type SendMessageRequest struct {
	Message        string              `json:"message"`
	ConversationID string              `json:"conversation_id,omitempty"`
	Handoff        *SendMessageHandoff `json:"handoff,omitempty"`
}

type SendMessageResponse struct {
	RunID          string `json:"run_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	Status         string `json:"status"`
}

type ListMessagesRequest struct {
	ConversationID string `json:"conversation_id,omitempty"`
	Limit          int32  `json:"limit,omitempty"`
	Offset         int32  `json:"offset,omitempty"`
}

type ThreadMessage struct {
	ID             string        `json:"id"`
	ConversationID string        `json:"conversation_id"`
	Role           string        `json:"role"`
	Content        string        `json:"content,omitempty"`
	Parts          []MessagePart `json:"parts,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
}

type ListMessagesResponse struct {
	ConversationID string          `json:"conversation_id"`
	Messages       []ThreadMessage `json:"messages"`
}

type RunControlResponse struct {
	RunID  string `json:"run_id"`
	Status string `json:"status"`
}

type ActionControlResponse struct {
	ActionID string `json:"action_id"`
	Status   string `json:"status"`
}

type CreatePendingActionRequest struct {
	ConversationID string          `json:"conversation_id,omitempty"`
	Kind           string          `json:"kind"`
	TitleID        string          `json:"title_id,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
}

type TitleCardItem struct {
	TitleID     string            `json:"title_id"`
	MediaType   string            `json:"media_type"`
	Title       string            `json:"title"`
	Year        int               `json:"year"`
	PosterURL   string            `json:"poster_url,omitempty"`
	QuickReason string            `json:"quick_reason,omitempty"`
	ProviderIDs map[string]string `json:"provider_ids,omitempty"`
}

type MessagePart struct {
	Type        string          `json:"type"`
	Text        string          `json:"text,omitempty"`
	Items       []TitleCardItem `json:"items,omitempty"`
	ActionID    string          `json:"action_id,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	TitleID     string          `json:"title_id,omitempty"`
	Label       string          `json:"label,omitempty"`
	ConfirmText string          `json:"confirm_text,omitempty"`
	CancelText  string          `json:"cancel_text,omitempty"`
	Status      string          `json:"status,omitempty"`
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
	return MessagePart{Type: MessagePartTextType, Text: text}
}

func TitleCardsPart(items ...TitleCardItem) MessagePart {
	return MessagePart{Type: MessagePartTitleCardsType, Items: items}
}

func ConfirmActionPart(actionID, kind, titleID, label, confirmText, cancelText string) MessagePart {
	return MessagePart{
		Type:        MessagePartConfirmActionType,
		ActionID:    actionID,
		Kind:        kind,
		TitleID:     titleID,
		Label:       label,
		ConfirmText: confirmText,
		CancelText:  cancelText,
	}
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
