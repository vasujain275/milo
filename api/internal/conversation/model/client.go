package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	openAIEndpoint       = "https://api.openai.com/v1/chat/completions"
	callTimeout          = 20 * time.Second
	maxMessages          = 12
	maxRequestBytes      = 16 << 10
	maxResponseBytes     = 64 << 10
	maxResponseTextBytes = 8 << 10
	maxCompletionTokens  = 512
)

var (
	ErrDisabled        = errors.New("conversation model is disabled")
	ErrUnavailable     = errors.New("conversation model is unavailable")
	ErrInvalidResponse = errors.New("conversation model returned an invalid response")
	ErrTimeout         = errors.New("conversation model timed out")
)

type Config struct {
	Provider string
	APIKey   string
	Endpoint string
	Model    string
}

func (c Config) Validate() error {
	provider := strings.TrimSpace(c.Provider)
	switch provider {
	case "", "disabled":
		if strings.TrimSpace(c.APIKey) != "" || strings.TrimSpace(c.Endpoint) != "" || strings.TrimSpace(c.Model) != "" {
			return errors.New("conversation model settings require an enabled provider")
		}
	case "openai":
		if strings.TrimSpace(c.APIKey) == "" || strings.TrimSpace(c.Model) == "" || strings.TrimSpace(c.Endpoint) != "" {
			return errors.New("CONVERSATION_API_KEY and CONVERSATION_MODEL are required for openai; endpoint is fixed")
		}
		if strings.ContainsAny(c.APIKey, "\r\n") {
			return errors.New("CONVERSATION_API_KEY is invalid")
		}
	case "compatible":
		if strings.TrimSpace(c.APIKey) == "" || strings.TrimSpace(c.Endpoint) == "" || strings.TrimSpace(c.Model) == "" {
			return errors.New("CONVERSATION_API_KEY, CONVERSATION_ENDPOINT, and CONVERSATION_MODEL are required for compatible")
		}
		if strings.ContainsAny(c.APIKey, "\r\n") {
			return errors.New("CONVERSATION_API_KEY is invalid")
		}
		u, err := url.Parse(strings.TrimSpace(c.Endpoint))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/chat/completions") {
			return errors.New("CONVERSATION_ENDPOINT must be an HTTPS chat completions URL without credentials, query, or fragment")
		}
	default:
		return errors.New("CONVERSATION_PROVIDER must be disabled, openai, or compatible")
	}
	return nil
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Client interface {
	Complete(context.Context, []Message) (string, error)
}

type client struct {
	endpoint string
	apiKey   string
	model    string
	http     *http.Client
	disabled bool
}

func New(config Config) (Client, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	provider := strings.TrimSpace(config.Provider)
	if provider == "" || provider == "disabled" {
		return client{disabled: true}, nil
	}
	endpoint := openAIEndpoint
	if provider == "compatible" {
		endpoint = strings.TrimRight(strings.TrimSpace(config.Endpoint), "/")
	}
	return client{
		endpoint: endpoint,
		apiKey:   strings.TrimSpace(config.APIKey),
		model:    strings.TrimSpace(config.Model),
		http:     providerHTTPClient(nil),
	}, nil
}

func providerHTTPClient(base *http.Client) *http.Client {
	client := &http.Client{Timeout: callTimeout}
	if base != nil {
		*client = *base
		client.Timeout = callTimeout
	}
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

func (c client) Complete(ctx context.Context, messages []Message) (string, error) {
	return c.complete(ctx, messages, maxCompletionTokens)
}

// CompleteWithMaxTokens keeps feature-specific completion budgets on the
// configured client without changing the Client interface used by fixtures.
func (c client) CompleteWithMaxTokens(ctx context.Context, messages []Message, maxTokens int) (string, error) {
	if maxTokens < 1 || maxTokens > maxCompletionTokens {
		return "", errors.New("conversation model token limit is invalid")
	}
	return c.complete(ctx, messages, maxTokens)
}

func (c client) complete(ctx context.Context, messages []Message, maxTokens int) (string, error) {
	if c.disabled {
		return "", ErrDisabled
	}
	if err := validateMessages(messages); err != nil {
		return "", err
	}
	payload, err := json.Marshal(struct {
		Model     string    `json:"model"`
		Messages  []Message `json:"messages"`
		MaxTokens int       `json:"max_completion_tokens"`
		Stream    bool      `json:"stream"`
	}{Model: c.model, Messages: messages, MaxTokens: maxTokens, Stream: false})
	if err != nil || len(payload) > maxRequestBytes {
		return "", errors.New("conversation model request exceeds limits")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("conversation model request is invalid")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "", ErrTimeout
		}
		return "", ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", ErrUnavailable
	}
	if mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		return "", ErrInvalidResponse
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return "", ErrInvalidResponse
	}
	var decoded struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   string            `json:"content"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil || len(decoded.Choices) != 1 {
		return "", ErrInvalidResponse
	}
	choice := decoded.Choices[0]
	text := strings.TrimSpace(choice.Message.Content)
	if choice.FinishReason != "stop" || len(choice.Message.ToolCalls) != 0 || text == "" || len(text) > maxResponseTextBytes {
		return "", ErrInvalidResponse
	}
	return text, nil
}

func validateMessages(messages []Message) error {
	if len(messages) == 0 || len(messages) > maxMessages {
		return fmt.Errorf("conversation model message count exceeds limits")
	}
	total := 0
	for _, message := range messages {
		if message.Role != "system" && message.Role != "developer" && message.Role != "user" && message.Role != "assistant" {
			return errors.New("conversation model message role is invalid")
		}
		if strings.TrimSpace(message.Content) == "" {
			return errors.New("conversation model message is empty")
		}
		total += len(message.Content)
		if total > maxRequestBytes {
			return errors.New("conversation model request exceeds limits")
		}
	}
	return nil
}
