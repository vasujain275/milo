package anilist

// GraphQL response structures.
type GraphQLResponse struct {
	Data   *Data          `json:"data"`
	Errors []GraphQLError `json:"errors,omitempty"`
}

type GraphQLError struct {
	Message string `json:"message"`
}

type Data struct {
	Media     *Media     `json:"Media,omitempty"`
	Page      *Page      `json:"Page,omitempty"`
	Character *Character `json:"Character,omitempty"`
	Staff     *Staff     `json:"Staff,omitempty"`
	Studio    *Studio    `json:"Studio,omitempty"`
}

type Page struct {
	Media      []Media     `json:"media,omitempty"`
	Characters []Character `json:"characters,omitempty"`
	Staff      []Staff     `json:"staff,omitempty"`
	Studios    []Studio    `json:"studios,omitempty"`
	MediaList  []MediaList `json:"mediaList,omitempty"`
	PageInfo   PageInfo    `json:"pageInfo"`
}

// MediaPage is an alias for Page for media-oriented list responses.
type MediaPage = Page

type PageInfo struct {
	Total       int  `json:"total"`
	CurrentPage int  `json:"currentPage"`
	LastPage    int  `json:"lastPage"`
	HasNextPage bool `json:"hasNextPage"`
	PerPage     int  `json:"perPage"`
}

type Media struct {
	ID                int                      `json:"id"`
	IDMal             *int                     `json:"idMal"`
	Title             Title                    `json:"title"`
	Description       string                   `json:"description"`
	CoverImage        CoverImage               `json:"coverImage"`
	BannerImage       string                   `json:"bannerImage"`
	Genres            []string                 `json:"genres"`
	Tags              []MediaTag               `json:"tags,omitempty"`
	Episodes          *int                     `json:"episodes"`
	Duration          *int                     `json:"duration"`
	Status            string                   `json:"status"`
	IsAdult           bool                     `json:"isAdult"`
	Season            string                   `json:"season"`
	SeasonYear        *int                     `json:"seasonYear"`
	Format            string                   `json:"format"`
	Source            string                   `json:"source"`
	SiteURL           string                   `json:"siteUrl"`
	AverageScore      *int                     `json:"averageScore"`
	MeanScore         *int                     `json:"meanScore"`
	Popularity        int                      `json:"popularity"`
	Favourites        int                      `json:"favourites"`
	Rankings          []Ranking                `json:"rankings,omitempty"`
	Trailer           *Trailer                 `json:"trailer,omitempty"`
	ExternalLinks     []ExternalLink           `json:"externalLinks,omitempty"`
	StreamingEpisodes []StreamingEpisode       `json:"streamingEpisodes,omitempty"`
	Relations         MediaConnection          `json:"relations,omitempty"`
	Recommendations   RecommendationConnection `json:"recommendations,omitempty"`
	Characters        CharacterConnection      `json:"characters,omitempty"`
	Staff             StaffConnection          `json:"staff,omitempty"`
	Studios           Studios                  `json:"studios"`
	NextAiringEpisode *NextAiringEpisode       `json:"nextAiringEpisode"`
	StartDate         FuzzyDate                `json:"startDate"`
	EndDate           FuzzyDate                `json:"endDate"`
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

type Image struct {
	Large  string `json:"large"`
	Medium string `json:"medium"`
}

type MediaTag struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Rank           int    `json:"rank"`
	IsMediaSpoiler bool   `json:"isMediaSpoiler"`
	Category       string `json:"category"`
}

type Ranking struct {
	Rank    int    `json:"rank"`
	Type    string `json:"type"`
	AllTime bool   `json:"allTime"`
}

type Trailer struct {
	ID        string `json:"id"`
	Site      string `json:"site"`
	Thumbnail string `json:"thumbnail"`
}

