package auth

import (
	"regexp"
	"strings"
)

var (
	conversationClauseSeparator = regexp.MustCompile(`(?i)\b(?:and then|then|also|and)\b`)
	conversationReadClause      = regexp.MustCompile(`(?i)^(?:tell me about|discuss|what do you think about|what is|who is|find|search for|look up|show me|recommend|suggest|pick|choose)\s+.+$`)
	conversationWriteHint       = regexp.MustCompile(`(?i)^(?:please\s+|maybe\s+)?(?:add|put|save|mark|set)\b`)
)

type conversationClauseKind uint8

const (
	conversationClauseOther conversationClauseKind = iota
	conversationClauseRead
	conversationClauseWrite
)

// conversationClarification recognizes only explicit conjunctions of supported
// read and write language. It deliberately does not infer conjunctions from
// title text: each side of a connector must independently look like an intent.
func conversationClarification(req conversationTurnRequest) string {
	// Typed fields and explicit selections own the request. Do not let free text
	// override them; their validators handle conflicting structured fields.
	if req.NextPick != nil || req.Discussion != nil || strings.TrimSpace(req.TitleQuery) != "" || req.TitleType != "" {
		return ""
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return ""
	}
	parts := conversationClauseSeparator.Split(text, -1)
	if len(parts) < 2 {
		return ""
	}
	// Keep work bounded. A request with many explicit conjunctions is too
	// ambiguous to classify safely, so ask before any specialist or model runs.
	if len(parts) > 4 {
		return "Which one should I handle first?"
	}
	kinds := make([]conversationClauseKind, 0, len(parts))
	for _, part := range parts {
		kind := classifyConversationClause(strings.Trim(part, " \t.,!?;:"))
		if kind != conversationClauseOther {
			kinds = append(kinds, kind)
		}
	}
	reads, writes := 0, 0
	for _, kind := range kinds {
		switch kind {
		case conversationClauseRead:
			reads++
		case conversationClauseWrite:
			writes++
		}
	}
	if reads > 1 || writes > 1 || (reads > 0 && writes > 0) {
		return "Which one should I handle first?"
	}
	return ""
}

func classifyConversationClause(text string) conversationClauseKind {
	if text == "" {
		return conversationClauseOther
	}
	intent := parseConversationActionIntent(text)
	if intent.action != "" {
		return conversationClauseWrite
	}
	if conversationWriteHint.MatchString(text) {
		// A recognizable but incomplete write still cannot be safely combined
		// with another request.
		return conversationClauseWrite
	}
	request := conversationTurnRequest{}
	request.Text = text
	if _, ok := request.nextPickIntent(); ok || conversationReadClause.MatchString(text) {
		return conversationClauseRead
	}
	return conversationClauseOther
}
