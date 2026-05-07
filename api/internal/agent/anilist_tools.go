package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vasujain275/milo/internal/anilist"
)

const (
	anilistDefaultPage  = 1
	anilistDefaultLimit = 10
	anilistMaxLimit     = 20

	anilistDetailTagLimit        = 20
	anilistDetailRankingLimit    = 10
	anilistDetailLinkLimit       = 10
	anilistDetailEpisodeLimit    = 10
	anilistDetailConnectionLimit = 10
)

type anilistMediaSearchInput struct {
	Query          string   `json:"query"`
	Type           string   `json:"type,omitempty"`
	Page           *int     `json:"page,omitempty"`
	Limit          *int     `json:"limit,omitempty"`
	Sort           []string `json:"sort,omitempty"`
	Format         string   `json:"format,omitempty"`
	Status         string   `json:"status,omitempty"`
	Season         string   `json:"season,omitempty"`
	SeasonYear     *int     `json:"season_year,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	ExcludedGenres []string `json:"excluded_genres,omitempty"`
	Tags           []string `json:"tags,omitempty"`
}

type anilistMediaInput struct {
	ID    *int   `json:"id,omitempty"`
	IDMal *int   `json:"id_mal,omitempty"`
	Type  string `json:"type,omitempty"`
}

type anilistBrowseMediaInput struct {
	Kind           string   `json:"kind,omitempty"`
	Type           string   `json:"type,omitempty"`
	Page           *int     `json:"page,omitempty"`
	Limit          *int     `json:"limit,omitempty"`
	Sort           []string `json:"sort,omitempty"`
	Format         string   `json:"format,omitempty"`
	Status         string   `json:"status,omitempty"`
	Season         string   `json:"season,omitempty"`
	SeasonYear     *int     `json:"season_year,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	ExcludedGenres []string `json:"excluded_genres,omitempty"`
	Tags           []string `json:"tags,omitempty"`
}

type anilistIdentitySearchInput struct {
	Query string `json:"query"`
	Page  *int   `json:"page,omitempty"`
	Limit *int   `json:"limit,omitempty"`
}

type anilistIDInput struct {
	ID *int `json:"id,omitempty"`
}

type anilistPublicUserListInput struct {
	Username string `json:"username,omitempty"`
	UserID   *int   `json:"user_id,omitempty"`
	Type     string `json:"type,omitempty"`
	Status   string `json:"status,omitempty"`
	Limit    *int   `json:"limit,omitempty"`
}

