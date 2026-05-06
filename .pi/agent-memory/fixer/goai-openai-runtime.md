---
name: goai-openai-runtime
description: Chat runtime provider switch to OpenAI with gpt-5.4-mini.
type: project
---
- In this repo, `api/internal/agent/runtime.go` uses GoAI provider constructors directly.
- OpenAI provider path is `github.com/zendev-sh/goai/provider/openai`.
- Constructor is `openai.Chat(modelID, openai.WithAPIKey(key))`.
- For this slice, default model is `gpt-5.4-mini`.
- Missing API key error text was updated to mention `OPENAI_API_KEY`.
