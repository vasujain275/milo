package agent

import (
	"fmt"
	"strings"
	"sync"

	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/recommendation"
	"gopkg.in/yaml.v3"
)

var titleRefStore = struct {
	mu    sync.RWMutex
	items map[string][]TitleReference
}{items: make(map[string][]TitleReference)}

func marshalToolResultYAML(v any) (string, error) {
	refs := extractTitleRefs(v)
	payload, err := yaml.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal tool result yaml: %w", err)
	}
	if len(refs) > 0 {
		storeTitleRefsForToolOutput(string(payload), refs)
	}
	return string(payload), nil
}

func storeTitleRefsForToolOutput(output string, refs []TitleReference) {
	if output == "" || len(refs) == 0 {
		return
	}
	titleRefStore.mu.Lock()
	titleRefStore.items[output] = cloneTitleRefs(refs)
	titleRefStore.mu.Unlock()
}

func titleRefsForToolOutput(output string) []TitleReference {
	if output == "" {
		return nil
	}
	titleRefStore.mu.RLock()
	refs := titleRefStore.items[output]
	titleRefStore.mu.RUnlock()
	return cloneTitleRefs(refs)
}

func cloneTitleRefs(refs []TitleReference) []TitleReference {
	if len(refs) == 0 {
		return nil
	}
	cloned := make([]TitleReference, len(refs))
	for i := range refs {
		cloned[i] = refs[i]
		if len(refs[i].ProviderIDs) > 0 {
			providerIDs := make(map[string]string, len(refs[i].ProviderIDs))
			for k, v := range refs[i].ProviderIDs {
				providerIDs[k] = v
			}
			cloned[i].ProviderIDs = providerIDs
		}
	}
	return cloned
}

func extractTitleRefs(v any) []TitleReference {
	switch x := v.(type) {
	case nil:
		return nil
	case discover.FeedResponse:
		return extractTitleRefs(x.Sections)
	case *discover.FeedResponse:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Sections)
	case discover.Section:
		return extractTitleRefs(x.Cards)
	case *discover.Section:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Cards)
	case discover.Card:
		return []TitleReference{titleReferenceFromCard(x.UnifiedTitleID, x.TitleType, x.CanonicalName, x.Year, x.PosterURL, x.ShortRationale)}
	case *discover.Card:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case recommendation.Section:
		return extractTitleRefs(x.Cards)
	case *recommendation.Section:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Cards)
	case recommendation.Card:
		return []TitleReference{titleReferenceFromCard(x.UnifiedTitleID, x.TitleType, x.CanonicalName, x.Year, x.PosterURL, x.ShortRationale)}
	case *recommendation.Card:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case recommendationFeedOutput:
		return extractTitleRefs(x.Sections)
	case *recommendationFeedOutput:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Sections)
	case recommendationFeedSection:
		return extractTitleRefs(x.Cards)
	case *recommendationFeedSection:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Cards)
	case recommendationFeedCard:
		return []TitleReference{titleReferenceFromCard(x.UnifiedTitleID, x.TitleType, x.CanonicalName, x.Year, x.PosterURL, x.ShortRationale)}
	case *recommendationFeedCard:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case recommendationExplanationOutput:
		return []TitleReference{titleReferenceFromCard(x.UnifiedTitleID, x.TitleType, x.CanonicalName, x.Year, "", x.ShortRationale)}
	case *recommendationExplanationOutput:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case searchTitlesOutput:
		return extractTitleRefs(x.Items)
	case *searchTitlesOutput:
		if x == nil {
			return nil
		}
		return extractTitleRefs(x.Items)
	case entities.TitleDetail:
		refs := []TitleReference{titleReferenceFromEntity(x.ID, x.TitleType, x.CanonicalName, x.Title, x.Year, x.PosterURL, "")}
		refs = append(refs, extractTitleRefs(x.RelatedTitles)...)
		return refs
	case *entities.TitleDetail:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case entities.UnifiedTitle:
		return []TitleReference{titleReferenceFromEntity(x.ID, x.TitleType, x.CanonicalName, x.Title, x.Year, x.PosterURL, "")}
	case *entities.UnifiedTitle:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case entities.RelatedTitle:
		return []TitleReference{titleReferenceFromEntity(x.ID, x.TitleType, x.CanonicalName, x.Title, x.Year, x.PosterURL, "")}
	case *entities.RelatedTitle:
		if x == nil {
			return nil
		}
		return extractTitleRefs(*x)
	case []discover.Card:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []recommendation.Card:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []recommendationFeedCard:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []discover.Section:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []recommendation.Section:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []recommendationFeedSection:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []entities.UnifiedTitle:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	case []entities.RelatedTitle:
		refs := make([]TitleReference, 0, len(x))
		for _, item := range x {
			refs = append(refs, extractTitleRefs(item)...)
		}
		return refs
	default:
		return nil
	}
}

func titleReferenceFromCard(unifiedTitleID, titleType, canonicalName string, year int, posterURL, quickReason string) TitleReference {
	return TitleReference{
		TitleID:        unifiedTitleID,
		UnifiedTitleID: unifiedTitleID,
		MediaType:      titleType,
		Title:          canonicalName,
		Year:           year,
		PosterURL:      posterURL,
		QuickReason:    quickReason,
	}
}

func titleReferenceFromEntity(id, titleType, canonicalName, title string, year *int32, posterURL *string, quickReason string) TitleReference {
	ref := TitleReference{
		TitleID:        id,
		UnifiedTitleID: id,
		MediaType:      titleType,
		Title:          canonicalName,
		QuickReason:    quickReason,
	}
	if strings.TrimSpace(title) != "" {
		ref.Title = title
	}
	if year != nil {
		ref.Year = int(*year)
	}
	if posterURL != nil {
		ref.PosterURL = *posterURL
	}
	return ref
}