func anilistTools(deps ReadOnlyToolDeps) []Tool {
	return []Tool{
		{
			Name:        "anilist_search_media",
			Description: "Search AniList media." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"type":{"type":"string","enum":["ANIME","MANGA"]},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20},"sort":{"type":"array","items":{"type":"string","enum":["POPULARITY_DESC","SCORE_DESC","TRENDING_DESC","START_DATE_DESC","START_DATE","FAVOURITES_DESC","UPDATED_AT_DESC"]}},"format":{"type":"string"},"status":{"type":"string","enum":["FINISHED","RELEASING","NOT_YET_RELEASED","CANCELLED","HIATUS"]},"season":{"type":"string","enum":["WINTER","SPRING","SUMMER","FALL"]},"season_year":{"type":"integer","minimum":1},"genres":{"type":"array","items":{"type":"string"}},"excluded_genres":{"type":"array","items":{"type":"string"}},"tags":{"type":"array","items":{"type":"string"}}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistMediaSearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}

				mediaType, err := parseAniListMediaType(req.Type, true)
				if err != nil {
					return "", err
				}
				sorts, err := validateAniListSorts(req.Sort)
				if err != nil {
					return "", err
				}
				status, err := validateAniListStatus(req.Status)
				if err != nil {
					return "", err
				}
				season, err := validateAniListSeason(req.Season)
				if err != nil {
					return "", err
				}
				seasonYear, err := normalizePositiveInt(req.SeasonYear)
				if err != nil {
					return "", fmt.Errorf("season_year: %w", err)
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}

				page, err := deps.AniListClient.SearchMedia(ctx, anilist.MediaSearchRequest{
					Type:           mediaType,
					Query:          query,
					Page:           clampAniListPage(req.Page),
					PerPage:        clampAniListLimit(req.Limit),
					Format:         strings.TrimSpace(req.Format),
					Status:         status,
					Season:         season,
					SeasonYear:     seasonYear,
					Genres:         normalizeAniListStringList(req.Genres),
					ExcludedGenres: normalizeAniListStringList(req.ExcludedGenres),
					Tags:           normalizeAniListStringList(req.Tags),
					Sort:           sorts,
				})
				if err != nil {
					return "", err
				}

				return marshalToolResultYAML(trimAniListPage(page, clampAniListLimit(req.Limit)))
			},
		},
		{
			Name:        "anilist_get_media",
			Description: "Get AniList media by ID or MAL ID." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1},"id_mal":{"type":"integer","minimum":1},"type":{"type":"string","enum":["ANIME","MANGA"]}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistMediaInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				if req.ID == nil && req.IDMal == nil {
					return "", fmt.Errorf("id or id_mal is required")
				}
				if req.ID != nil && *req.ID < 1 {
					return "", fmt.Errorf("id must be positive")
				}
				if req.IDMal != nil && *req.IDMal < 1 {
					return "", fmt.Errorf("id_mal must be positive")
				}

				mediaType, err := parseAniListMediaType(req.Type, true)
				if err != nil {
					return "", err
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}

				media, err := deps.AniListClient.GetMedia(ctx, anilist.MediaRequest{Type: mediaType, ID: req.ID, IDMal: req.IDMal})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListMedia(media))
			},
		},
		{
			Name:        "anilist_browse_media",
			Description: "Browse AniList media by kind, type, and filters." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"kind":{"type":"string","enum":["trending","popular","seasonal","top_rated","upcoming"]},"type":{"type":"string","enum":["ANIME","MANGA"]},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20},"sort":{"type":"array","items":{"type":"string","enum":["POPULARITY_DESC","SCORE_DESC","TRENDING_DESC","START_DATE_DESC","START_DATE","FAVOURITES_DESC","UPDATED_AT_DESC"]}},"format":{"type":"string"},"status":{"type":"string","enum":["FINISHED","RELEASING","NOT_YET_RELEASED","CANCELLED","HIATUS"]},"season":{"type":"string","enum":["WINTER","SPRING","SUMMER","FALL"]},"season_year":{"type":"integer","minimum":1},"genres":{"type":"array","items":{"type":"string"}},"excluded_genres":{"type":"array","items":{"type":"string"}},"tags":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistBrowseMediaInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				kind, err := parseAniListBrowseKind(req.Kind)
				if err != nil {
					return "", err
				}
				mediaType, err := parseAniListMediaType(req.Type, true)
				if err != nil {
					return "", err
				}
				sorts, err := validateAniListSorts(req.Sort)
				if err != nil {
					return "", err
				}
				status, err := validateAniListStatus(req.Status)
				if err != nil {
					return "", err
				}
				season, err := validateAniListSeason(req.Season)
				if err != nil {
					return "", err
				}
				seasonYear, err := normalizePositiveInt(req.SeasonYear)
				if err != nil {
					return "", fmt.Errorf("season_year: %w", err)
				}
				if kind == anilist.BrowseSeasonal {
					if season == "" {
						currentYear, currentSeason := anilist.CurrentSeason()
						seasonYear = &currentYear
						season = currentSeason
					} else if seasonYear == nil {
						currentYear, _ := anilist.CurrentSeason()
						seasonYear = &currentYear
					}
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}

				page, err := deps.AniListClient.BrowseMedia(ctx, anilist.BrowseRequest{
					Type:           mediaType,
					Kind:           kind,
					Page:           clampAniListPage(req.Page),
					PerPage:        clampAniListLimit(req.Limit),
					Season:         season,
					SeasonYear:     seasonYear,
					Format:         strings.TrimSpace(req.Format),
					Status:         status,
					Genres:         normalizeAniListStringList(req.Genres),
					ExcludedGenres: normalizeAniListStringList(req.ExcludedGenres),
					Tags:           normalizeAniListStringList(req.Tags),
					Sort:           sorts,
				})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListPage(page, clampAniListLimit(req.Limit)))
			},
		},
		{
			Name:        "anilist_search_characters",
			Description: "Search AniList characters.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIdentitySearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				page, err := deps.AniListClient.SearchCharacters(ctx, anilist.CharacterSearchRequest{Query: query, Page: clampAniListPage(req.Page), PerPage: clampAniListLimit(req.Limit)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListPage(page, clampAniListLimit(req.Limit)))
			},
		},
		{
			Name:        "anilist_get_character",
			Description: "Get an AniList character by ID.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1}},"required":["id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIDInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				character, err := deps.AniListClient.GetCharacter(ctx, anilist.CharacterRequest{ID: *req.ID})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListCharacter(character))
			},
		},
		{
			Name:        "anilist_search_staff",
			Description: "Search AniList staff.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIdentitySearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				page, err := deps.AniListClient.SearchStaff(ctx, anilist.StaffSearchRequest{Query: query, Page: clampAniListPage(req.Page), PerPage: clampAniListLimit(req.Limit)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListPage(page, clampAniListLimit(req.Limit)))
			},
		},
		{
			Name:        "anilist_get_staff",
			Description: "Get an AniList staff member by ID.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1}},"required":["id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIDInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				staff, err := deps.AniListClient.GetStaff(ctx, anilist.StaffRequest{ID: *req.ID})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListStaff(staff))
			},
		},
		{
			Name:        "anilist_search_studios",
			Description: "Search AniList studios.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIdentitySearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				page, err := deps.AniListClient.SearchStudios(ctx, anilist.StudioSearchRequest{Query: query, Page: clampAniListPage(req.Page), PerPage: clampAniListLimit(req.Limit)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListPage(page, clampAniListLimit(req.Limit)))
			},
		},
		{
			Name:        "anilist_get_studio",
			Description: "Get an AniList studio by ID.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1}},"required":["id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistIDInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}
				studio, err := deps.AniListClient.GetStudio(ctx, anilist.StudioRequest{ID: *req.ID})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListStudio(studio))
			},
		},
		{
			Name:        "anilist_get_public_user_list",
			Description: "Get a public AniList user's media list." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"username":{"type":"string"},"user_id":{"type":"integer","minimum":1},"type":{"type":"string","enum":["ANIME","MANGA"]},"status":{"type":"string","enum":["FINISHED","RELEASING","NOT_YET_RELEASED","CANCELLED","HIATUS"]},"limit":{"type":"integer","minimum":1,"maximum":20}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req anilistPublicUserListInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				username := strings.TrimSpace(req.Username)
				if username == "" && req.UserID == nil {
					return "", fmt.Errorf("username or user_id is required")
				}
				if req.UserID != nil && *req.UserID < 1 {
					return "", fmt.Errorf("user_id must be positive")
				}

				mediaType, err := parseAniListMediaType(req.Type, true)
				if err != nil {
					return "", err
				}
				status, err := validateAniListStatus(req.Status)
				if err != nil {
					return "", err
				}
				limit := clampAniListLimit(req.Limit)
				if deps.AniListClient == nil {
					return "", fmt.Errorf("anilist client is not configured")
				}

				page, err := deps.AniListClient.GetPublicUserList(ctx, anilist.PublicUserListRequest{Username: username, UserID: req.UserID, Type: mediaType, Status: status, Limit: limit})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimAniListPage(page, limit))
			},
		},
	}
}

