package metadata

import (
	"strconv"
	"time"

	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/tmdb"
)

// MapAniListToMetadata converts AniList Media to unified TitleMetadata
func MapAniListToMetadata(al *anilist.Media) *TitleMetadata {
	title := al.Title.English
	if title == "" {
		title = al.Title.Romaji
	}

	var nextAiring *time.Time
	if al.NextAiringEpisode != nil {
		t := time.Unix(int64(al.NextAiringEpisode.AiringAt), 0)
		nextAiring = &t
	}

	var year int
	if al.SeasonYear != nil {
		year = *al.SeasonYear
	} else if al.StartDate.Year != nil {
		year = *al.StartDate.Year
	}

	var rating float64
	if al.AverageScore != nil {
		rating = float64(*al.AverageScore) / 10.0
	}

	return &TitleMetadata{
		ProviderID:    strconv.Itoa(al.ID),
		Provider:      "anilist",
		Title:         title,
		OriginalTitle: al.Title.Native,
		Synopsis:      al.Description,
		TitleType:     "anime",
		PosterURL:     al.CoverImage.ExtraLarge,
		BackdropURL:   al.BannerImage,
		Genres:        al.Genres,
		Year:          year,
		Status:        mapAniListStatus(al.Status),
		EpisodeCount:  al.Episodes,
		Runtime:       al.Duration,
		Rating:        rating,
		Popularity:    al.Popularity,
		NextAiring:    nextAiring,
		FetchedAt:     time.Now(),
	}
}

func mapAniListStatus(status string) string {
	switch status {
	case "FINISHED":
		return "completed"
	case "RELEASING":
		return "airing"
	case "NOT_YET_RELEASED":
		return "upcoming"
	case "CANCELLED":
		return "cancelled"
	case "HIATUS":
		return "hiatus"
	default:
		return "unknown"
	}
}

// MapTMDBMovieToMetadata converts TMDB movie result to unified TitleMetadata
func MapTMDBMovieToMetadata(movie *tmdb.Movie) *TitleMetadata {
	// Parse year from release date (YYYY-MM-DD)
	var year int
	if len(movie.ReleaseDate) >= 4 {
		if y, err := strconv.Atoi(movie.ReleaseDate[:4]); err == nil {
			year = y
		}
	}

	posterURL := ""
	if movie.PosterPath != "" {
		posterURL = tmdb.GetPosterURL(movie.PosterPath)
	}

	return &TitleMetadata{
		ProviderID: strconv.Itoa(movie.ID),
		Provider:   "tmdb",
		Title:      movie.Title,
		Synopsis:   "", // Not available in basic Movie struct
		TitleType:  "movie",
		PosterURL:  posterURL,
		Year:       year,
		Status:     "released", // Movies in discover are released
		FetchedAt:  time.Now(),
	}
}

// MapTMDBTVShowToMetadata converts TMDB TV show result to unified TitleMetadata
func MapTMDBTVShowToMetadata(show *tmdb.TVShow) *TitleMetadata {
	// Parse year from first air date (YYYY-MM-DD)
	var year int
	if len(show.FirstAirDate) >= 4 {
		if y, err := strconv.Atoi(show.FirstAirDate[:4]); err == nil {
			year = y
		}
	}

	posterURL := ""
	if show.PosterPath != "" {
		posterURL = tmdb.GetPosterURL(show.PosterPath)
	}

	return &TitleMetadata{
		ProviderID: strconv.Itoa(show.ID),
		Provider:   "tmdb",
		Title:      show.Name,
		Synopsis:   "", // Not available in basic TVShow struct
		TitleType:  "tv",
		PosterURL:  posterURL,
		Year:       year,
		Status:     "released", // Assume released for discover results
		FetchedAt:  time.Now(),
	}
}

// MapTMDBMovieDetailsToMetadata converts detailed TMDB movie to unified TitleMetadata
func MapTMDBMovieDetailsToMetadata(movie *tmdb.MovieDetails) *TitleMetadata {
	var year int
	if len(movie.ReleaseDate) >= 4 {
		if y, err := strconv.Atoi(movie.ReleaseDate[:4]); err == nil {
			year = y
		}
	}

	posterURL := ""
	if movie.PosterPath != "" {
		posterURL = tmdb.GetPosterURL(movie.PosterPath)
	}

	backdropURL := ""
	if movie.BackdropPath != "" {
		backdropURL = tmdb.GetPosterURL(movie.BackdropPath) // Same base URL
	}

	genres := make([]string, len(movie.Genres))
	for i, g := range movie.Genres {
		genres[i] = g.Name
	}

	status := "released"
	switch movie.Status {
	case "Released":
		status = "released"
	case "Post Production":
		status = "upcoming"
	case "In Production":
		status = "upcoming"
	default:
		status = "unknown"
	}

	runtime := movie.Runtime
	popularity := int(movie.Popularity)

	return &TitleMetadata{
		ProviderID:  strconv.Itoa(movie.ID),
		Provider:    "tmdb",
		Title:       movie.Title,
		Synopsis:    movie.Overview,
		TitleType:   "movie",
		PosterURL:   posterURL,
		BackdropURL: backdropURL,
		Genres:      genres,
		Year:        year,
		Status:      status,
		Runtime:     &runtime,
		Rating:      movie.VoteAverage,
		Popularity:  popularity,
		FetchedAt:   time.Now(),
	}
}

// MapTMDBTVShowDetailsToMetadata converts detailed TMDB TV show to unified TitleMetadata
func MapTMDBTVShowDetailsToMetadata(show *tmdb.TVShowDetails) *TitleMetadata {
	var year int
	if len(show.FirstAirDate) >= 4 {
		if y, err := strconv.Atoi(show.FirstAirDate[:4]); err == nil {
			year = y
		}
	}

	posterURL := ""
	if show.PosterPath != "" {
		posterURL = tmdb.GetPosterURL(show.PosterPath)
	}

	backdropURL := ""
	if show.BackdropPath != "" {
		backdropURL = tmdb.GetPosterURL(show.BackdropPath)
	}

	genres := make([]string, len(show.Genres))
	for i, g := range show.Genres {
		genres[i] = g.Name
	}

	runtime := 0
	if len(show.EpisodeRunTime) > 0 {
		runtime = show.EpisodeRunTime[0] // Use first runtime
	}

	status := "airing"
	switch show.Status {
	case "Ended":
		status = "completed"
	case "Canceled":
		status = "cancelled"
	case "Returning Series":
		status = "airing"
	default:
		status = "unknown"
	}

	episodeCount := show.NumberOfEpisodes
	popularity := int(show.Popularity)

	return &TitleMetadata{
		ProviderID:   strconv.Itoa(show.ID),
		Provider:     "tmdb",
		Title:        show.Name,
		Synopsis:     show.Overview,
		TitleType:    "tv",
		PosterURL:    posterURL,
		BackdropURL:  backdropURL,
		Genres:       genres,
		Year:         year,
		Status:       status,
		EpisodeCount: &episodeCount,
		Runtime:      &runtime,
		Rating:       show.VoteAverage,
		Popularity:   popularity,
		FetchedAt:    time.Now(),
	}
}
