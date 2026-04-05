package onboarding

// GetStaticQuizQuestions returns the predefined taste quiz questions
func GetStaticQuizQuestions() []QuizQuestion {
	return []QuizQuestion{
		{
			ID:          "welcome",
			Type:        QuestionTypeSingleChoice,
			Prompt:      "What kind of mood are you usually in when you watch something?",
			MiloMessage: "Hey! I'm Milo, your personal entertainment guide. Let's figure out what you love watching!",
			Options: []Option{
				{Value: "relaxed", Label: "Relaxed & Chill", Description: "I watch to unwind"},
				{Value: "excited", Label: "Hyped & Engaged", Description: "I want adrenaline"},
				{Value: "curious", Label: "Curious & Thoughtful", Description: "I like to think"},
				{Value: "emotional", Label: "Emotional & Deep", Description: "I want to feel things"},
			},
		},
		{
			ID:          "genres",
			Type:        QuestionTypeMultiChip,
			Prompt:      "Pick your favorite genres",
			MiloMessage: "Great choice! Now, what genres do you gravitate towards?",
			MinSelect:   2,
			MaxSelect:   5,
			Options: []Option{
				{Value: "action", Label: "Action"},
				{Value: "comedy", Label: "Comedy"},
				{Value: "drama", Label: "Drama"},
				{Value: "sci-fi", Label: "Sci-Fi"},
				{Value: "horror", Label: "Horror"},
				{Value: "romance", Label: "Romance"},
				{Value: "thriller", Label: "Thriller"},
				{Value: "fantasy", Label: "Fantasy"},
				{Value: "anime", Label: "Anime"},
				{Value: "documentary", Label: "Documentary"},
			},
		},
		{
			ID:          "content_type",
			Type:        QuestionTypeMultiChip,
			Prompt:      "What do you watch?",
			MiloMessage: "Nice picks! Now, what do you usually watch?",
			MinSelect:   1,
			MaxSelect:   3,
			Options: []Option{
				{Value: "movies", Label: "Movies", Description: "Feature films"},
				{Value: "series", Label: "TV Series", Description: "Shows and dramas"},
				{Value: "anime", Label: "Anime", Description: "Japanese animation"},
			},
		},
		{
			ID:          "content_grid",
			Type:        QuestionTypeMovieGrid,
			Prompt:      "Tap any titles you've seen and enjoyed",
			MiloMessage: "Let's see your taste! Pick some titles you've loved.",
			Genre:       "action",
		},
		{
			ID:          "themes",
			Type:        QuestionTypeMultiChip,
			Prompt:      "What themes resonate with you?",
			MiloMessage: "Almost there! What story themes pull you in?",
			MinSelect:   1,
			MaxSelect:   4,
			Options: []Option{
				{Value: "revenge", Label: "Revenge"},
				{Value: "redemption", Label: "Redemption"},
				{Value: "coming-of-age", Label: "Coming of Age"},
				{Value: "survival", Label: "Survival"},
				{Value: "love", Label: "Love & Romance"},
				{Value: "mystery", Label: "Mystery"},
				{Value: "adventure", Label: "Adventure"},
				{Value: "power", Label: "Power & Ambition"},
			},
		},
		{
			ID:          "pacing",
			Type:        QuestionTypeSingleChoice,
			Prompt:      "How do you like your stories paced?",
			MiloMessage: "One more! Do you prefer slow burns or fast-paced action?",
			Options: []Option{
				{Value: "slow-burn", Label: "Slow Burn", Description: "Build-up and payoff"},
				{Value: "balanced", Label: "Balanced", Description: "Mix of both"},
				{Value: "fast-paced", Label: "Fast-Paced", Description: "Non-stop action"},
			},
		},
	}
}
