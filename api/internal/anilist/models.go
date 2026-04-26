package anilist

// GraphQL response structures
type GraphQLResponse struct {
	Data   *Data `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors,omitempty"`
}

type Data struct {
	Media *Media `json:"Media,omitempty"`
	Page  *Page  `json:"Page,omitempty"`
}

type Page struct {
	Media    []Media  `json:"media,omitempty"`
	PageInfo PageInfo `json:"pageInfo"`
}

type PageInfo struct {
	Total       int  `json:"total"`
	CurrentPage int  `json:"currentPage"`
	LastPage    int  `json:"lastPage"`
	HasNextPage bool `json:"hasNextPage"`
	PerPage     int  `json:"perPage"`
}

type Media struct {
	ID                int                `json:"id"`
	IDMal             *int               `json:"idMal"`
	Title             Title              `json:"title"`
	Description       string             `json:"description"`
	CoverImage        CoverImage         `json:"coverImage"`
	BannerImage       string             `json:"bannerImage"`
	Genres            []string           `json:"genres"`
	Episodes          *int               `json:"episodes"`
	Duration          *int               `json:"duration"`
	Status            string             `json:"status"`
	IsAdult           bool               `json:"isAdult"`
	Season            string             `json:"season"`
	SeasonYear        *int               `json:"seasonYear"`
	Studios           Studios            `json:"studios"`
	AverageScore      *int               `json:"averageScore"`
	Popularity        int                `json:"popularity"`
	NextAiringEpisode *NextAiringEpisode `json:"nextAiringEpisode"`
	StartDate         FuzzyDate          `json:"startDate"`
	EndDate           FuzzyDate          `json:"endDate"`
	Format            string             `json:"format"`
	Source            string             `json:"source"`
}

type Title struct {
	Romaji  string `json:"romaji"`
	English string `json:"english"`
	Native  string `json:"native"`
}

type CoverImage struct {
	Large      string `json:"large"`
	ExtraLarge string `json:"extraLarge"`
	Medium     string `json:"medium"`
}

type Studios struct {
	Nodes []Studio `json:"nodes"`
}

type Studio struct {
	Name              string `json:"name"`
	IsAnimationStudio bool   `json:"isAnimationStudio"`
}

type NextAiringEpisode struct {
	AiringAt        int `json:"airingAt"`
	TimeUntilAiring int `json:"timeUntilAiring"`
	Episode         int `json:"episode"`
}

type FuzzyDate struct {
	Year  *int `json:"year"`
	Month *int `json:"month"`
	Day   *int `json:"day"`
}

// Season constants
const (
	SeasonWinter = "WINTER"
	SeasonSpring = "SPRING"
	SeasonSummer = "SUMMER"
	SeasonFall   = "FALL"
)

// Status constants
const (
	StatusFinished       = "FINISHED"
	StatusReleasing      = "RELEASING"
	StatusNotYetReleased = "NOT_YET_RELEASED"
	StatusCancelled      = "CANCELLED"
	StatusHiatus         = "HIATUS"
)
