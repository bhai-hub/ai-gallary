package search

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// FusedResult holds an ordered photo ID and its combined hybrid relevance score.
type FusedResult struct {
	PhotoID          uuid.UUID `json:"photo_id"`
	Score            float64   `json:"score"`
	VectorRank       int       `json:"vector_rank,omitempty"`
	FTSRank          int       `json:"fts_rank,omitempty"`
	VectorSimilarity float64   `json:"vector_similarity,omitempty"`
}

// QueryHints captures light natural-language filters inferred from a user's search query.
type QueryHints struct {
	Category     string
	IsScreenshot *bool
	IsDocument   *bool
	DateFrom     *time.Time
	DateTo       *time.Time
}

// FuseRRF combines ranked lists from pgvector cosine search and PostgreSQL full-text search
// using Reciprocal Rank Fusion: score = sum(weight / (k + rank)).
func FuseRRF(
	vectorIDs []uuid.UUID,
	vectorSims map[uuid.UUID]float64,
	ftsIDs []uuid.UUID,
	k float64,
	vecWeight float64,
	ftsWeight float64,
) []FusedResult {
	if k <= 0 {
		k = 60.0
	}

	acc := make(map[uuid.UUID]*FusedResult, len(vectorIDs)+len(ftsIDs))

	for idx, id := range vectorIDs {
		rank := idx + 1
		entry, ok := acc[id]
		if !ok {
			entry = &FusedResult{PhotoID: id}
			acc[id] = entry
		}
		entry.VectorRank = rank
		if vectorSims != nil {
			entry.VectorSimilarity = vectorSims[id]
		}
		entry.Score += vecWeight / (k + float64(rank))
	}

	for idx, id := range ftsIDs {
		rank := idx + 1
		entry, ok := acc[id]
		if !ok {
			entry = &FusedResult{PhotoID: id}
			acc[id] = entry
		}
		entry.FTSRank = rank
		entry.Score += ftsWeight / (k + float64(rank))
	}

	results := make([]FusedResult, 0, len(acc))
	for _, item := range acc {
		results = append(results, *item)
	}

	slices.SortFunc(results, func(a, b FusedResult) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return strings.Compare(a.PhotoID.String(), b.PhotoID.String())
	})

	return results
}

// InferQueryHints derives optional boolean/date hints from natural language search phrases
// without restricting recall unnecessarily.
func InferQueryHints(query string, now time.Time) QueryHints {
	lower := strings.ToLower(query)
	var hints QueryHints

	if strings.Contains(lower, "screenshot") {
		v := true
		hints.IsScreenshot = &v
	}
	if strings.Contains(lower, "invoice") || strings.Contains(lower, "receipt") || strings.Contains(lower, "document") {
		v := true
		hints.IsDocument = &v
	}

	months := map[string]time.Month{
		"january": time.January, "february": time.February, "march": time.March,
		"april": time.April, "may": time.May, "june": time.June,
		"july": time.July, "august": time.August, "september": time.September,
		"october": time.October, "november": time.November, "december": time.December,
	}

	for name, m := range months {
		if strings.Contains(lower, name) {
			year := now.Year()
			if strings.Contains(lower, "last "+name) || (strings.Contains(lower, "last year") && m > now.Month()) || m > now.Month() {
				year--
			}
			start := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 1, 0).Add(-time.Nanosecond)
			hints.DateFrom = &start
			hints.DateTo = &end
			break
		}
	}

	if hints.DateFrom == nil && strings.Contains(lower, "last year") {
		year := now.Year() - 1
		start := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(year, time.December, 31, 23, 59, 59, int(time.Second-time.Nanosecond), time.UTC)
		hints.DateFrom = &start
		hints.DateTo = &end
	}

	return hints
}