func clampAniListPage(page *int) int {
	if page == nil || *page < 1 {
		return anilistDefaultPage
	}
	return *page
}

func clampAniListLimit(limit *int) int {
	if limit == nil || *limit < 1 {
		return anilistDefaultLimit
	}
	if *limit > anilistMaxLimit {
		return anilistMaxLimit
	}
	return *limit
}

func parseAniListMediaType(value string, allowDefault bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if allowDefault {
			return anilist.MediaTypeAnime, nil
		}
		return "", fmt.Errorf("type is required")
	}
	switch value {
	case anilist.MediaTypeAnime, anilist.MediaTypeManga:
		return value, nil
	default:
		return "", fmt.Errorf("invalid type: %s", value)
	}
}

func parseAniListBrowseKind(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return anilist.BrowsePopular, nil
	}
	switch value {
	case "trending":
		return anilist.BrowseTrending, nil
	case "popular":
		return anilist.BrowsePopular, nil
	case "seasonal":
		return anilist.BrowseSeasonal, nil
	case "top_rated":
		return anilist.BrowseTopRated, nil
	case "upcoming":
		return anilist.BrowseUpcoming, nil
	default:
		return "", fmt.Errorf("invalid kind: %s", value)
	}
}

func validateAniListSeason(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	switch value {
	case anilist.SeasonWinter, anilist.SeasonSpring, anilist.SeasonSummer, anilist.SeasonFall:
		return value, nil
	default:
		return "", fmt.Errorf("invalid season: %s", value)
	}
}