type ExternalLink struct {
	ID       int    `json:"id"`
	Url      string `json:"url"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Language string `json:"language"`
	Color    string `json:"color"`
}

type StreamingEpisode struct {
	Title     string `json:"title"`
	Thumbnail string `json:"thumbnail"`
	Url       string `json:"url"`
	Site      string `json:"site"`
}

type MediaConnection struct {
	Nodes []Media `json:"nodes,omitempty"`
}

type RecommendationConnection struct {
	Nodes []Recommendation `json:"nodes,omitempty"`
}

type Recommendation struct {
	Rating int    `json:"rating"`
	Media  *Media `json:"media,omitempty"`
}

type CharacterConnection struct {
	Nodes []Character `json:"nodes,omitempty"`
}

type StaffConnection struct {
	Nodes []Staff `json:"nodes,omitempty"`
}

type Character struct {
	ID          int             `json:"id"`
	Name        Name            `json:"name"`
	Image       Image           `json:"image"`
	Description string          `json:"description"`
	Gender      string          `json:"gender"`
	Age         string          `json:"age"`
	DateOfBirth FuzzyDate       `json:"dateOfBirth"`
	BloodType   string          `json:"bloodType"`
	Favourites  int             `json:"favourites"`
	SiteURL     string          `json:"siteUrl"`
	Media       MediaConnection `json:"media,omitempty"`
}

type Staff struct {
	ID                 int             `json:"id"`
	Name               Name            `json:"name"`
	Image              Image           `json:"image"`
	Description        string          `json:"description"`
	Gender             string          `json:"gender"`
	DateOfBirth        FuzzyDate       `json:"dateOfBirth"`
	DateOfDeath        FuzzyDate       `json:"dateOfDeath"`
	Age                int             `json:"age"`
	HomeTown           string          `json:"homeTown"`
	LanguageV2         string          `json:"languageV2"`
	PrimaryOccupations []string        `json:"primaryOccupations"`
	YearsActive        []int           `json:"yearsActive"`
	Favourites         int             `json:"favourites"`
	SiteURL            string          `json:"siteUrl"`
	StaffMedia         MediaConnection `json:"staffMedia,omitempty"`
}

type Studio struct {
	ID                int             `json:"id"`
	Name              string          `json:"name"`
	IsAnimationStudio bool            `json:"isAnimationStudio"`
	Favourites        int             `json:"favourites"`
	SiteURL           string          `json:"siteUrl"`
	Media             MediaConnection `json:"media,omitempty"`
}

type Studios struct {
	Nodes []Studio `json:"nodes"`
}

type MediaList struct {
	ID        int      `json:"id"`
	Status    string   `json:"status"`
	Score     *float64 `json:"score"`
	Progress  *int     `json:"progress"`
	UpdatedAt *int     `json:"updatedAt"`
	Media     *Media   `json:"media,omitempty"`
}

type Name struct {
	First         string `json:"first"`
	Middle        string `json:"middle"`
	Last          string `json:"last"`
	Full          string `json:"full"`
	Native        string `json:"native"`
	UserPreferred string `json:"userPreferred"`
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

// Media type constants.
const (
	MediaTypeAnime = "ANIME"
	MediaTypeManga = "MANGA"
)

// Browse kinds.
const (
	BrowseTrending = "TRENDING"
	BrowsePopular  = "POPULAR"
	BrowseSeasonal = "SEASONAL"
	BrowseTopRated = "TOP_RATED"
	BrowseUpcoming = "UPCOMING"
)

// Season constants.
const (
	SeasonWinter = "WINTER"
	SeasonSpring = "SPRING"
	SeasonSummer = "SUMMER"
	SeasonFall   = "FALL"
)

// Status constants.
const (
	StatusFinished       = "FINISHED"
	StatusReleasing      = "RELEASING"
	StatusNotYetReleased = "NOT_YET_RELEASED"
	StatusCancelled      = "CANCELLED"
	StatusHiatus         = "HIATUS"
)
