package chat

import (
	"context"
	"fmt"
	"strings"

	pf "github.com/The-Pocket/PocketFlow-Go"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider/openai"
)

type Service struct {
	model  string
	apiKey string
}

func NewService(model, apiKey string) *Service {
	if model == "" {
		model = "gpt-5-mini"
	}
	return &Service{model: model, apiKey: apiKey}
}

func (s *Service) Stream(ctx context.Context, req StreamRequest, emit func(StreamEvent) error) error {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return fmt.Errorf("message is required")
	}
	if strings.TrimSpace(s.apiKey) == "" {
		return fmt.Errorf("chat provider not configured: OPENAI_API_KEY is missing")
	}

	start := pf.NewNode().
		SetPrep(func(_ *pf.PfContext, params map[string]any) (any, error) {
			message, _ := params["message"].(string)
			message = strings.TrimSpace(message)
			if message == "" {
				return nil, fmt.Errorf("message is required")
			}
			params["message"] = message
			return nil, nil
		}).
		SetExec(func(_ *pf.PfContext, params map[string]any, _ any) (any, error) {
			message, _ := params["message"].(string)
			stream, err := goai.StreamText(ctx, openai.Chat(s.model, openai.WithAPIKey(s.apiKey)),
				goai.WithSystem("You are Milo, a concise movie and anime recommendation assistant. Answer directly and keep it short."),
				goai.WithPrompt(message),
			)
			if err != nil {
				return nil, err
			}
			for text := range stream.TextStream() {
				if text == "" {
					continue
				}
				if err := emit(StreamEvent{Type: "delta", Text: text}); err != nil {
					return nil, err
				}
			}
			if err := stream.Err(); err != nil {
				return nil, err
			}
			return nil, nil
		}).
		SetPost(func(_ *pf.PfContext, _ map[string]any, _ any, _ any) (string, error) {
			if err := emit(StreamEvent{Type: "done"}); err != nil {
				return "", err
			}
			return pf.DefaultAction, nil
		})

	flowRunner := pf.NewFlow(start)
	flowRunner.SetParams(map[string]any{"message": message})
	_, err := flowRunner.Run(pf.WithParam(ctx, nil))
	return err
}
