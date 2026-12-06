package auth

import "time"

// instructionContractVersion changes when the closed route or its typed slots change.
const instructionContractVersion = 1

type instructionIntent string

const (
	instructionCancel                 instructionIntent = "cancel"
	instructionCommandNextUp          instructionIntent = "command_next_up"
	instructionCommandMarkWatched     instructionIntent = "command_mark_watched"
	instructionRecommendation         instructionIntent = "recommendation"
	instructionDiscussion             instructionIntent = "discussion"
	instructionWatchlistProposal      instructionIntent = "watchlist_proposal"
	instructionEpisodeWatchedProposal instructionIntent = "episode_watched_proposal"
	instructionMemoryProposal         instructionIntent = "memory_proposal"
	instructionOrdinaryConversation   instructionIntent = "ordinary_conversation"
	instructionClarify                instructionIntent = "clarify"
	instructionUnsupported            instructionIntent = "unsupported"
)

// These are planning ceilings for the router integration, not runtime enforcement.
const (
	instructionMaxModelCalls                = 1
	instructionMaxReads                     = 3
	instructionMaxGeneralInputTokens        = 1200
	instructionMaxOutputTokens              = 200
	instructionMaxRecommendationInputTokens = 2000
	instructionRequestDeadline              = 8 * time.Second
)