func validateAniListStatus(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	switch value {
	case anilist.StatusFinished, anilist.StatusReleasing, anilist.StatusNotYetReleased, anilist.StatusCancelled, anilist.StatusHiatus:
		return value, nil
	default:
		return "", fmt.Errorf("invalid status: %s", value)
	}
}

func validateAniListSorts(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	allowed := map[string]struct{}{
		"POPULARITY_DESC": {},
		"SCORE_DESC":      {},
		"TRENDING_DESC":   {},
		"START_DATE_DESC": {},
		"START_DATE":      {},
		"FAVOURITES_DESC": {},
		"UPDATED_AT_DESC": {},
	}
	seen := make(map[string]struct{}, len(values))
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := allowed[value]; !ok {
			return nil, fmt.Errorf("invalid sort: %s", value)
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		cleaned = append(cleaned, value)
	}
	return cleaned, nil
}

func normalizePositiveInt(value *int) (*int, error) {
	if value == nil {
		return nil, nil
	}
	if *value < 1 {
		return nil, fmt.Errorf("must be positive")
	}
	v := *value
	return &v, nil
}

func normalizeAniListStringList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		cleaned = append(cleaned, value)
	}
	return cleaned
}

func trimAniListPage(page *anilist.Page, limit int) anilist.Page {
	if page == nil {
		return anilist.Page{}
	}
	out := *page
	out.Media = trimAniListMediaSlice(out.Media, limit)
	out.Characters = trimAniListCharacterSlice(out.Characters, limit)
	out.Staff = trimAniListStaffSlice(out.Staff, limit)
	out.Studios = trimAniListStudioSlice(out.Studios, limit)
	out.MediaList = trimAniListMediaListSlice(out.MediaList, limit)
	return out
}

func trimAniListMedia(media *anilist.Media) anilist.Media {
	if media == nil {
		return anilist.Media{}
	}
	out := *media
	out.Tags = trimAniListTags(out.Tags, anilistDetailTagLimit)
	out.Rankings = trimAniListRankings(out.Rankings, anilistDetailRankingLimit)
	out.ExternalLinks = trimAniListExternalLinks(out.ExternalLinks, anilistDetailLinkLimit)
	out.StreamingEpisodes = trimAniListStreamingEpisodes(out.StreamingEpisodes, anilistDetailEpisodeLimit)
	out.Relations.Nodes = trimAniListMediaSlice(out.Relations.Nodes, anilistDetailConnectionLimit)
	out.Recommendations.Nodes = trimAniListRecommendations(out.Recommendations.Nodes, anilistDetailConnectionLimit)
	out.Characters.Nodes = trimAniListCharacterSlice(out.Characters.Nodes, anilistDetailConnectionLimit)
	out.Staff.Nodes = trimAniListStaffSlice(out.Staff.Nodes, anilistDetailConnectionLimit)
	out.Studios.Nodes = trimAniListStudioSlice(out.Studios.Nodes, anilistDetailConnectionLimit)
	return out
}

func trimAniListCharacter(character *anilist.Character) anilist.Character {
	if character == nil {
		return anilist.Character{}
	}
	out := *character
	out.Media.Nodes = trimAniListMediaSlice(out.Media.Nodes, anilistDetailConnectionLimit)
	return out
}

func trimAniListStaff(staff *anilist.Staff) anilist.Staff {
	if staff == nil {
		return anilist.Staff{}
	}
	out := *staff
	out.StaffMedia.Nodes = trimAniListMediaSlice(out.StaffMedia.Nodes, anilistDetailConnectionLimit)
	return out
}

func trimAniListStudio(studio *anilist.Studio) anilist.Studio {
	if studio == nil {
		return anilist.Studio{}
	}
	out := *studio
	out.Media.Nodes = trimAniListMediaSlice(out.Media.Nodes, anilistDetailConnectionLimit)
	return out
}

func trimAniListMediaSlice(items []anilist.Media, limit int) []anilist.Media {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Media(nil), items[:limit]...)
	}
	return append([]anilist.Media(nil), items...)
}

func trimAniListCharacterSlice(items []anilist.Character, limit int) []anilist.Character {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Character(nil), items[:limit]...)
	}
	return append([]anilist.Character(nil), items...)
}

func trimAniListStaffSlice(items []anilist.Staff, limit int) []anilist.Staff {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Staff(nil), items[:limit]...)
	}
	return append([]anilist.Staff(nil), items...)
}

func trimAniListStudioSlice(items []anilist.Studio, limit int) []anilist.Studio {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Studio(nil), items[:limit]...)
	}
	return append([]anilist.Studio(nil), items...)
}

func trimAniListMediaListSlice(items []anilist.MediaList, limit int) []anilist.MediaList {
	if limit > 0 && len(items) > limit {
		return append([]anilist.MediaList(nil), items[:limit]...)
	}
	return append([]anilist.MediaList(nil), items...)
}

func trimAniListTags(items []anilist.MediaTag, limit int) []anilist.MediaTag {
	if limit > 0 && len(items) > limit {
		return append([]anilist.MediaTag(nil), items[:limit]...)
	}
	return append([]anilist.MediaTag(nil), items...)
}

func trimAniListRankings(items []anilist.Ranking, limit int) []anilist.Ranking {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Ranking(nil), items[:limit]...)
	}
	return append([]anilist.Ranking(nil), items...)
}

func trimAniListExternalLinks(items []anilist.ExternalLink, limit int) []anilist.ExternalLink {
	if limit > 0 && len(items) > limit {
		return append([]anilist.ExternalLink(nil), items[:limit]...)
	}
	return append([]anilist.ExternalLink(nil), items...)
}

func trimAniListStreamingEpisodes(items []anilist.StreamingEpisode, limit int) []anilist.StreamingEpisode {
	if limit > 0 && len(items) > limit {
		return append([]anilist.StreamingEpisode(nil), items[:limit]...)
	}
	return append([]anilist.StreamingEpisode(nil), items...)
}

func trimAniListRecommendations(items []anilist.Recommendation, limit int) []anilist.Recommendation {
	if limit > 0 && len(items) > limit {
		return append([]anilist.Recommendation(nil), items[:limit]...)
	}
	return append([]anilist.Recommendation(nil), items...)
}
